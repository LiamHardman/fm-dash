// Player career history: every past season of every player (club, apps, goals, assists,
// rating), from three parts of the save. FM-Dash's own decode; the layout and how it was
// found are in docs/FM27_CAREER_HISTORY.md.
//
// 1. `player_stats_hist_dt`: fixed 168-byte rows (one person, year, team, competition) with
//    no player key.
// 2. The index frame, unlisted, after `non_pl_hist_ls`: one ordered list of rows per slot.
// 3. Each player's slot, in game_db between the player record and its closing person header.
//
// Everything is checked as it is read, so a moved layout fails closed: the import goes on
// without career history and the report says why.

import { byteSearcher, parseError, readI32, readU16, readU32 } from './bytes.js'
import { SEASON_STATS_REGION } from './seasonStats.js'

export const HISTORY_SECTION = 'player_stats_hist_dt'
export const HISTORY_HEADER = [0x03, 0x01, 0x74, 0x6d, 0x63, 0x2e, 0x07, 0x00] // "tmc." 7
export const HISTORY_ROW_BYTES = 168
export const INDEX_HEADER = [0x03, 0x01, 0x74, 0x61, 0x64, 0x2e, 0x04, 0x00] // "tad." 4
// The footer repeats the row size and the history section's schema.
export const INDEX_FOOTER = [HISTORY_ROW_BYTES, 0x00, 0x00, 0x00, 0x07, 0x00]
// The slot sits among dates of four bytes ([u16 day][u16 year]):
//   [date] [u8] [date] [date] [i32 slot] [i32] [date]
// Any of them can be empty (day 1 of 1900). At least one of the two before the slot is.
export const EMPTY_DATE = [0x01, 0x00, 0x6c, 0x07]
const EMPTY_DATE_VALUE = 0x076c0001
const findEmptyDate = byteSearcher(EMPTY_DATE)
const DATES_FROM_SLOT = [-13, -8, -4, 8]
const YEAR_MIN = 1950
const YEAR_MAX = 2100
const DAY_MASK = 0x1ff // the bits above hold flags
const SLOT_LIMIT = 10_000_000 // far above the ~170,000 of the largest saves seen
export const NO_HISTORY = -1
// Players whose own history can't be read lose just that, up to this share of the players with
// a slot. More than that means the layout moved, and no career can be trusted.
export const MAX_UNREADABLE_SHARE = 0.01
export const CURRENT_SEASON = 0 // the year of the entry for the current season

// A season's kind, derived when rows are folded (the row has no kind field of its own).
export const ROW_KIND_CLUB = 7
// Seasons without a team that still hold minutes (0.2% of seasons on the reference save).
// What they are is open: they look like international caps (a few games a year, beside a
// club season) but only 118 of 5,604 current-season internationals lines appear as one, so
// they are shown as an unknown team and kept out of club totals. Seasons without a team or
// minutes are spells without a club.
export const ROW_KIND_UNATTRIBUTED = 8

// Row fields: [name, offset, width]. Width 1 = u8, 2 = u16, 4 = i32.
const ROW_FIELDS = [
  ['team', 1, 4], // -1: no club (or an unknown team)
  ['year', 11, 2], // the season's first year
  ['ratingSum', 13, 2], // tenths of a rating point
  ['minutes', 15, 2],
  ['starts', 24, 1],
  ['subs', 25, 1],
  ['rated', 26, 1],
  ['goals', 27, 1],
  ['assists', 28, 1],
]

const startsWith = (bytes, prefix) => prefix.every((byte, i) => bytes[i] === byte)

function isDate(bytes, at) {
  if (readU32(bytes, at) === EMPTY_DATE_VALUE) return true
  const year = readU16(bytes, at + 2)
  return year >= YEAR_MIN && year <= YEAR_MAX && (readU16(bytes, at) & DAY_MASK) <= 366
}

/**
 * A player's history slot from their game_db window: that of the last place before the closing
 * person header with the dates that surround a slot.
 * @returns {number|undefined} the slot, NO_HISTORY when the player has none, or undefined
 *   when the window holds no slot
 */
export function readHistorySlot(gameDb, searchStart, closingOffset) {
  let slot
  for (
    let hit = findEmptyDate(gameDb, searchStart, closingOffset);
    hit !== -1;
    hit = findEmptyDate(gameDb, hit + 1, closingOffset)
  ) {
    for (const at of [hit + 4, hit + 8]) {
      if (at + DATES_FROM_SLOT[0] < searchStart || at + 12 > closingOffset) continue
      const value = readI32(gameDb, at)
      if (value < NO_HISTORY || value >= SLOT_LIMIT) continue
      if (DATES_FROM_SLOT.every((offset) => isDate(gameDb, at + offset))) slot = value
    }
  }
  return slot
}

/** The number of history rows the section declares. */
export function historyRowCount(save) {
  const size = save.sectionEntry(HISTORY_SECTION).decompressedSize
  const rows = (size - HISTORY_HEADER.length) / HISTORY_ROW_BYTES
  if (!Number.isInteger(rows) || rows < 0) {
    throw parseError(`the career-history section is ${size} bytes, not whole rows`)
  }
  return rows
}

/**
 * Check and index the career-history index frame.
 * @returns {{ body: Uint8Array, listAt: Int32Array, slots: number, rowCount: number }}
 *   listAt[slot] is the byte position of that slot's list (its count word)
 */
export function parseCareerIndex(body, rowCount) {
  if (!startsWith(body, INDEX_HEADER)) {
    throw parseError('the career-history index does not start with its header')
  }
  const limit = rowCount * HISTORY_ROW_BYTES
  const need = (at, bytes, what) => {
    if (at + bytes > body.length) throw parseError(`the career-history index ${what} is truncated`)
  }
  let at = INDEX_HEADER.length

  // Part 1: retired persons' rows, absolute offsets. Only checked, not used.
  need(at, 4, 'retired count')
  const retired = readU32(body, at)
  at += 4
  need(at, retired * 4, 'retired list')
  for (let k = 0; k < retired; k++, at += 4) {
    const offset = readU32(body, at)
    if (offset % HISTORY_ROW_BYTES !== 0 || offset >= limit) {
      throw parseError(`the career-history index names byte ${offset}, not a history row`)
    }
  }

  // Part 2: one counted list per slot.
  need(at, 4, 'slot count')
  const slots = readU32(body, at)
  at += 4
  if (slots * 4 > body.length - at) {
    throw parseError(`the career-history index counts ${slots} slots`)
  }
  const listAt = new Int32Array(slots)
  for (let slot = 0; slot < slots; slot++) {
    need(at, 4, 'list count')
    listAt[slot] = at
    const count = readU32(body, at)
    need(at + 4, count * 4, 'list')
    at += 4 + count * 4
  }

  // Free list: the empty slots. Then the footer, which must end the frame.
  need(at, 4, 'free-list count')
  const free = readU32(body, at)
  at += 4
  need(at, free * 4, 'free list')
  for (let k = 0; k < free; k++, at += 4) {
    const slot = readU32(body, at)
    if (slot >= slots || readU32(body, listAt[slot]) !== 0) {
      throw parseError(`the career-history free list names slot ${slot}, which is not empty`)
    }
  }
  if (at + INDEX_FOOTER.length !== body.length || !startsWith(body.subarray(at), INDEX_FOOTER)) {
    throw parseError('the career-history index does not end with its footer')
  }
  return { body, listAt, slots, rowCount }
}

/**
 * The history rows of one slot, oldest first. The list stores each entry as the row's
 * byte offset minus the previous stored value: row[k] = v[k] + v[k-1], in 32-bit arithmetic
 * (the stored values wrap round on long careers).
 */
export function careerRows(index, slot) {
  if (slot < 0 || slot >= index.slots) {
    throw parseError(`history slot ${slot} is outside the index's ${index.slots} slots`)
  }
  const { body, rowCount } = index
  const at = index.listAt[slot]
  const count = readU32(body, at)
  const rows = new Array(count)
  let previous = 0
  for (let k = 0; k < count; k++) {
    const stored = readI32(body, at + 4 + 4 * k)
    const offset = (stored + previous) >>> 0
    previous = stored
    const row = offset / HISTORY_ROW_BYTES
    if (!Number.isInteger(row) || row < 0 || row >= rowCount) {
      throw parseError(`history slot ${slot} names byte ${offset}, not a history row`)
    }
    rows[k] = row
  }
  return rows
}

/**
 * Find the index frame: among the unlisted frames after non_pl_hist_ls with the index's
 * header (peeked, not decompressed), the first, largest first, that checks out whole. Peeking
 * still decodes a block, so the smaller frames are only peeked at when the larger ones fail.
 */
export async function readCareerIndex(save, rowCount) {
  const frames = await save.unlistedFrames(SEASON_STATS_REGION)
  frames.sort((a, b) => b.compressedSize - a.compressedSize)
  let lastError
  for (const span of frames) {
    const head = await save.peekFrame(span, INDEX_HEADER.length, 'a career-history candidate')
    if (head.length !== INDEX_HEADER.length || !startsWith(head, INDEX_HEADER)) continue
    const body = await save.readFrame(span, 'a career-history candidate')
    try {
      return parseCareerIndex(body, rowCount)
    } catch (error) {
      lastError = error
    }
  }
  throw parseError(
    `no frame after "${SEASON_STATS_REGION}" holds the career-history index` +
      (lastError ? ` (${lastError.message})` : '')
  )
}

/** Decode the fields FM-Dash uses from one row. */
export function decodeRow(bytes, offset) {
  const row = {}
  for (const [name, at, width] of ROW_FIELDS) {
    const p = offset + at
    row[name] =
      width === 1
        ? bytes[p]
        : width === 2
          ? bytes[p] | (bytes[p + 1] << 8)
          : bytes[p] | (bytes[p + 1] << 8) | (bytes[p + 2] << 16) | (bytes[p + 3] << 24)
  }
  return row
}

/**
 * Stream the history section and call onRow(target, row) for each row whose
 * wanted[rowNumber] is a target (>= 0). Rows that span two decompressed chunks are joined.
 */
export async function streamHistoryRows(save, rowCount, wanted, onRow) {
  const carry = new Uint8Array(HISTORY_ROW_BYTES)
  let carried = 0
  let headerSeen = 0
  let row = 0
  const emit = (bytes, offset) => {
    if (row >= rowCount)
      throw parseError('the career-history section holds more rows than it declares')
    const target = wanted[row]
    if (target >= 0) onRow(target, decodeRow(bytes, offset))
    row++
  }
  await save.streamSection(HISTORY_SECTION, (chunk) => {
    let at = 0
    while (headerSeen < HISTORY_HEADER.length && at < chunk.length) {
      if (chunk[at] !== HISTORY_HEADER[headerSeen]) {
        throw parseError('the career-history section does not start with its header')
      }
      headerSeen++
      at++
    }
    if (carried > 0) {
      const take = Math.min(HISTORY_ROW_BYTES - carried, chunk.length - at)
      carry.set(chunk.subarray(at, at + take), carried)
      carried += take
      at += take
      if (carried < HISTORY_ROW_BYTES) return
      emit(carry, 0)
      carried = 0
    }
    for (; at + HISTORY_ROW_BYTES <= chunk.length; at += HISTORY_ROW_BYTES) emit(chunk, at)
    if (at < chunk.length) {
      carry.set(chunk.subarray(at), 0)
      carried = chunk.length - at
    }
  })
  if (carried !== 0 || row !== rowCount) {
    throw parseError(`the career-history section ends after ${row} of ${rowCount} rows`)
  }
}

const SUMMED = ['starts', 'subs', 'goals', 'assists', 'minutes', 'ratingSum', 'rated']

/** Decoded rows held as one typed array per field. */
class RowColumns {
  constructor(length) {
    this.columns = {}
    for (const [name, , width] of ROW_FIELDS) {
      this.columns[name] =
        width === 1
          ? new Uint8Array(length)
          : width === 2
            ? new Uint16Array(length)
            : new Int32Array(length)
    }
  }

  set(index, row) {
    for (const [name] of ROW_FIELDS) this.columns[name][index] = row[name]
  }

  rows(first, count) {
    const out = new Array(count)
    for (let k = 0; k < count; k++) {
      const row = {}
      for (const [name] of ROW_FIELDS) row[name] = this.columns[name][first + k]
      out[k] = row
    }
    return out
  }
}

/**
 * Fold a player's rows (oldest first) into one entry per season and team: a club season is
 * usually split into a row per competition.
 */
export function foldSeasons(rows) {
  const seasons = []
  const byKey = new Map()
  for (const row of rows) {
    const key = `${row.year}:${row.team}`
    let season = byKey.get(key)
    if (!season) {
      season = { year: row.year, team: row.team }
      for (const name of SUMMED) season[name] = 0
      byKey.set(key, season)
      seasons.push(season)
    }
    for (const name of SUMMED) season[name] += row[name]
  }
  for (const season of seasons) {
    season.kind =
      season.team === NO_HISTORY && season.minutes > 0 ? ROW_KIND_UNATTRIBUTED : ROW_KIND_CLUB
  }
  return seasons
}

// A packed career: SEASON_FIELDS.length numbers per season. year 0 = the current season,
// read from the season-statistics frame.
export const SEASON_FIELDS = ['year', 'kind', 'team', ...SUMMED]

/** Seasons as one Int32Array (a whole save's careers as objects would be ~150 MB). */
export function packSeasons(seasons) {
  const packed = new Int32Array(seasons.length * SEASON_FIELDS.length)
  seasons.forEach((season, i) => {
    SEASON_FIELDS.forEach((name, k) => {
      packed[i * SEASON_FIELDS.length + k] = season[name] ?? 0
    })
  })
  return packed
}

/** The inverse of packSeasons. */
export function unpackSeasons(packed) {
  const seasons = []
  for (let at = 0; at < packed.length; at += SEASON_FIELDS.length) {
    const season = {}
    SEASON_FIELDS.forEach((name, k) => {
      season[name] = packed[at + k]
    })
    seasons.push(season)
  }
  return seasons
}

/**
 * The current season's Overall line as a career entry, when the history does not already
 * hold it: in-progress seasons of some leagues are only in the season-statistics frame.
 * @param {object[]} seasons the player's folded seasons
 * @param {object|null|undefined} line the player's seasonStats (seasonStats.js)
 */
export function currentSeasonEntry(seasons, line, teamId) {
  if (!line || line.minutes === 0) return undefined
  const recorded = seasons.some(
    (season) =>
      season.kind === ROW_KIND_CLUB &&
      season.minutes === line.minutes &&
      season.starts === line.starts &&
      season.subs === line.subs
  )
  if (recorded) return undefined
  const entry = { year: CURRENT_SEASON, kind: ROW_KIND_CLUB, team: teamId ?? NO_HISTORY }
  for (const name of SUMMED) entry[name] = line[name] ?? 0
  return entry
}

/**
 * The row list of every player with a slot. A player whose slot is bad, or shared with another
 * player, is left out and counted; too many of them throws (see MAX_UNREADABLE_SHARE).
 * @returns {{ lists: Map<object, number[]>, unreadable: number }}
 */
function readableLists(index, players) {
  const lists = new Map()
  const ownerOf = new Map() // slot -> the first player to name it
  const unreadable = new Set()
  let withSlot = 0
  let firstError
  for (const player of players) {
    const slot = player.historySlot
    if (slot === undefined || slot === NO_HISTORY) continue
    withSlot++
    try {
      const rows = careerRows(index, slot)
      const other = ownerOf.get(slot)
      if (other) {
        unreadable.add(other)
        lists.delete(other)
        throw parseError(`two players claim history slot ${slot}`)
      }
      ownerOf.set(slot, player)
      lists.set(player, rows)
    } catch (error) {
      firstError ??= error
      unreadable.add(player)
    }
  }
  if (unreadable.size > withSlot * MAX_UNREADABLE_SHARE) throw firstError
  return { lists, unreadable: unreadable.size }
}

/**
 * Give each player with history `player.career`: their seasons, oldest first, plus the
 * current season when only the season-statistics frame has it. Players need `historySlot`
 * (parse.js) and, for the current season, `seasonStats`. When the history can't be read
 * `player.career` stays undefined, a warning is added and the import goes on.
 */
export async function attachCareerHistory(save, players, warnings, onProgress = () => {}) {
  const started = performance.now()
  let withCareer = 0
  let careerRowsRead = 0
  try {
    const rowCount = historyRowCount(save)
    let index = await readCareerIndex(save, rowCount)
    onProgress({ stage: 'career', current: 1, total: 3 })

    // Number each wanted row by its place in its owner's list, so rows arrive in row order
    // but land in career order.
    const wanted = new Int32Array(rowCount).fill(-1)
    const owners = []
    let targets = 0
    const { lists, unreadable } = readableLists(index, players)
    for (const [player, rows] of lists) {
      if (rows.length === 0) continue
      owners.push([player, targets, rows.length])
      for (const row of rows) {
        if (wanted[row] !== -1) throw parseError(`two players claim history row ${row}`)
        wanted[row] = targets++
      }
    }
    index = undefined
    onProgress({ stage: 'career', current: 2, total: 3 })

    // Columns, not row objects: ~1.7M rows on a long career save.
    const columns = new RowColumns(targets)
    await streamHistoryRows(save, rowCount, wanted, (target, row) => columns.set(target, row))
    careerRowsRead = targets
    if (unreadable > 0) {
      warnings.push(
        `career history unavailable for ${unreadable} ${unreadable === 1 ? 'player' : 'players'}`
      )
    }
    const ownerOf = new Map(owners.map(([player, first, count]) => [player, [first, count]]))
    for (const player of players) {
      const span = ownerOf.get(player)
      const seasons = span ? foldSeasons(columns.rows(span[0], span[1])) : []
      const current = currentSeasonEntry(seasons, player.seasonStats, player.teamId)
      if (current) seasons.push(current)
      if (seasons.length === 0) continue
      player.career = packSeasons(seasons)
      withCareer++
    }
  } catch (error) {
    for (const player of players) player.career = undefined
    withCareer = 0
    warnings.push(`career history unavailable: ${error.message}`)
  }
  return {
    withCareer,
    careerRows: careerRowsRead,
    careerMs: Math.round(performance.now() - started),
  }
}
