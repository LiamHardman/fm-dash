// Current league tables of the save's active leagues. FM-Dash's own decode; the layout and how it
// was checked are in docs/FM27_LEAGUE_TABLES.md.
//
// Each competition has a `comp_<database id>` section in the save's `rgman` group. The tables in
// it are found by the shape of their rows, so everything read is checked before it is used: a
// layout that has moved gives no table rather than a wrong one.

import { MISSING_U32, readI16, readU16, readU32 } from './bytes.js'
import { clubDisplayName } from './clubs.js'
import { COMPETITION_NAMES } from './competition-names.js'
import { FEMALE } from './layout.js'
import { divisionName, isLeagueName } from './leagues.js'
import { nationName } from './nations.js'

export const LEAGUE_TABLES_VERSION = 1

// A row: u32 team id, 23 bytes of header, then records of 17 bytes.
const POSITION_OFFSET = 4
const PREVIOUS_POSITION_OFFSET = 5
const RECORDS_OFFSET = 27
const RECORD_BYTES = 17
const RECORDS = 4 // overall, home, away and one that is not decoded
const ROW_BYTES = RECORDS_OFFSET + RECORDS * RECORD_BYTES
const NO_POSITION = 0xff // in the second copy of a table
const MAX_TEAMS = 64
// A row goes on with its results against each opponent: 7 KB is more than any that was seen.
const MAX_ROW_SPAN = 8000

const COMPETITION_SECTION = /^comp_(\d+)$/

/**
 * The leagues that the user made playable: `760,MALE,1,0` is Bulgaria's men, down to its second
 * level (counted from 0). They are the first string of `save_game_summary`.
 * @returns {Array<{nationDatabaseId: number, female: boolean, levels: number}>|undefined}
 */
export function readActiveLeagues(summary) {
  const length = readU32(summary, 8)
  if (length === undefined || length > 65_536 || 12 + length > summary.length) return undefined
  const fields = String.fromCharCode(...summary.subarray(12, 12 + length)).split(',')
  if (fields.length % 4 !== 0) return undefined
  const active = []
  for (let i = 0; i < fields.length; i += 4) {
    const [nation, gender, level] = fields.slice(i, i + 3)
    if (!/^\d+$/.test(nation) || !/^(FE)?MALE$/.test(gender) || !/^\d+$/.test(level)) {
      return undefined
    }
    active.push({
      nationDatabaseId: Number(nation),
      female: gender === 'FEMALE',
      levels: Number(level) + 1,
    })
  }
  return active
}

/** `[played, won, drawn, lost, goals for, goals against, points]`, or undefined when it is none. */
function readRecord(bytes, at) {
  const [played, won, drawn, lost] = bytes.subarray(at + 1, at + 5)
  if (played !== won + drawn + lost || bytes[at + 5] !== 0) return undefined
  if (readU32(bytes, at + 13) !== MISSING_U32) return undefined
  return [
    played,
    won,
    drawn,
    lost,
    readU16(bytes, at + 6),
    readU16(bytes, at + 8),
    readI16(bytes, at + 10), // deductions make it negative
  ]
}

function readRow(bytes, at, isTeam) {
  const recordsAt = at + RECORDS_OFFSET
  // The cheapest test first: this runs for every byte of the section.
  if (bytes[recordsAt - 1] !== 0xff || readU32(bytes, recordsAt - 4) !== MISSING_U32) {
    return undefined
  }
  if (bytes[at + PREVIOUS_POSITION_OFFSET] === NO_POSITION) return undefined
  const team = readU32(bytes, at)
  if (!isTeam(team)) return undefined
  const records = []
  for (let i = 0; i < RECORDS; i++) {
    const record = readRecord(bytes, recordsAt + i * RECORD_BYTES)
    if (!record) return undefined
    records.push(record)
  }
  const [all, home, away] = records
  // Points are not a sum: the overall ones have deductions, and points carried over.
  for (let i = 0; i < 6; i++) if (all[i] !== home[i] + away[i]) return undefined
  return { at, team, position: bytes[at + POSITION_OFFSET], all, home, away }
}

/**
 * Every table in a competition's section, in file order: a u16 number of teams, then their rows
 * by position. Look-alikes inside a row are passed over, as they break the run of positions.
 * @param {Uint8Array} bytes
 * @param {(teamId: number) => boolean} isTeam
 */
export function scanTables(bytes, isTeam) {
  const rows = []
  for (let at = 2; at + ROW_BYTES <= bytes.length; at++) {
    const row = readRow(bytes, at, isTeam)
    if (row) rows.push(row)
  }
  const tables = []
  let from = 0
  for (let i = 0; i < rows.length; i++) {
    const first = rows[i]
    if (first.position !== 0 || first.at < from) continue
    const count = readU16(bytes, first.at - 2)
    if (count < 2 || count > MAX_TEAMS) continue
    const table = [first]
    const teams = new Set([first.team])
    for (let j = i + 1; j < rows.length && table.length < count; j++) {
      const row = rows[j]
      const gap = row.at - table.at(-1).at
      if (gap > MAX_ROW_SPAN) break
      if (gap < ROW_BYTES || row.position !== table.length || teams.has(row.team)) continue
      table.push(row)
      teams.add(row.team)
    }
    if (table.length !== count) continue
    tables.push(table)
    from = table.at(-1).at + ROW_BYTES
  }
  return tables
}

/**
 * The phases of a season, first to last, each a list of tables: most leagues have one phase of one
 * table. A split league has another phase, whose tables hold some of the teams each. Tables of
 * (nearly) the same teams again are left out: they cover part of the season, like the Dutch
 * second division's periods.
 */
export function phasesOf(tables) {
  const phases = []
  for (const table of tables) {
    const overlaps = (other) => table.some((row) => other.some(({ team }) => team === row.team))
    const last = phases.at(-1)
    if (!last?.some(overlaps)) {
      if (last) last.push(table)
      else phases.push([table])
      continue
    }
    const before = last.flat()
    const teams = new Set(before.map((row) => row.team))
    if (table.every((row) => teams.has(row.team)) && table.length <= before.length * 0.75) {
      phases.push([table])
    }
  }
  return phases
}

/** Whether the teams' results agree: every goal is one against, and every win a loss. */
function balanced(tables) {
  const total = (index) => tables.flat().reduce((sum, row) => sum + row.all[index], 0)
  return total(4) === total(5) && total(1) === total(3)
}

const mostCommon = (values) => {
  const counts = new Map()
  for (const value of values) counts.set(value, (counts.get(value) ?? 0) + 1)
  return [...counts].sort((a, b) => b[1] - a[1])[0][0]
}

/**
 * The sections that decodeLeagueTables needs, a few MB in all. They are read apart from it because
 * the clubs' Divisions, which are resolved in the middle of decoding game_db, use the tables.
 * @param {import('./container.js').SaveFile} save
 * @returns {Promise<{summary: Uint8Array, sections: Array<{id: number, bytes: Uint8Array}>}>}
 */
export async function readLeagueSections(save) {
  const summary = await save.readSection('save_game_summary')
  const sections = []
  for (const entry of save.groupEntries('rgman')) {
    const id = Number(COMPETITION_SECTION.exec(entry.name)?.[1])
    if (isLeagueName(COMPETITION_NAMES[id]))
      sections.push({ id, bytes: await save.readEntry(entry) })
  }
  return { summary, sections }
}

/**
 * The current tables of the active leagues.
 * @param {Awaited<ReturnType<typeof readLeagueSections>>} leagueSections
 * @param {import('./clubs.js').ClubIndex} clubs
 * @param {import('./nations.js').NationIndex} nations
 * @param {string[]} warnings
 * @returns {{leagues: object[], leagueByClub: Map<number, number>}} for each league
 *   `{id, name, country, women?, phases}`. A phase is a list of tables, a table a list of
 *   `{club, reserves?, all, home, away}` from the top down, and the last three are readRecord's.
 *   leagueByClub has the league's database id for each club (uid) whose first team is in one.
 */
export function decodeLeagueTables({ summary, sections }, clubs, nations, warnings) {
  const active = readActiveLeagues(summary)
  if (!active) throw new Error('the list of active leagues is unreadable')

  const teamClub = (team) => {
    const hit = clubs.fieldingTeamToClub.get(team)
    return hit && { club: clubs.clubByUid.get(hit[0]), slot: hit[1] }
  }
  const isTeam = (team) => clubs.fieldingTeamToClub.has(team)
  const leagues = []
  const leagueByClub = new Map()
  const rejected = []
  for (const { id, bytes } of sections) {
    const phases = phasesOf(scanTables(bytes, isTeam))
    if (phases.length === 0) continue

    const teams = phases[0].flat().map((row) => teamClub(row.team))
    // Reserve and youth leagues; a league proper can have some reserve sides, as in Serie B.
    if (teams.filter(({ slot }) => slot === 0).length <= teams.length / 2) continue
    const nation = nations.databaseIdFor(mostCommon(teams.map(({ club }) => club.nationId)))
    const women = mostCommon(teams.map(({ club }) => club.gender)) === FEMALE
    if (!active.some((a) => a.nationDatabaseId === nation && a.female === women)) continue

    const name = divisionName({ databaseId: id, name: COMPETITION_NAMES[id] })
    if (!phases.every(balanced)) {
      rejected.push(name)
      continue
    }
    for (const { club, slot } of teams) if (slot === 0) leagueByClub.set(club.uid, id)
    leagues.push({
      id,
      name,
      country: nationName(nation) ?? '',
      ...(women ? { women } : {}),
      phases: phases.map((tables) =>
        tables.map((rows) =>
          rows.map(({ team, all, home, away }) => {
            const { club, slot } = teamClub(team)
            return {
              club: clubDisplayName(club),
              ...(slot > 0 ? { reserves: true } : {}),
              all,
              home,
              away,
            }
          })
        )
      ),
      nation,
    })
  }
  const missing = active
    .filter((a) => !leagues.some((l) => l.nation === a.nationDatabaseId && !l.women === !a.female))
    .map(
      (a) => `${nationName(a.nationDatabaseId) ?? a.nationDatabaseId}${a.female ? ' (women)' : ''}`
    )
  if (missing.length > 0) warnings.push(`no league table was found for ${missing.join(', ')}`)
  if (rejected.length > 0) warnings.push(`the league table of ${rejected.join(', ')} is unreadable`)
  return { leagues: leagues.map(({ nation, ...league }) => league), leagueByClub }
}

/** The document that goes up with the import, or undefined without tables. */
export function leagueTablesDocument(leagues) {
  return leagues?.length ? { version: LEAGUE_TABLES_VERSION, leagues } : undefined
}
