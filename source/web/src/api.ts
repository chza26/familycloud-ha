export interface Person { id: string; name: string }
export interface Me { id: string; name: string; admin: boolean; people: Person[]; trashDays: number; nasOnline: boolean }
export interface Item {
  id: string; owner: string; kind: 'photo' | 'video'; takenAt: string; uploadedAt: string
  width: number; height: number; duration: number; size: number; file: string; mine: boolean; daysLeft?: number
}
export interface Album { id: string; name: string; owner: string; count: number; cover: string; mine: boolean; createdAt: string }
export interface UploadState { id: string; state: 'receiving' | 'processing' | 'done' | 'duplicate' | 'error'; offset: number; error: string; item: string; saved: number }
export interface AdminUser {
  id: string; name: string; blocked: boolean; deleted: boolean; quotaGB: number; files: number; bytes: number; lastUpload: string; link: string
}
export interface Overview {
  nas: { configured: boolean; online: boolean; root: string; total: number; free: number; error: string; spaceUnknown: boolean }
  users: AdminUser[]
  recent: { user: string; files: number; at: string }[]
  events: { at: string; user: string; error: string; file: string }[] | null
  baseUrl: string; baseUrlManual: boolean; version: string; backup: string; trashDays: number
}
export interface Folder { path: string; network: boolean; library: boolean; free: number; total: number }

declare global {
  interface Window { __FC__?: { admin?: boolean; version?: string; link?: string } }
}
export const runtime = { admin: !!window.__FC__?.admin, version: window.__FC__?.version || 'dev', link: window.__FC__?.link || '' }

export class ApiError extends Error {
  /** HTTP status, 0 = no connection */
  status: number
  body: unknown
  constructor(status: number, message: string, body?: unknown) {
    super(message)
    this.status = status
    this.body = body
  }
}

let onSignedOut = () => {}
export function whenSignedOut(fn: () => void) { onSignedOut = fn }

// Paths have no leading slash: <base href> points to the right place, also
// inside Home Assistant.
export async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    const raw = body instanceof Blob
    res = await fetch(path, {
      method,
      body: body === undefined ? undefined : raw ? body : JSON.stringify(body),
      headers: body === undefined ? {} : { 'Content-Type': raw ? 'application/octet-stream' : 'application/json' },
    })
  } catch {
    throw new ApiError(0, 'Keine Verbindung. Bist du im Heimnetz (WLAN)?')
  }
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    if (res.status === 401 && path !== 'api/login') onSignedOut()
    throw new ApiError(res.status, data?.error || `Fehler ${res.status}`, data)
  }
  return data as T
}

export const thumbUrl = (id: string) => `api/items/${id}/thumb`
export const fileUrl = (id: string, download = false) => `api/items/${id}/file${download ? '?download=1' : ''}`

/** Starts a download without leaving the page. */
export function download(url: string) {
  const a = document.createElement('a')
  a.href = url
  a.download = ''
  document.body.append(a)
  a.click()
  a.remove()
}

export async function downloadItems(items: Item[]) {
  if (items.length === 1) return download(fileUrl(items[0].id, true))
  const { ticket } = await call<{ ticket: string }>('POST', 'api/zip', { ids: items.map((i) => i.id) })
  download(`api/zip/${ticket}`)
}
