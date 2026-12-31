// How well known each club is, from the club-status table of `game_db`.
// Translated from fm27-scout-code (MIT, Copyright (c) 2026 FM27 Scout contributors),
// crates/fm27-core/src/clubs.rs. See ./THIRD_PARTY.md.
//
// The table has a row per club, in the order of the club table and far behind it. A row is found
// by the club's id, which it has twice in a row: a rising row number comes before the pair, and
// the row's kind after it.

import { findBytes, readU8, readU16, readU32 } from './bytes.js'

const ORDINAL_OFFSET = -4
const KIND_OFFSET = 8
const REPUTATION_OFFSET = 11
const FULL_ROW = 0x0a
const SHORT_ROW = 0x0b // has no reputation
const ORDINAL_LIMIT = 200_000
const REPUTATION_MAX = 10_000
// Once the table is found, the next row is at most this far on.
const ROW_SEARCH_BYTES = 256 * 1024
// So many clubs missing in a row before the first hit mean there is no such table.
const MAX_MISSES = 16

/**
 * Each club's reputation, 1 to 10,000, by uid. Clubs without one are left out, and the result is
 * empty when the table isn't found.
 * @param {Uint8Array} gameDb
 * @param {Map<number, number>} uidByIndex club table index -> uid
 * @returns {Map<number, number>}
 */
export function readClubReputations(gameDb, uidByIndex) {
  const reputations = new Map()
  const inOrder = [...uidByIndex].sort(([a], [b]) => a - b)
  let cursor = 0
  let ordinal = 0
  let misses = 0
  let found = false
  for (const [index, uid] of inOrder) {
    if (index === 0) continue // the initial club's id isn't known
    const end = found ? Math.min(cursor + ROW_SEARCH_BYTES, gameDb.length) : gameDb.length
    const row = findRow(gameDb, uid - 1, cursor, end, ordinal)
    if (row === undefined) {
      if (!found && ++misses >= MAX_MISSES) break
      continue
    }
    found = true
    ordinal = readU32(gameDb, row + ORDINAL_OFFSET)
    cursor = row + KIND_OFFSET
    if (readU8(gameDb, row + KIND_OFFSET) !== FULL_ROW) continue
    const reputation = readU16(gameDb, row + REPUTATION_OFFSET)
    if (reputation >= 1 && reputation <= REPUTATION_MAX) reputations.set(uid, reputation)
  }
  return reputations
}

/** Where the id pair of the club's row starts, or undefined. */
function findRow(gameDb, id, start, end, previousOrdinal) {
  const pair = new Uint8Array(8)
  const view = new DataView(pair.buffer)
  view.setUint32(0, id, true)
  view.setUint32(4, id, true)
  for (
    let hit = findBytes(gameDb, pair, start, end);
    hit !== -1;
    hit = findBytes(gameDb, pair, hit + 1, end)
  ) {
    if (hit + ORDINAL_OFFSET < 0) continue
    const ordinal = readU32(gameDb, hit + ORDINAL_OFFSET)
    const kind = readU8(gameDb, hit + KIND_OFFSET)
    if (
      ordinal > previousOrdinal &&
      ordinal < ORDINAL_LIMIT &&
      (kind === FULL_ROW || kind === SHORT_ROW)
    ) {
      return hit
    }
  }
  return undefined
}
