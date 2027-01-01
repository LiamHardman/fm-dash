// Competition index (stage table + editor-database-id pairs) and best-effort club leagues.
// Translated from fm27-scout-code (MIT, Copyright (c) 2026 FM27 Scout contributors),
// crates/fm27-core/src/{competitions,leagues,reference}.rs. See ./THIRD_PARTY.md.
//
// The save stores no competition names; they come from the bundled table keyed on the
// editor database id. A club's league comes from the match log (FM-Dash's own decode; see
// scanMatchLogLeagues), else from the active leagues' tables (leagueTables.js), which a new
// career has before its first match, else - for the top division of seven nations - from the
// same competition id appearing in all three season windows of the club record. Other clubs
// keep no league rather than a guessed one.

import { byteSearcher, MISSING_U32, readU16, readU32 } from './bytes.js'
import { COMPETITION_NAMES } from './competition-names.js'
import { COMPETITION_SHORT_NAMES } from './competition-short-names.js'
import { FEMALE } from './layout.js'

const ROW_BYTES = 33
const PREVIOUS_STAGE_ID_OFFSET = 0
const STAGE_ID_OFFSET = 4
const STAGE_ID_COPY_OFFSET = 8
const ZERO_BYTE_OFFSET = 12
const COMPETITION_ID_OFFSET = 13
const STAGE_ID_MAX_EXCLUSIVE = 200_000
const COMPETITION_ID_LIMIT = 1_000_000
const SEARCH_BYTES = 2_000_000
const CHAIN_ROWS = 200
const RESYNCHRONISATION_BYTES = 4_096

const findPairMarker = byteSearcher(new Uint8Array([...new Array(16).fill(0xff), 0x01]))
const RECORD_OFFSET_FROM_MARKER = 30
const ENTITY_ID_RANGE = [1, 199_999]
const DATABASE_ID_MAX = 0x7fffffff
const CONSTANT_BYTES = [
  [-8, 7],
  [-6, 0],
  [-4, 7],
  [-1, 255],
  [12, 0],
  [15, 1],
  [22, 0],
  [23, 0],
  [24, 0],
  [25, 0],
  [26, 1],
  [32, 2],
  [40, 3],
  [55, 6],
  [60, 7],
]

// FM-Dash's own decode. The ids above close a competition's record, so the bytes after them open
// the record of the next competition, whose id is one higher. It holds the current reputation
// (0-200, the scale the game ranks leagues by; it moves as seasons are played) and the rank by it
// within the continent. Checked on saves from 2039 to 2054: sorting the leagues of a continent by
// this value gives the stored ranks.
const NEXT_REPUTATION_OFFSET = 83
const NEXT_RANK_OFFSET = 90
const NO_RANK = 0xffff
const REPUTATION_MAX = 200
// How far before its own ids a competition's record may start (94 KB is the longest seen).
const MAX_RECORD_BYTES = 256 * 1024

const LEAGUE_WINDOWS = [
  [350, 500],
  [600, 750],
  [1100, 1250],
]

/** @returns {Array<{id:number, databaseId?:number, name?:string, idsOffset?:number}>} */
export function readCompetitions(gameDb) {
  const competitionIds = readStageTable(gameDb)
  const { databaseIds, offsets } = locateDatabaseIds(gameDb)
  const competitionsByDatabaseId = new Map()
  for (const id of competitionIds) {
    const databaseId = databaseIds.get(id)
    if (databaseId === undefined) continue
    if (!competitionsByDatabaseId.has(databaseId)) competitionsByDatabaseId.set(databaseId, [])
    competitionsByDatabaseId.get(databaseId).push(id)
  }
  const contested = new Set(
    [...competitionsByDatabaseId.values()].filter((ids) => ids.length > 1).flat()
  )
  return [...competitionIds]
    .sort((a, b) => a - b)
    .map((id) => {
      const databaseId = contested.has(id) ? undefined : databaseIds.get(id)
      return {
        id,
        databaseId,
        idsOffset: databaseId === undefined ? undefined : offsets.get(id),
        name: databaseId === undefined ? undefined : COMPETITION_NAMES[databaseId],
      }
    })
}

function readStageTable(gameDb) {
  const tableStart = findTableStart(gameDb)
  if (tableStart === undefined) throw new Error('no stage table was found in game_db')
  const competitionIds = new Set()
  const seenStageIds = new Set()
  for (const rowOffset of walkRows(gameDb, tableStart)) {
    const stageId = readU32(gameDb, rowOffset + STAGE_ID_OFFSET)
    if (seenStageIds.has(stageId)) throw new Error(`stage id ${stageId} appears in two stage rows`)
    seenStageIds.add(stageId)
    const competitionId = readU32(gameDb, rowOffset + COMPETITION_ID_OFFSET)
    if (
      competitionId === undefined ||
      competitionId === MISSING_U32 ||
      competitionId >= COMPETITION_ID_LIMIT
    )
      continue
    competitionIds.add(competitionId)
  }
  return competitionIds
}

function rowDecodes(gameDb, rowOffset) {
  if (rowOffset < 0 || rowOffset + ROW_BYTES > gameDb.length) return false
  if (gameDb[rowOffset + ZERO_BYTE_OFFSET] !== 0) return false
  const stageId = readU32(gameDb, rowOffset + STAGE_ID_OFFSET)
  if (readU32(gameDb, rowOffset + STAGE_ID_COPY_OFFSET) !== stageId) return false
  if (!(stageId > 0 && stageId < STAGE_ID_MAX_EXCLUSIVE)) return false
  const previous = readU32(gameDb, rowOffset + PREVIOUS_STAGE_ID_OFFSET)
  return previous === stageId - 1 || previous === MISSING_U32
}

function chainStartsHere(gameDb, rowOffset) {
  for (let step = 0; step < CHAIN_ROWS; step++) {
    if (!rowDecodes(gameDb, rowOffset + step * ROW_BYTES)) return false
  }
  return true
}

function chainIdSteps(gameDb, rowOffset) {
  let previous
  let steps = 0
  for (let step = 0; step < CHAIN_ROWS; step++) {
    const stageId = readU32(gameDb, rowOffset + step * ROW_BYTES + STAGE_ID_OFFSET)
    if (stageId === undefined) break
    if (previous !== undefined && stageId === previous + 1) steps++
    previous = stageId
  }
  return steps
}

function findTableStart(gameDb) {
  const length = gameDb.length
  let searchedFrom = length
  let windowBytes = SEARCH_BYTES
  while (searchedFrom > 0) {
    const windowStart = Math.max(0, length - windowBytes)
    const start = findTableStartBetween(gameDb, windowStart, searchedFrom)
    if (start !== undefined) return start
    searchedFrom = windowStart
    windowBytes *= 2
  }
  return undefined
}

function findTableStartBetween(gameDb, firstCandidate, candidatesEnd) {
  const length = gameDb.length
  const lastCandidate = Math.min(candidatesEnd, Math.max(0, length - ROW_BYTES) + 1)
  for (let candidate = firstCandidate; candidate < lastCandidate; candidate++) {
    if (gameDb[candidate + ZERO_BYTE_OFFSET] !== 0) continue
    if (!rowDecodes(gameDb, candidate) || !chainStartsHere(gameDb, candidate)) continue
    const chainEnd = Math.min(candidate + ROW_BYTES, length)
    let tableStart = candidate
    let bestSteps = chainIdSteps(gameDb, candidate)
    for (let offset = candidate; offset < chainEnd; offset++) {
      if (!chainStartsHere(gameDb, offset)) continue
      const steps = chainIdSteps(gameDb, offset)
      if (steps > bestSteps) {
        bestSteps = steps
        tableStart = offset
      }
    }
    while (tableStart >= ROW_BYTES && rowDecodes(gameDb, tableStart - ROW_BYTES))
      tableStart -= ROW_BYTES
    return tableStart
  }
  return undefined
}

function walkRows(gameDb, tableStart) {
  const length = gameDb.length
  const rows = []
  let rowOffset = tableStart
  while (rowOffset + ROW_BYTES <= length) {
    if (rowDecodes(gameDb, rowOffset)) {
      rows.push(rowOffset)
      rowOffset += ROW_BYTES
      continue
    }
    const furthest = Math.min(rowOffset + RESYNCHRONISATION_BYTES, Math.max(0, length - ROW_BYTES))
    let next
    for (let candidate = rowOffset + 1; candidate <= furthest; candidate++) {
      if (gameDb[candidate + ZERO_BYTE_OFFSET] === 0 && rowDecodes(gameDb, candidate)) {
        next = candidate
        break
      }
    }
    if (next === undefined) break
    rowOffset = next
  }
  return rows
}

function locateDatabaseIds(gameDb) {
  const values = new Map()
  const offsets = new Map()
  const conflicts = new Set()
  for (
    let markerAt = findPairMarker(gameDb, 0);
    markerAt !== -1;
    markerAt = findPairMarker(gameDb, markerAt + 1)
  ) {
    const recordStart = markerAt + RECORD_OFFSET_FROM_MARKER
    const entityId = readU32(gameDb, recordStart)
    const databaseId = readU32(gameDb, recordStart + 4)
    const databaseIdCopy = readU32(gameDb, recordStart + 8)
    if (databaseIdCopy === undefined || databaseId !== databaseIdCopy) continue
    if (entityId < ENTITY_ID_RANGE[0] || entityId > ENTITY_ID_RANGE[1]) continue
    if (databaseId < 1 || databaseId > DATABASE_ID_MAX) continue
    const constantsHold = CONSTANT_BYTES.every(([offset, value]) => {
      const at = recordStart + offset
      return at >= 0 && at < gameDb.length && gameDb[at] === value
    })
    if (!constantsHold) continue
    const existing = values.get(entityId)
    if (existing === undefined) {
      values.set(entityId, databaseId)
      offsets.set(entityId, recordStart)
    } else if (existing !== databaseId) conflicts.add(entityId)
  }
  for (const entityId of conflicts) values.delete(entityId)
  return { databaseIds: values, offsets }
}

/**
 * A competition's current reputation and its rank by it in its continent (undefined when it has
 * none), or undefined when its record can't be read.
 * @returns {{reputation: number, rank?: number} | undefined}
 */
export function readReputation(gameDb, { id, idsOffset }) {
  if (!id || idsOffset === undefined) return undefined
  const previous = previousIdsOffset(gameDb, id - 1, idsOffset)
  if (previous === undefined) return undefined
  const reputation = readU16(gameDb, previous + NEXT_REPUTATION_OFFSET)
  if (!(reputation > 0 && reputation <= REPUTATION_MAX)) return undefined
  const rank = readU16(gameDb, previous + NEXT_RANK_OFFSET)
  return { reputation, rank: rank === NO_RANK ? undefined : rank }
}

/** Where the ids of competition `id` are, the nearest before `end`: `id, database id, database id`. */
function previousIdsOffset(gameDb, id, end) {
  const start = Math.max(0, end - MAX_RECORD_BYTES)
  for (let at = end - 12; at >= start; at--) {
    if (gameDb[at] !== (id & 0xff) || readU32(gameDb, at) !== id) continue
    const databaseId = readU32(gameDb, at + 4)
    if (
      databaseId > 0 &&
      databaseId <= DATABASE_ID_MAX &&
      readU32(gameDb, at + 8) === databaseId &&
      gameDb[at + 12] === 0 &&
      gameDb[at + 15] === 1
    )
      return at
  }
  return undefined
}

function isTopLeague(nationDatabaseId, name) {
  switch (nationDatabaseId) {
    case 765:
      return name === 'Premier League' // England
    case 776:
      return name === 'Italian Serie A' // Italy
    case 796:
      return name === 'Spanish First Division' // Spain
    case 771:
      return name === 'Bundesliga' // Germany
    case 769:
      return name.startsWith('Ligue 1') // France
    case 784:
      return name === 'VriendenLoterij Eredivisie' || name === 'Eredivisie' // Netherlands
    case 788:
      return name === 'Portuguese Premier League' // Portugal
    default:
      return false
  }
}

function appearsInAllWindows(gameDb, span, competitionId) {
  const recordLength = Math.max(0, span.recordEnd - span.recordStart)
  let hits = 0
  for (const [windowStart, windowEnd] of LEAGUE_WINDOWS) {
    const start = Math.min(windowStart, recordLength)
    const end = Math.min(windowEnd, recordLength)
    if (start >= end) continue
    for (let offset = start; offset < Math.max(0, end - 3); offset++) {
      if (readU32(gameDb, span.recordStart + offset) === competitionId) {
        hits++
        break
      }
    }
  }
  return hits === LEAGUE_WINDOWS.length
}

// --- Match-log Division -------------------------------------------------------------
// game_db logs every match a team played as `01 | u16 day (& 0x1FF) | u16 year | u32 team
// | u32 competition`, followed by `00 01 03 02` (full log) or `0C 00 01` (compact log).
// A club's Division is the league of its first team's latest logged match.

const MATCH_LOG_ENTRY_BYTES = 13
const DAY_MASK = 0x1ff
// Competitions whose bundled name marks them as something other than a league. Plain
// "Super" is not excluded: 3F Superliga, the Swiss/Turkish/Greek Super Leagues are leagues.
const NOT_LEAGUE =
  /Friendly|Cup|Copa|Champions League|Europa League|Conference League|Libertadores|Sudamericana|Recopa|State|Shield|Trophy|International|Qualif|Nations|World|Charity|Olympic|U1\d|U2\d|Playoff|Play-off/i
// A competition counts for a club when seen this often for it, or for this many clubs of
// its nation; single hits are byte-pattern noise.
const MIN_CLUB_HITS = 2
const MIN_NATION_CLUBS = 3

export function isLeagueName(name) {
  return Boolean(name) && !NOT_LEAGUE.test(name)
}

const isMatchLogTail = (gameDb, at) =>
  (gameDb[at] === 0x00 &&
    gameDb[at + 1] === 0x01 &&
    gameDb[at + 2] === 0x03 &&
    gameDb[at + 3] === 0x02) ||
  (gameDb[at] === 0x0c && gameDb[at + 1] === 0x00 && gameDb[at + 2] === 0x01)

/**
 * Each club's latest league from the match log.
 * @param {import('./clubs.js').ClubIndex} clubs
 * @param {Map<number, {id:number, databaseId?:number, name?:string}>} competitionsById
 * @param {number} gameYear
 * @returns {Map<number, object>} club uid -> competition
 */
export function scanMatchLogLeagues(gameDb, clubs, competitionsById, gameYear) {
  const leagueIds = new Set(
    [...competitionsById.values()].filter((c) => isLeagueName(c.name)).map((c) => c.id)
  )
  const view = new DataView(gameDb.buffer, gameDb.byteOffset, gameDb.byteLength)
  const entriesByClub = new Map() // club uid -> [[dayKey, competitionId]]
  const last = gameDb.length - MATCH_LOG_ENTRY_BYTES - 4
  // The years looked for nearly always share their high byte (p + 4), which is far rarer than the
  // leading 1: a native search for it visits the same entries in the same order.
  const yearHigh = (gameYear - 2) >> 8
  const next =
    yearHigh === (gameYear + 1) >> 8
      ? (p) => {
          const at = gameDb.indexOf(yearHigh, p + 4)
          return at === -1 ? last + 1 : at - 4
        }
      : (p) => p
  for (let p = next(0); p <= last; p = next(p + 1)) {
    if (gameDb[p] !== 1) continue
    const year = view.getUint16(p + 3, true)
    if (year < gameYear - 2 || year > gameYear + 1) continue
    const competitionId = view.getUint32(p + 9, true)
    if (!leagueIds.has(competitionId)) continue
    if (!isMatchLogTail(gameDb, p + MATCH_LOG_ENTRY_BYTES)) continue
    const day = view.getUint16(p + 1, true) & DAY_MASK
    if (day < 1 || day > 366) continue
    const hit = clubs.teamToClub.get(view.getUint32(p + 5, true))
    if (!hit || hit[1] !== 0) continue // first teams only: reserves and youth play other leagues
    if (!entriesByClub.has(hit[0])) entriesByClub.set(hit[0], [])
    entriesByClub.get(hit[0]).push([year * 1000 + day, competitionId])
  }

  const nationOf = (uid) => clubs.clubByUid.get(uid)?.nationId
  const nationClubs = new Map() // `${nation}|${competition}` -> Set(club uid)
  for (const [uid, entries] of entriesByClub) {
    for (const [, competitionId] of entries) {
      const key = `${nationOf(uid)}|${competitionId}`
      if (!nationClubs.has(key)) nationClubs.set(key, new Set())
      nationClubs.get(key).add(uid)
    }
  }
  const leagues = new Map()
  for (const [uid, entries] of entriesByClub) {
    const hits = new Map()
    for (const [, competitionId] of entries)
      hits.set(competitionId, (hits.get(competitionId) ?? 0) + 1)
    const counts = (competitionId) =>
      hits.get(competitionId) >= MIN_CLUB_HITS ||
      (nationClubs.get(`${nationOf(uid)}|${competitionId}`)?.size ?? 0) >= MIN_NATION_CLUBS
    let latest
    for (const entry of entries) {
      if (counts(entry[1]) && (!latest || entry[0] > latest[0])) latest = entry
    }
    if (latest) leagues.set(uid, competitionsById.get(latest[1]))
  }
  return leagues
}

/** The Division FM prints for a competition: its short name, else the bundled long name. */
export function divisionName(competition) {
  if (!competition) return undefined
  return COMPETITION_SHORT_NAMES[competition.databaseId] ?? competition.name
}

/**
 * Set `leagueName` (and `leagueCompetition`, with its `reputation`) on every club whose league can be derived:
 * the match-log scan first, else the league tables, else the three-window top-division rule,
 * else nothing.
 * @param {import('./clubs.js').ClubIndex} clubs
 * @param {import('./nations.js').NationIndex} nations
 * @param {string} clock the game date, YYYY-MM-DD
 * @param {Map<number, number>} [leagueByClub] club uid -> league database id, from the tables
 * @param {Array} [competitions] the competition index (read from game_db when omitted)
 * @returns {{competitions: Array, divisionClubs: number, divisionMs: number}}
 */
export function resolveClubLeagues(
  gameDb,
  clubs,
  nations,
  clock,
  leagueByClub = new Map(),
  competitions = readCompetitions(gameDb)
) {
  const started = performance.now()
  const competitionsById = new Map(competitions.map((c) => [c.id, c]))
  const competitionsByDatabaseId = new Map(
    competitions.filter((c) => c.databaseId !== undefined).map((c) => [c.databaseId, c])
  )
  const gameYear = Number(clock.slice(0, 4))
  const fromLog = scanMatchLogLeagues(gameDb, clubs, competitionsById, gameYear)

  const topLeagueByNation = new Map()
  const reputations = new Map() // competition id -> readReputation
  let divisionClubs = 0
  for (const club of clubs.clubs) {
    let league = fromLog.get(club.uid) ?? competitionsByDatabaseId.get(leagueByClub.get(club.uid))
    if (!league) {
      const nationDatabaseId = nations.databaseIdFor(club.nationId)
      if (nationDatabaseId !== undefined && !topLeagueByNation.has(nationDatabaseId)) {
        const ids = competitions.filter((c) => c.name && isTopLeague(nationDatabaseId, c.name))
        topLeagueByNation.set(
          nationDatabaseId,
          ids.length ? ids.reduce((a, b) => (a.id <= b.id ? a : b)) : undefined
        )
      }
      const top = topLeagueByNation.get(nationDatabaseId)
      const span = clubs.recordSpans.get(club.uid)
      if (top && span && appearsInAllWindows(gameDb, span, top.id)) league = top
    }
    const name = divisionName(league)
    if (name) {
      if (!reputations.has(league.id)) reputations.set(league.id, readReputation(gameDb, league))
      club.leagueName = name
      club.leagueCompetition = { ...league, ...reputations.get(league.id) }
      divisionClubs++
    }
  }
  return { competitions, divisionClubs, divisionMs: Math.round(performance.now() - started) }
}

/**
 * The leagues that the players' clubs are in, highest reputation first (then best rank in its
 * continent): `[{name, reputation}]`. Leagues whose reputation can't be read are left out, and
 * so are women's leagues beside men's: the two are ranked apart.
 * @param {Array<{clubUid?: number, name?: string}>} players
 * @param {import('./clubs.js').ClubIndex|undefined} clubs
 */
export function leaguesByReputation(players, clubs) {
  const inLeague = [...new Set(players.map((player) => player.clubUid))]
    .map((clubUid) => clubs?.clubByUid.get(clubUid))
    .filter((club) => club?.leagueName && club.leagueCompetition?.reputation)
  const mens = inLeague.filter((club) => club.gender !== FEMALE)
  const leagues = new Map() // Division name -> competition
  for (const { leagueName, leagueCompetition } of mens.length ? mens : inLeague) {
    const same = leagues.get(leagueName)
    if (!same || leagueCompetition.reputation > same.reputation)
      leagues.set(leagueName, leagueCompetition)
  }
  return [...leagues]
    .sort(
      ([nameA, a], [nameB, b]) =>
        b.reputation - a.reputation ||
        (a.rank ?? NO_RANK) - (b.rank ?? NO_RANK) ||
        nameA.localeCompare(nameB)
    )
    .map(([name, { reputation }]) => ({ name, reputation }))
}
