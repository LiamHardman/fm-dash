// Player traits (the game's preferred moves): 64 bits just before a person's names.
// Offset and names from fm27-scout-code (MIT, Copyright (c) 2026 FM27 Scout contributors),
// crates/fm27-core/src/layout/player.rs; how they were checked is in docs/FM27_TRAITS.md.
//
// The labels are what the CSV carries, and src/api/player_traits.go reads them back.

import { readU32 } from './bytes.js'
import { PersonLayout as P } from './layout.js'

// By bit. A bit without a label is left out: 48 should be "Uses long throw to start counter
// attacks", but who has it does not fit that, and 53 is never set.
export const TRAIT_LABELS = [
  'Runs with ball down left',
  'Runs with ball down right',
  'Runs with ball through centre',
  'Gets into opposition area',
  'Moves into channels',
  'Gets forward whenever possible',
  'Plays short simple passes',
  'Tries killer balls often',
  'Shoots from distance',
  'Shoots with power',
  'Places shots',
  'Curls ball',
  'Likes to round keeper',
  'Likes to try to beat offside trap',
  'Uses outside of foot',
  'Marks opponent tightly',
  'Winds up opponents',
  'Argues with officials',
  'Plays with back to goal',
  'Comes deep to get ball',
  'Plays one-twos',
  'Likes to lob keeper',
  'Dictates tempo',
  'Attempts overhead kicks',
  'Looks for pass rather than attempting to score',
  'Plays no through balls',
  'Stops play',
  'Knocks ball past opponent',
  'Moves ball to right foot before dribble attempt',
  'Moves ball to left foot before dribble attempt',
  'Dwells on ball',
  "Arrives late in opponents' area",
  'Tries to play way out of trouble',
  'Stays back at all times',
  'Avoids using weaker foot',
  'Tries tricks',
  'Tries long range free kicks',
  'Dives into tackles',
  'Does not dive into tackles',
  'Cuts inside from both wings',
  'Hugs line',
  'Gets crowd going',
  'Tries first time shots',
  'Tries long range passes',
  'Likes ball played into feet',
  'Hits free kicks with power',
  'Likes to beat opponent repeatedly',
  'Likes to switch ball to wide areas',
  undefined, // 48
  'Plays football for as long as possible',
  'Possesses long flat throw',
  'Runs with ball often',
  'Runs with ball rarely',
  undefined, // 53
  'Does not move into channels',
  'Plays ball with feet',
  'Refrains from taking long shots',
  'Cuts inside from left wing',
  'Cuts inside from right wing',
  'Crosses early',
  'Brings ball out of defence',
  'Demands to take free kicks',
  'Demands to take penalties',
  'Will retire at top',
]

/** The labels of a person's traits, in the game's own order. */
export function readTraits(gameDb, blockStart) {
  const at = blockStart + P.TRAIT_BITS_OFFSET_FROM_BLOCK_START
  // Two halves, as a number does not hold 64 bits.
  const halves = [readU32(gameDb, at) ?? 0, readU32(gameDb, at + 4) ?? 0]
  return TRAIT_LABELS.filter((label, bit) => label && (halves[bit >> 5] >>> (bit & 31)) & 1)
}
