import { expect, test } from 'vitest'
import { almostFull } from './format'

test('warns only when the NAS is really almost full', () => {
  const MB = 1024 ** 2
  expect(almostFull(352 * MB, 344 * MB)).toBe(false) // FRITZ!Box internal memory
  expect(almostFull(352 * MB, 100 * MB)).toBe(true)
  expect(almostFull(2e12, 50e9)).toBe(false)
  expect(almostFull(2e12, 4e9)).toBe(true)
})
