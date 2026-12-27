export function bytes(n: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let u = 0
  while (n >= 1000 && u < units.length - 1) {
    n /= 1024
    u++
  }
  return `${n.toLocaleString('de-DE', { maximumFractionDigits: u > 1 && n < 10 ? 1 : 0 })} ${units[u]}`
}

export function clock(seconds: number): string {
  const s = Math.round(seconds)
  const mm = Math.floor(s / 60) % 60
  const h = Math.floor(s / 3600)
  const ss = String(s % 60).padStart(2, '0')
  return h ? `${h}:${String(mm).padStart(2, '0')}:${ss}` : `${mm}:${ss}`
}

const dayKey = (d: Date) => `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`

export function dayName(iso: string, now = new Date()): string {
  const d = new Date(iso)
  if (dayKey(d) === dayKey(now)) return 'Heute'
  const y = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1)
  if (dayKey(d) === dayKey(y)) return 'Gestern'
  return d.toLocaleDateString('de-DE', { day: 'numeric', month: 'long', year: d.getFullYear() === now.getFullYear() ? undefined : 'numeric' })
}

export const time = (iso: string) => new Date(iso).toLocaleTimeString('de-DE', { hour: '2-digit', minute: '2-digit' })

export function when(iso: string): string {
  if (!iso || iso.startsWith('0001')) return 'noch nie'
  return `${dayName(iso)}, ${time(iso)}`
}

export const files = (n: number) => (n === 1 ? '1 Datei' : `${n.toLocaleString('de-DE')} Dateien`)

/** Below 5 % free, but never earlier than 5 GB or later than 200 MB. */
export const almostFull = (total: number, free: number) => free < Math.max(200e6, Math.min(5e9, total * 0.05))
