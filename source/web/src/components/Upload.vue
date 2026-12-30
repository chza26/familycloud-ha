<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { call, thumbUrl, type Album, type Me } from '../api'
import { bytes, files } from '../format'
import { go } from '../ui'
import { add, jobs, offline, open, retry, summary, targetAlbum, type Job } from '../uploader'
import AlbumPicker from './AlbumPicker.vue'
import Icon from './Icon.vue'

defineProps<{ me: Me }>()
const input = ref<HTMLInputElement>()
const albumName = ref('')
const picking = ref(false)
const preparing = ref(false)

onMounted(async () => {
  if (!targetAlbum.value) return
  const list = await call<Album[]>('GET', 'api/albums').catch(() => [])
  const a = list.find((x) => x.id === targetAlbum.value)
  albumName.value = a?.name ?? ''
  if (!a) targetAlbum.value = ''
})
function chosen(a: Album | null) {
  targetAlbum.value = a?.id ?? ''
  albumName.value = a?.name ?? ''
  picking.value = false
}
function choose() {
  preparing.value = true
  input.value!.click()
}
function picked() {
  preparing.value = false
  add(Array.from(input.value!.files ?? []))
  input.value!.value = ''
}

// A phone cannot draw hundreds of rows smoothly: failures and running files
// first, then the most recent ones.
const order: Record<Job['state'], number> = { error: 0, processing: 1, sending: 1, done: 2, duplicate: 2, waiting: 3 }
const shown = computed(() => [...jobs].sort((a, b) => order[a.state] - order[b.state] || (order[a.state] === 2 ? b.key - a.key : a.key - b.key)).slice(0, 40))
const label = (j: Job) =>
  ({ waiting: 'Wartet', sending: '', processing: j.saved ? `Wird auf dem NAS gespeichert, ${Math.floor((j.saved / j.size) * 100)} %` : 'Wird verarbeitet', done: 'Hochgeladen', duplicate: 'Schon vorhanden, übersprungen', error: j.error })[j.state]
</script>

<template>
  <div class="head"><h1>Hochladen</h1></div>
  <div class="stack narrow">
    <!-- HEIC is named on purpose: the iPhone then sends the photo as it is and
         duplicates are recognised reliably. The server turns it into JPEG. -->
    <input ref="input" class="file" type="file" multiple accept="image/jpeg,image/png,image/gif,image/webp,image/heic,image/heif,.heic,.heif,video/*" aria-label="Fotos und Videos auswählen" tabindex="-1" @change="picked" @cancel="preparing = false" />

    <p v-if="offline && open" class="notice" role="status">Verbindung unterbrochen. Es geht weiter, sobald das iPhone wieder im WLAN ist.</p>
    <div v-if="jobs.length" class="card" role="status">
      <div class="head2"><h2>{{ open ? `${summary.done + summary.duplicate} von ${summary.total} fertig` : summary.failed ? 'Nicht alles hat geklappt' : 'Alles hochgeladen' }}</h2><b v-if="open">{{ summary.percent }} %</b></div>
      <div class="meter"><i :style="{ width: `${open ? summary.percent : 100}%` }" /></div>
      <p v-if="open" class="muted">Lass diese Seite offen und den Bildschirm an, bis alles hochgeladen ist.</p>
      <p v-else class="muted">{{ files(summary.done) }} neu<template v-if="summary.duplicate">, {{ summary.duplicate }} schon vorhanden</template><template v-if="summary.failed">, {{ summary.failed }} fehlgeschlagen</template></p>
      <div v-if="!open" class="row after">
        <button v-if="summary.failed" class="btn small" @click="retry()">Erneut versuchen</button>
        <button class="btn small plain" @click="go(targetAlbum ? `album/${targetAlbum}` : 'fotos')">{{ targetAlbum ? 'Album ansehen' : 'Fotos ansehen' }}</button>
      </div>
    </div>

    <div class="card row">
      <div class="grow"><span class="muted">In Album</span><br /><b class="ellipsis">{{ albumName || 'Kein Album' }}</b></div>
      <button class="btn small plain" @click="picking = true">Ändern</button>
    </div>

    <button class="btn wide" @click="choose"><Icon name="plus" />{{ jobs.length ? 'Weitere auswählen' : 'Fotos und Videos auswählen' }}</button>
    <p v-if="preparing" class="notice calm" role="status">Das iPhone bereitet deine Auswahl vor. Bei langen Videos kann das einige Minuten dauern. Bitte warte, bis sie hier erscheinen.</p>
    <p v-if="!jobs.length" class="muted">Schon vorhandene Fotos werden erkannt und übersprungen. Du kannst also ruhig zu viele auswählen.</p>

    <ul v-if="jobs.length" class="card list">
      <li v-for="j in shown" :key="j.key">
        <span class="pic"><img v-if="j.item" :src="thumbUrl(j.item)" alt="" /><Icon v-else :name="j.isVideo ? 'video' : 'photo'" /></span>
        <div class="grow">
          <b class="ellipsis">{{ j.name }}</b>
          <div v-if="j.state === 'sending'" class="meter thin"><i :style="{ width: `${(j.sent / j.size) * 100}%` }" /></div>
          <span v-else class="muted" :class="{ good: j.state === 'done', bad: j.state === 'error' }">{{ label(j) }}</span>
        </div>
        <span v-if="j.state === 'sending'" class="muted">{{ bytes(j.size) }}</span>
        <Icon v-if="j.state === 'done'" name="check" class="good" />
      </li>
      <li v-if="jobs.length > shown.length" class="muted">und {{ jobs.length - shown.length }} weitere</li>
    </ul>
  </div>
  <AlbumPicker v-if="picking" @close="picking = false" @done="chosen" />
</template>

<style scoped>
.calm { background: var(--green-soft); color: var(--green-deep); }
.narrow { max-width: 560px; }
.file { position: absolute; opacity: 0; pointer-events: none; width: 1px; height: 1px; }
.head2 { display: flex; justify-content: space-between; align-items: baseline; gap: 12px; }
.meter { margin: 10px 0; } .thin { height: 5px; margin: 8px 0 4px; }
.after { margin-top: 12px; flex-wrap: wrap; }
.grow b { display: block; }
.list { list-style: none; padding: 4px 16px; }
.list li { display: flex; align-items: center; gap: 12px; padding: 10px 0; }
.list li + li { border-top: 1px solid var(--line); }
.list .grow { flex: 1; min-width: 0; }
.list b { font-weight: 600; font-size: 14px; }
.pic { width: 48px; height: 48px; border-radius: 8px; background: var(--page); color: var(--muted); display: grid; place-items: center; overflow: hidden; flex: none; }
.pic img { width: 100%; height: 100%; object-fit: cover; }
</style>
