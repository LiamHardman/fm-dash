// A person's ethnicity, skin tone and hair, from four bytes after their birth date.
// FM-Dash's own decode; how it was found and checked is in docs/FM27_APPEARANCE.md.
//
// The labels are what the CSV carries, and src/api/player_appearance.go reads them back.

import { readU8 } from './bytes.js'
import { FEMALE, MALE, PersonLayout as P } from './layout.js'

export const ETHNICITIES = [
  'Northern European',
  'Mediterranean/Hispanic',
  'North African/Middle Eastern',
  'African/Caribbean',
  'Asian',
  'South East Asian',
  'Pacific Islander',
  'Native American',
  'Native Australian',
  'Mixed Race',
  'East Asian',
]

// By stored value. 1-6 are FM's older, coarser scale and 7-18 a finer one; both are in use.
// The families are certain, the exact shade within one is a reading of known players.
export const HAIR_COLOURS = [
  undefined,
  'Blonde',
  'Light Brown',
  'Dark Brown',
  'Red',
  'Black',
  'Grey',
  'Light Blonde',
  'Dark Blonde',
  'Light Brown',
  'Brown',
  'Dark Brown',
  'Very Dark Brown',
  'Ginger',
  'Auburn',
  'Black',
  'Jet Black',
  'Light Grey',
  'Dark Grey',
]

export const HAIR_LENGTHS = ['Cropped', 'Short', 'Medium', 'Long', 'Bald']

export const SKIN_TONE_MAX = 20 // 0 is the lightest

/**
 * @returns {{ethnicity: string, skinTone: number, hairColour: string, hairLength: string}|undefined}
 *   undefined when any byte is outside its scale, which means the layout has moved
 */
export function readAppearance(gameDb, birthOffset) {
  const ethnicity = ETHNICITIES[readU8(gameDb, birthOffset + P.ETHNICITY_OFFSET_FROM_BIRTH)]
  const hairColour = HAIR_COLOURS[readU8(gameDb, birthOffset + P.HAIR_COLOUR_OFFSET_FROM_BIRTH)]
  const hairLength = HAIR_LENGTHS[readU8(gameDb, birthOffset + P.HAIR_LENGTH_OFFSET_FROM_BIRTH)]
  const skinTone = readU8(gameDb, birthOffset + P.SKIN_TONE_OFFSET_FROM_BIRTH)
  if (!ethnicity || !hairColour || !hairLength || !(skinTone <= SKIN_TONE_MAX)) return undefined
  return { ethnicity, skinTone, hairColour, hairLength }
}

/** The Gender cell. */
export function genderLabel(gender) {
  if (gender === FEMALE) return 'Female'
  return gender === MALE ? 'Male' : undefined
}
