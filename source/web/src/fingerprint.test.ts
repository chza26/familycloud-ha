import { createHash } from 'node:crypto'
import { expect, test } from 'vitest'
import { fingerprint, sha256 } from './fingerprint'

test('sha256 matches the reference implementation', () => {
  for (const n of [0, 1, 55, 56, 63, 64, 65, 1000, 800_001]) {
    const data = new Uint8Array(n).map((_, i) => (i * 31 + n) & 255)
    expect(sha256(data)).toBe(createHash('sha256').update(data).digest('hex'))
  }
})

// The same values are checked against the Go side in fingerprint_test.go.
test('fingerprint of small and large files', async () => {
  const make = (n: number) => new Blob([new Uint8Array(n).map((_, i) => (i * 7) & 255)])
  expect(await fingerprint(make(1000))).toMatchInlineSnapshot(`"fb9b2f49a2b113ea932168f70e417cb737e11cceb8ba435f35fa4bb8b46a2ffe"`)
  expect(await fingerprint(make(3_000_001))).toMatchInlineSnapshot(`"01fbc925785750e299f5c6c2bb4d29054bf9a759e5a6b7a01440b4c6916405fb"`)
})
