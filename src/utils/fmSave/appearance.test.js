import { describe, expect, it } from 'vitest'
import { readAppearance } from './appearance.js'

/** The bytes from a birth date on, with the four appearance bytes at +5 to +8. */
const person = (...bytes) => new Uint8Array([32, 0, 0xda, 7, 7, ...bytes, 0, 0, 0])

describe('readAppearance', () => {
  it('reads known players as they look', () => {
    // Bytes from a real save.
    expect(readAppearance(person(0, 7, 1, 2), 0)).toEqual({
      ethnicity: 'Northern European',
      hairColour: 'Light Blonde',
      hairLength: 'Short',
      skinTone: 2,
    }) // Erling Haaland
    expect(readAppearance(person(1, 15, 3, 6), 0)).toMatchObject({
      ethnicity: 'Mediterranean/Hispanic',
      hairLength: 'Long',
    }) // Marc Cucurella
    expect(readAppearance(person(10, 16, 2, 8), 0)).toMatchObject({
      ethnicity: 'East Asian',
      hairColour: 'Jet Black',
    }) // Kaoru Mitoma
  })

  it('gives nothing rather than a guess when a byte is off its scale', () => {
    for (const bytes of [
      [11, 7, 1, 2],
      [0, 0, 1, 2],
      [0, 19, 1, 2],
      [0, 7, 5, 2],
      [0, 7, 1, 21],
    ]) {
      expect(readAppearance(person(...bytes), 0)).toBeUndefined()
    }
    expect(readAppearance(new Uint8Array(6), 0)).toBeUndefined()
  })
})
