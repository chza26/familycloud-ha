import { computed, reactive, ref } from 'vue'
import { ApiError, call, type UploadState } from './api'
import { fingerprint } from './fingerprint'

const CHUNK = 4 * 1024 * 1024
const PARALLEL = 2

export interface Job {
  key: number; file: File | null; name: string; size: number; album: string
  state: 'waiting' | 'sending' | 'processing' | 'done' | 'duplicate' | 'error'
  sent: number; saved: number; error: string; item: string; isVideo: boolean
}

export const jobs = reactive<Job[]>([])
export const offline = ref(false)
/** counts finished files, so that the gallery knows when to reload */
export const arrived = ref(0)
export const targetAlbum = ref('')

let nextKey = 1
let running = 0

const GONE = 'Das iPhone gibt die Datei nicht mehr frei. Bitte noch einmal auswählen.'

const finished = (j: Job) => j.state === 'done' || j.state === 'duplicate'
export const open = computed(() => jobs.filter((j) => !finished(j) && j.state !== 'error').length)
export const summary = computed(() => {
  const total = jobs.reduce((n, j) => n + j.size, 0)
  const sent = jobs.reduce((n, j) => n + (finished(j) || j.state === 'error' ? j.size : j.sent * 0.98), 0)
  return {
    total: jobs.length,
    done: jobs.filter((j) => j.state === 'done').length,
    duplicate: jobs.filter((j) => j.state === 'duplicate').length,
    failed: jobs.filter((j) => j.state === 'error').length,
    percent: total ? Math.floor((sent / total) * 100) : 0,
  }
})

export function add(files: Iterable<File>) {
  if (!open.value) jobs.splice(0, jobs.length, ...jobs.filter((j) => j.state === 'error'))
  for (const f of files) {
    jobs.push({
      key: nextKey++, file: f, name: f.name, size: f.size, album: targetAlbum.value, state: 'waiting', sent: 0, saved: 0, error: '', item: '',
      isVideo: f.type.startsWith('video/') || /\.(mov|mp4|m4v)$/i.test(f.name),
    })
  }
  pump()
}

export function retry(list = jobs.filter((j) => j.state === 'error' && j.file)) {
  for (const j of list) Object.assign(j, { state: 'waiting', error: '', sent: 0, saved: 0 })
  pump()
}

function pump() {
  while (running < PARALLEL) {
    const j = jobs.find((x) => x.state === 'waiting')
    if (!j) return
    j.state = 'sending'
    running++
    void run(j).finally(() => {
      running--
      pump()
    })
  }
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))

/** Repeats while the connection is gone, e.g. when the phone was locked. */
async function patient<T>(fn: () => Promise<T>): Promise<T> {
  for (let wait = 1000; ; wait = Math.min(wait * 2, 10000)) {
    try {
      const r = await fn()
      offline.value = false
      return r
    } catch (e) {
      if (!(e instanceof ApiError) || (e.status !== 0 && e.status !== 502 && e.status !== 504)) throw e
      offline.value = true
      await sleep(wait)
    }
  }
}

async function run(j: Job) {
  const file = j.file!
  try {
    let fp: string
    try {
      fp = await fingerprint(file)
    } catch {
      throw new Error(GONE)
    }
    const start = () =>
      patient(() =>
        call<UploadState>('POST', 'api/uploads', { name: file.name, size: file.size, fingerprint: fp, lastModified: file.lastModified, album: j.album }),
      )
    let s = await start()
    let restarts = 0
    while (s.state === 'receiving' && s.offset < file.size) {
      j.sent = s.offset
      const from = s.offset
      // Read first, then send: otherwise a file the phone no longer hands out
      // looks like a lost connection and would be retried forever.
      const part = await file.slice(from, from + CHUNK).arrayBuffer().catch(() => {
        throw new Error(GONE)
      })
      s = await patient(async () => {
        try {
          return await call<UploadState>('PATCH', `api/uploads/${s.id}?offset=${from}`, new Blob([part]))
        } catch (e) {
          // The server knows better how much arrived, or was interrupted.
          if (e instanceof ApiError && e.status === 409) return e.body as UploadState
          if (e instanceof ApiError && (e.status === 404 || e.status === 400) && restarts++ < 5) {
            return call<UploadState>('POST', 'api/uploads', {
              name: file.name, size: file.size, fingerprint: fp, lastModified: file.lastModified, album: j.album,
            })
          }
          throw e
        }
      })
    }
    j.sent = file.size
    if (s.state === 'receiving') s = await patient(() => call<UploadState>('POST', `api/uploads/${s.id}/finish`))
    j.state = 'processing'
    for (let wait = 400; s.state === 'processing'; wait = Math.min(wait * 1.5, 3000)) {
      await sleep(wait)
      s = await patient(() => call<UploadState>('GET', `api/uploads/${s.id}`))
      j.saved = s.saved
    }
    if (s.state === 'error') throw new Error(s.error)
    j.item = s.item
    j.state = s.state === 'duplicate' ? 'duplicate' : 'done'
    j.file = null // let the phone free the memory
    arrived.value++
  } catch (e) {
    j.state = 'error'
    j.error = e instanceof Error ? e.message : String(e)
  }
}

window.addEventListener('beforeunload', (e) => {
  if (open.value) e.preventDefault()
})
