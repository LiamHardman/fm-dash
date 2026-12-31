// When a player's last contract ended, which FM keeps for players without a club. FM-Dash's own
// decode; how it was checked is in docs/TRANSFER_INTEREST.md.
//
// It is in a block between the player record and its closing person header:
//   [date] [date] [6 bytes] 03 00 00 00 01 ff ff ... [date the last contract ended]

import { byteSearcher } from './bytes.js'
import { decodeDate } from './layout.js'

const findBlock = byteSearcher(new Uint8Array([0x03, 0x00, 0x00, 0x00, 0x01, 0xff, 0xff]))
const DATE_BEFORE_OFFSET = -14
const END_OFFSET = 58

/**
 * The ISO date on or before `clock` that the player's last contract ended, or undefined. The last
 * block that fits before `searchEnd` counts.
 */
export function readLastContractEnd(gameDb, searchStart, searchEnd, clock) {
  let end
  for (
    let hit = findBlock(gameDb, searchStart, searchEnd);
    hit !== -1;
    hit = findBlock(gameDb, hit + 1, searchEnd)
  ) {
    if (hit + DATE_BEFORE_OFFSET < searchStart || hit + END_OFFSET + 4 > searchEnd) continue
    if (!decodeDate(gameDb, hit + DATE_BEFORE_OFFSET)) continue
    const date = decodeDate(gameDb, hit + END_OFFSET)
    if (date && date <= clock) end = date
  }
  return end
}
