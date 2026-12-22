import { describe, expect, it } from 'vitest'
import { byteSearcher, findBytes } from './bytes.js'

const allMatches = (find, from, end) => {
  const hits = []
  for (let at = find(from, end); at !== -1; at = find(at + 1, end)) hits.push(at)
  return hits
}

describe('byteSearcher', () => {
  it('finds what findBytes finds, in every range, for the needle shapes a save uses', () => {
    // A small alphabet with long runs makes overlapping and near matches common.
    let seed = 7
    const random = (n) => {
      seed = (seed * 1103515245 + 12345) & 0x7fffffff
      return (seed >> 8) % n
    }
    const alphabet = [0x00, 0x01, 0x6c, 0x07, 0xff]
    const haystack = new Uint8Array(20_000)
    for (let i = 0; i < haystack.length; ) {
      const byte = alphabet[random(alphabet.length)]
      for (let run = random(10) === 0 ? 20 : 1; run > 0 && i < haystack.length; run--)
        haystack[i++] = byte
    }
    const marker = [0x01, 0x00, 0x6c, 0x07]
    haystack.set([...marker, ...marker, ...marker], 500)
    haystack.set(marker, haystack.length - marker.length)
    const needles = [marker, [...marker, ...marker], [0xff, 0xff, 0xff], [0x07], [0, 0, 1]]
    needles.push([...new Array(16).fill(0xff), 0x01])
    for (const needle of needles) {
      const find = byteSearcher(needle)
      for (const [from, end] of [
        [0, undefined],
        [501, 509],
        [3, 9_999],
        [19_990, 30_000],
        [40, 41],
        [50, 40],
      ]) {
        const expected = allMatches((a, b) => findBytes(haystack, needle, a, b), from, end)
        expect(allMatches((a, b) => find(haystack, a, b), from, end)).toEqual(expected)
      }
    }
  })
})
