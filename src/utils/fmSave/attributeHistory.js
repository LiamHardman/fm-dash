// Monthly attribute snapshots of the managed club's players, from their game_db record.
// FM-Dash's own decode, see docs/FM27_ATTRIBUTE_HISTORY.md.
//
//   u32 count, then count blocks of 69 bytes, oldest first:
//     @0      u8  always 2
//     @1..47  u8  attributes, 1..100, in HISTORY_ATTRIBUTE_KEYS order
//     @48..68     not decoded
//
// The blocks carry no date. The game adds one at the start of each month, so the newest is that
// of the save's own month.

import { readU32 } from './bytes.js'
import { ATTRIBUTE_KEYS, PlayerLayout as L, storedAttributeIndex } from './layout.js'

export const SNAPSHOT_BYTES = 69
export const SNAPSHOT_LEAD = 2
// All but the feet and the hidden attributes.
export const HISTORY_ATTRIBUTE_KEYS = [
  'aerial_reach',
  'command_of_area',
  'communication',
  'eccentricity',
  'handling',
  'kicking',
  'reflexes',
  'rushing_out',
  'punching',
  'throwing',
  'one_on_ones',
  'crossing',
  'dribbling',
  'finishing',
  'heading',
  'long_shots',
  'long_throws',
  'marking',
  'passing',
  'penalty_taking',
  'free_kick_taking',
  'tackling',
  'technique',
  'first_touch',
  'corners',
  'aggression',
  'anticipation',
  'bravery',
  'vision',
  'decisions',
  'determination',
  'flair',
  'leadership',
  'off_the_ball',
  'positioning',
  'teamwork',
  'work_rate',
  'composure',
  'concentration',
  'acceleration',
  'agility',
  'balance',
  'pace',
  'stamina',
  'strength',
  'jumping_reach',
  'natural_fitness',
]
const STORED_INDEXES = HISTORY_ATTRIBUTE_KEYS.map((key) =>
  storedAttributeIndex(ATTRIBUTE_KEYS.indexOf(key))
)
const WIDTH = HISTORY_ATTRIBUTE_KEYS.length
const MAX_SNAPSHOTS = 1200 // a hundred years
const MAX_VALUE = 125 // as for the attributes of an edited player
// The newest snapshot is at most a month old: on average no attribute is further than this from
// the current one (0.05 on the reference save).
const MAX_MEAN_DRIFT = 3

/**
 * Find a player's snapshots between their record and `end`. Nothing marks the list, so it is
 * recognised by its shape and by its newest snapshot matching the current attributes.
 * @param {number} recordOffset the player's record (playerScan.js)
 * @returns {number[][]|undefined} oldest first, each in HISTORY_ATTRIBUTE_KEYS order
 */
export function readAttributeHistory(gameDb, recordOffset, end) {
  const current = STORED_INDEXES.map((i) => gameDb[recordOffset + L.ATTRIBUTES_OFFSET + i])
  for (let at = recordOffset + L.DECODE_EXTENT; at + 4 + SNAPSHOT_BYTES <= end; at++) {
    if (gameDb[at + 4] !== SNAPSHOT_LEAD) continue
    const count = readU32(gameDb, at)
    if (count < 1 || count > MAX_SNAPSHOTS || at + 4 + count * SNAPSHOT_BYTES > end) continue
    const snapshots = readSnapshots(gameDb, at + 4, count)
    if (snapshots && meanDrift(snapshots[count - 1], current) <= MAX_MEAN_DRIFT) return snapshots
  }
  return undefined
}

function readSnapshots(gameDb, start, count) {
  const snapshots = []
  for (let i = 0; i < count; i++) {
    const at = start + i * SNAPSHOT_BYTES
    if (gameDb[at] !== SNAPSHOT_LEAD) return undefined
    const values = Array.from(gameDb.subarray(at + 1, at + 1 + WIDTH))
    if (values.some((value) => value < 1 || value > MAX_VALUE)) return undefined
    snapshots.push(values)
  }
  return snapshots
}

const meanDrift = (snapshot, current) =>
  snapshot.reduce((sum, value, i) => sum + Math.abs(value - current[i]), 0) / WIDTH
