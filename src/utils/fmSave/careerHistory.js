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
import {
  advancedBlockMissing,
  DETAIL_LINE_FIELDS,
  DETAIL_STATS,
  detailStats,
  SEASON_STATS_REGION,
} from './seasonStats.js'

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

// A row's competition: the same numbers as the slots of the season-statistics frame, whose
// Overall line is the sum of 1 (league), 2 (cups) and 3 (continental).
export const COMPETITION_FRIENDLY = 0 // left out of careers
export const COMPETITION_INTERNATIONAL = 4

// A season's kind. One without a team or minutes is a spell without a club.
export const ROW_KIND_CLUB = 7
export const ROW_KIND_INTERNATIONAL = 8 // a year's internationals; the row's team is the club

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
  ['competition', 31, 1],
]
// The fields of DETAIL_STATS that rows hold: those of a season-statistics line, moved along.
const DETAIL_OFFSETS = { conceded: 17, cleanSheets: 22 }
const DETAIL_SHIFT = 13
const ROW_DETAILS = DETAIL_LINE_FIELDS.map(([name, at, width]) => [
  name,
  DETAIL_OFFSETS[name] ?? at + DETAIL_SHIFT,
  width,
])
const DISTANCE = ROW_DETAILS.findIndex(([name]) => name === 'distanceTenths')
const POSSESSION_LOST = ROW_DETAILS.findIndex(([name]) => name === 'possessionLost')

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
 * Stream the history section and call onRow(target, row, bytes, offset) for each row whose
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
    if (target >= 0) onRow(target, decodeRow(bytes, offset), bytes, offset)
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

const played = (season) => season.starts + season.subs > 0

const DETAIL_CHUNK_ROWS = 16_384

/**
 * The DETAIL_STATS of rows, as 16-bit words in chunks: under half of the rows have matches, and
 * how many is not known before they are read.
 */
class RowDetails {
  constructor(length) {
    this.at = new Int32Array(length).fill(-1)
    this.chunks = []
    this.count = 0
  }

  add(index, minutes, bytes, offset) {
    const place = this.count % DETAIL_CHUNK_ROWS
    if (place === 0) this.chunks.push(new Uint16Array(DETAIL_CHUNK_ROWS * DETAIL_STATS.length))
    const chunk = this.chunks.at(-1)
    const first = place * DETAIL_STATS.length
    ROW_DETAILS.forEach(([, at, width], k) => {
      const p = offset + at
      chunk[first + k] = width === 1 ? bytes[p] : bytes[p] | (bytes[p + 1] << 8)
    })
    const missing = advancedBlockMissing({
      minutes,
      distanceTenths: chunk[first + DISTANCE],
      possessionLost: chunk[first + POSSESSION_LOST],
    })
    chunk[first + ROW_DETAILS.length] = missing ? 0 : minutes
    this.at[index] = this.count++
  }

  get(index) {
    const row = this.at[index]
    if (row === -1) return undefined
    const chunk = this.chunks[Math.floor(row / DETAIL_CHUNK_ROWS)]
    const first = (row % DETAIL_CHUNK_ROWS) * DETAIL_STATS.length
    return DETAIL_STATS.map((_, k) => {
      const value = chunk[first + k]
      return ROW_DETAILS[k]?.[2] < 0 ? (value << 16) >> 16 : value
    })
  }
}

/** Decoded rows held as one typed array per field. */
class RowColumns {
  constructor(length) {
    this.details = new RowDetails(length)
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

  set(index, row, bytes, offset) {
    for (const [name] of ROW_FIELDS) this.columns[name][index] = row[name]
    if (row.competition !== COMPETITION_FRIENDLY && played(row)) {
      this.details.add(index, row.minutes, bytes, offset)
    }
  }

  rows(first, count) {
    const out = new Array(count)
    for (let k = 0; k < count; k++) {
      const row = {}
      for (const [name] of ROW_FIELDS) row[name] = this.columns[name][first + k]
      row.stats = this.details.get(first + k)
      out[k] = row
    }
    return out
  }
}

/**
 * Fold a player's rows (oldest first), which are one per competition, into an entry per season
 * and team, plus one per season for internationals. Friendlies are left out. Every spell at a
 * club has a league row, played or not, so none is lost with them.
 */
export function foldSeasons(rows) {
  const seasons = []
  const byKey = new Map()
  for (const row of rows) {
    if (row.competition === COMPETITION_FRIENDLY) continue
    if (row.competition > COMPETITION_INTERNATIONAL) {
      throw parseError(`a history row has the unknown competition kind ${row.competition}`)
    }
    const international = row.competition === COMPETITION_INTERNATIONAL
    if (international && !played(row)) continue
    const team = international ? NO_HISTORY : row.team
    const kind = international ? ROW_KIND_INTERNATIONAL : ROW_KIND_CLUB
    const key = `${row.year}:${kind}:${team}`
    let season = byKey.get(key)
    if (!season) {
      season = { year: row.year, kind, team }
      for (const name of SUMMED) season[name] = 0
      byKey.set(key, season)
      seasons.push(season)
    }
    for (const name of SUMMED) season[name] += row[name]
    if (row.stats) {
      season.stats = season.stats ? season.stats.map((value, k) => value + row.stats[k]) : row.stats
    }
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

/**
 * The DETAIL_STATS of the seasons with appearances, in their order, as zigzag varints
 * (Go's binary.Varint reads them in src/api/career_history.go).
 */
export function packStats(seasons) {
  const bytes = []
  for (const season of seasons) {
    if (!played(season)) continue
    for (let k = 0; k < DETAIL_STATS.length; k++) {
      const value = season.stats?.[k] ?? 0
      let rest = ((value << 1) ^ (value >> 31)) >>> 0
      while (rest > 0x7f) {
        bytes.push((rest & 0x7f) | 0x80)
        rest >>>= 7
      }
      bytes.push(rest)
    }
  }
  return new Uint8Array(bytes)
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
 * The current season's lines as career entries, one per team and one for internationals, but for
 * those that the history already holds: a spell that ended with a move has its rows there, and so
 * do in-progress seasons of some leagues.
 * @param {object[]} seasons the player's folded seasons
 * @param {{ teamId?: number, seasonStats?: object|null, seasonStints?: object[],
 *   internationalStats?: object }} player with what attachSeasonStats (parse.js) gave them
 */
export function currentSeasonEntries(seasons, player) {
  const { teamId, seasonStats, seasonStints, internationalStats } = player
  const lines = (seasonStints ?? [{ line: seasonStats }]).map((stint) => ({
    kind: ROW_KIND_CLUB,
    team: stint.teamId ?? teamId ?? NO_HISTORY,
    line: stint.line,
  }))
  lines.push({ kind: ROW_KIND_INTERNATIONAL, team: NO_HISTORY, line: internationalStats })
  const entries = []
  for (const { kind, team, line } of lines) {
    if (!line || line.minutes === 0) continue
    const recorded = seasons.some(
      (season) =>
        season.kind === kind &&
        season.minutes === line.minutes &&
        season.starts === line.starts &&
        season.subs === line.subs
    )
    if (recorded) continue
    const entry = { year: CURRENT_SEASON, kind, team }
    for (const name of SUMMED) entry[name] = line[name] ?? 0
    entry.stats = detailStats(line)
    entries.push(entry)
  }
  return entries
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
 * current season when only the season-statistics frame has it; and `player.careerStats`, the
 * rest of those seasons' statistics (packStats). Players need `historySlot` (parse.js) and, for
 * the current season, what attachSeasonStats gives them. When the history can't be read
 * `player.career` stays undefined, a warning is added and the import goes on.
 *
 * With teamOnly, only the managed club's players get theirs. Everyone is still checked, since a
 * share of unreadable players says little about a few dozen.
 */
export async function attachCareerHistory(
  save,
  players,
  warnings,
  onProgress = () => {},
  { teamOnly = false } = {}
) {
  const started = performance.now()
  let withCareer = 0
  let careerRowsRead = 0
  const readers = teamOnly ? players.filter((player) => player.managed) : players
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
      if (rows.length === 0 || (teamOnly && !player.managed)) continue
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
    await streamHistoryRows(save, rowCount, wanted, (target, row, bytes, offset) =>
      columns.set(target, row, bytes, offset)
    )
    careerRowsRead = targets
    if (unreadable > 0) {
      warnings.push(
        `career history unavailable for ${unreadable} ${unreadable === 1 ? 'player' : 'players'}`
      )
    }
    const ownerOf = new Map(owners.map(([player, first, count]) => [player, [first, count]]))
    for (const player of readers) {
      const span = ownerOf.get(player)
      const seasons = span ? foldSeasons(columns.rows(span[0], span[1])) : []
      seasons.push(...currentSeasonEntries(seasons, player))
      if (seasons.length === 0) continue
      player.career = packSeasons(seasons)
      player.careerStats = packStats(seasons)
      withCareer++
    }
  } catch (error) {
    for (const player of readers) {
      player.career = undefined
      player.careerStats = undefined
    }
    withCareer = 0
    warnings.push(`career history unavailable: ${error.message}`)
  }
  return {
    withCareer,
    careerRows: careerRowsRead,
    careerMs: Math.round(performance.now() - started),
  }
}
