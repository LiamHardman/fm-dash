import { describe, expect, it } from 'vitest'
import { bufferSource, SaveFile } from './container.js'
import {
  decodeLeagueTables,
  phasesOf,
  readActiveLeagues,
  readLeagueSections,
  scanTables,
} from './leagueTables.js'
import { buildSave } from './testing/buildSave.js'

const u16 = (v) => [v & 0xff, (v >> 8) & 0xff]
const u32 = (v) => [...u16(v & 0xffff), ...u16(v >>> 16)]
const NONE = u32(0xffffffff)

// [won, drawn, lost, goals for, goals against]
const record = ([w, d, l, gf, ga], points = 3 * w + d) => [
  ...[w + d + l, w + d + l, w, d, l, 0],
  ...u16(gf),
  ...u16(ga),
  ...u16(points),
  0,
  ...NONE,
]
const add = (a, b) => a.map((n, i) => n + b[i])

/** A row, then what follows it: empty results against opponents, which look like rows. */
const row = (position, { team, home, away, points }, { copy = false } = {}) => {
  const all = add(home, away)
  return [
    ...u32(team),
    ...[copy ? team % 3 : position, copy ? 0xff : position, 0, 0, 0, 0, 0, 0, 0xff, 8, 0xff, 0],
    ...[13, 0, 0, 0, 0, 0, 0],
    ...NONE,
    ...record(all, points),
    ...record(home),
    ...record(away),
    ...record(all),
    ...new Array(17).fill(0),
    ...[...NONE, ...new Array(13).fill(0)],
    ...[...NONE, ...new Array(13).fill(0)],
  ]
}
const table = (teams, options) => [
  ...u16(teams.length),
  ...teams.flatMap((team, i) => row(i, team, options)),
]
const section = (...tables) =>
  new Uint8Array([...new Array(50).fill(7), ...tables.flat(), ...new Array(50).fill(0)])

// Four teams (ids 501-504) after two matches each.
const TEAMS = [
  { team: 501, home: [1, 0, 0, 3, 0], away: [1, 0, 0, 2, 1] },
  { team: 502, home: [1, 0, 0, 2, 1], away: [0, 0, 1, 0, 3] },
  { team: 503, home: [0, 0, 1, 1, 2], away: [0, 1, 0, 1, 1] },
  { team: 504, home: [0, 1, 0, 1, 1], away: [0, 0, 1, 1, 2] },
]
const isTeam = (id) => id > 500 && id < 600

describe('readActiveLeagues', () => {
  const summary = (text) =>
    new Uint8Array([...new Array(8).fill(0), ...u32(text.length), ...Buffer.from(text), 1, 2])

  it('reads the nations, genders and levels', () => {
    expect(readActiveLeagues(summary('760,MALE,1,0,390,FEMALE,0,0'))).toEqual([
      { nationDatabaseId: 760, female: false, levels: 2 },
      { nationDatabaseId: 390, female: true, levels: 1 },
    ])
  })

  it('rejects anything else', () => {
    expect(readActiveLeagues(summary('760,MALE,1'))).toBeUndefined()
    expect(readActiveLeagues(summary('760,OTHER,1,0'))).toBeUndefined()
    expect(readActiveLeagues(new Uint8Array(3))).toBeUndefined()
  })
})

describe('scanTables', () => {
  it('reads the rows by position and leaves out the second copy', () => {
    const tables = scanTables(section(table(TEAMS), table(TEAMS, { copy: true })), isTeam)
    expect(tables).toHaveLength(1)
    expect(tables[0].map((r) => r.team)).toEqual([501, 502, 503, 504])
    expect(tables[0][0]).toMatchObject({
      all: [2, 2, 0, 0, 5, 1, 6],
      home: [1, 1, 0, 0, 3, 0, 3],
      away: [1, 1, 0, 0, 2, 1, 3],
    })
  })

  it('reads a table before the first match, and points after a deduction', () => {
    const none = [0, 0, 0, 0, 0]
    const unplayed = TEAMS.map(({ team }) => ({ team, home: none, away: none }))
    expect(scanTables(section(table(unplayed)), isTeam)[0]).toHaveLength(4)

    const deducted = TEAMS.map((t) => (t.team === 504 ? { ...t, points: -9 } : t))
    expect(scanTables(section(table(deducted)), isTeam)[0][3].all[6]).toBe(-9)
  })

  it('gives no table when a row is missing or its records disagree', () => {
    const bytes = section(table(TEAMS))
    const whole = scanTables(bytes, isTeam)[0]
    bytes[whole[2].at + 27 + 6]++ // a goal that is in neither the home nor the away record
    expect(scanTables(bytes, isTeam)).toEqual([])
  })
})

describe('phasesOf', () => {
  const of = (...teams) => teams.map((team) => ({ team }))
  const all = of(1, 2, 3, 4, 5, 6, 7, 8)

  it('puts the groups of a split after the full table', () => {
    const [top, bottom] = [of(1, 2, 3, 4), of(5, 6, 7, 8)]
    expect(phasesOf([all, top, bottom])).toEqual([[all], [top, bottom]])
  })

  it('leaves out tables of the same teams over part of the season', () => {
    expect(phasesOf([all, all, of(1, 2, 3, 4, 5, 6, 7)])).toEqual([[all]])
  })

  it('keeps conferences side by side', () => {
    const [east, west] = [of(1, 2, 3), of(4, 5, 6)]
    expect(phasesOf([east, west])).toEqual([[east, west]])
  })
})

describe('decodeLeagueTables', () => {
  const PREMIER_LEAGUE = 11
  const club = (n, extra) => ({ uid: n, shortName: `Club ${n}`, nationId: 5, gender: 0, ...extra })
  const clubsOf = (slot = 0, extra = {}) => ({
    fieldingTeamToClub: new Map(TEAMS.map(({ team }) => [team, [team, slot]])),
    clubByUid: new Map(TEAMS.map(({ team }) => [team, club(team, extra)])),
  })
  const nations = { databaseIdFor: (id) => (id === 5 ? 765 : undefined) }
  const text = '765,MALE,0,0'
  const summary = new Uint8Array([
    ...new Array(8).fill(0),
    ...u32(text.length),
    ...Buffer.from(text),
  ])
  const read = async (bytes, clubs = clubsOf()) => {
    const file = buildSave([['save_game_summary', summary]], [[`comp_${PREMIER_LEAGUE}`, bytes]])
    const warnings = []
    const save = await SaveFile.open(bufferSource(file))
    const sections = await readLeagueSections(save)
    return { ...decodeLeagueTables(sections, clubs, nations, warnings), warnings }
  }

  it('names the league and its clubs', async () => {
    const { leagues, warnings } = await read(section(table(TEAMS)))
    expect(warnings).toEqual([])
    expect(leagues).toHaveLength(1)
    expect(leagues[0]).toMatchObject({ id: 11, name: 'Premier League', country: 'England' })
    expect(leagues[0].phases[0][0].map((r) => r.club)).toEqual([
      'Club 501',
      'Club 502',
      'Club 503',
      'Club 504',
    ])
  })

  it("has each club's league, for first teams only", async () => {
    const { leagueByClub } = await read(section(table(TEAMS)))
    expect([...leagueByClub]).toEqual(TEAMS.map(({ team }) => [team, PREMIER_LEAGUE]))

    const clubs = clubsOf()
    clubs.fieldingTeamToClub.set(504, [504, 1]) // a reserve side
    const mixed = await read(section(table(TEAMS)), clubs)
    expect([...mixed.leagueByClub.keys()]).toEqual([501, 502, 503])
  })

  it('warns about an active nation without a table', async () => {
    const women = await read(section(table(TEAMS)), clubsOf(0, { gender: 1 }))
    expect(women.leagues).toEqual([])
    expect(women.warnings).toEqual(['no league table was found for England'])
    expect((await read(section(table(TEAMS)), clubsOf(1))).leagues).toEqual([]) // reserves
  })

  it('drops a league whose goals do not add up', async () => {
    const wrong = TEAMS.map((t) => (t.team === 501 ? { ...t, home: [1, 0, 0, 4, 0] } : t))
    const { leagues, warnings } = await read(section(table(wrong)))
    expect(leagues).toEqual([])
    expect(warnings).toContain('the league table of Premier League is unreadable')
  })
})
