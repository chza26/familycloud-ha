// The home network runs over plain HTTP, where browsers do not offer
// crypto.subtle. So this is a small SHA-256 of our own.

const K = new Uint32Array(64)
const H0 = new Uint32Array(8)
{
  const frac = (x: number) => ((x - Math.floor(x)) * 4294967296) >>> 0
  let n = 0
  for (let p = 2; n < 64; p++) {
    let prime = true
    for (let d = 2; d * d <= p; d++) if (p % d === 0) prime = false
    if (!prime) continue
    if (n < 8) H0[n] = frac(Math.sqrt(p))
    K[n++] = frac(Math.cbrt(p))
  }
}

export function sha256(data: Uint8Array): string {
  const len = data.length
  const padded = new Uint8Array(((len + 8) >> 6) * 64 + 64)
  padded.set(data)
  padded[len] = 0x80
  const view = new DataView(padded.buffer)
  view.setUint32(padded.length - 8, Math.floor(len / 536870912))
  view.setUint32(padded.length - 4, (len << 3) >>> 0)
  const h = Uint32Array.from(H0)
  const w = new Uint32Array(64)
  const rot = (x: number, n: number) => (x >>> n) | (x << (32 - n))
  for (let off = 0; off < padded.length; off += 64) {
    for (let i = 0; i < 16; i++) w[i] = view.getUint32(off + i * 4)
    for (let i = 16; i < 64; i++) {
      const a = w[i - 15]
      const b = w[i - 2]
      w[i] = w[i - 16] + (rot(a, 7) ^ rot(a, 18) ^ (a >>> 3)) + w[i - 7] + (rot(b, 17) ^ rot(b, 19) ^ (b >>> 10))
    }
    let [a, b, c, d, e, f, g, i7] = h
    for (let i = 0; i < 64; i++) {
      const t1 = (i7 + (rot(e, 6) ^ rot(e, 11) ^ rot(e, 25)) + ((e & f) ^ (~e & g)) + K[i] + w[i]) | 0
      const t2 = ((rot(a, 2) ^ rot(a, 13) ^ rot(a, 22)) + ((a & b) ^ (a & c) ^ (b & c))) | 0
      i7 = g
      g = f
      f = e
      e = (d + t1) | 0
      d = c
      c = b
      b = a
      a = (t1 + t2) | 0
    }
    h[0] += a
    h[1] += b
    h[2] += c
    h[3] += d
    h[4] += e
    h[5] += f
    h[6] += g
    h[7] += i7
  }
  return Array.from(h, (x) => x.toString(16).padStart(8, '0')).join('')
}

const PART = 256 * 1024

/** Same value as fingerprint() in internal/server/upload.go. */
export async function fingerprint(file: Blob): Promise<string> {
  const size = file.size
  const half = Math.floor(size / 2)
  const ranges = size > 3 * PART ? [0, half - (half % 2), size - PART] : [0]
  const parts: Uint8Array[] = [new TextEncoder().encode(`${size}:`)]
  for (const from of ranges) {
    const to = ranges.length === 1 ? size : from + PART
    parts.push(new Uint8Array(await file.slice(from, to).arrayBuffer()))
  }
  const all = new Uint8Array(parts.reduce((n, p) => n + p.length, 0))
  let at = 0
  for (const p of parts) {
    all.set(p, at)
    at += p.length
  }
  return sha256(all)
}
