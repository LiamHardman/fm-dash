import { zstdCompressSync } from 'node:zlib'
import { describe, expect, it } from 'vitest'
import { careerHistoryJson } from './careerExport.js'
import {
  attachCareerHistory,
  careerRows,
  currentSeasonEntries,
  EMPTY_DATE,
  foldSeasons,
  HISTORY_HEADER,
  HISTORY_ROW_BYTES,
  INDEX_FOOTER,
  INDEX_HEADER,
  NO_HISTORY,
  packSeasons,
  parseCareerIndex,
  ROW_KIND_CLUB,
  ROW_KIND_INTERNATIONAL,
  readCareerIndex,
  readHistorySlot,
  streamHistoryRows,
  unpackSeasons,
} from './careerHistory.js'
import { bufferSource, SaveFile } from './container.js'
import { DETAIL_STATS, statLine } from './seasonStats.js'
import { buildSave } from './testing/buildSave.js'

const le32 = (v) => [v & 0xff, (v >>> 8) & 0xff, (v >>> 16) & 0xff, (v >>> 24) & 0xff]
const le16 = (v) => [v & 0xff, (v >>> 8) & 0xff]

/** One 168-byte history row. */
function historyRow({ team = -1, year = 2030, ...stats } = {}) {
  const row = new Uint8Array(HISTORY_ROW_BYTES)
  row.set(le32(team), 1)
  row.set(le16(year), 11)
  row.set(le16(stats.ratingSum ?? 0), 13)
  row.set(le16(stats.minutes ?? 0), 15)
  row[24] = stats.starts ?? 0
  row[25] = stats.subs ?? 0
  row[26] = stats.rated ?? 0
  row[27] = stats.goals ?? 0
  row[28] = stats.assists ?? 0
  row[31] = stats.competition ?? 1
  row.set(le16(stats.shots ?? 0), 58)
  row.set(le16(stats.distanceTenths ?? 0), 78)
  row.set(le16(stats.xgpHundredths ?? 0), 126)
  return row
}

function historySection(rows) {
  const out = new Uint8Array(HISTORY_HEADER.length + rows.length * HISTORY_ROW_BYTES)
  out.set(HISTORY_HEADER, 0)
  rows.forEach((row, i) => {
    out.set(row, HISTORY_HEADER.length + i * HISTORY_ROW_BYTES)
  })
  return out
}

/** The index frame: retired rows, then one list per slot stored as v[k] = off[k] - v[k-1]. */
function indexFrame({ retired = [], lists = [], free } = {}) {
  const words = [
    ...le32(retired.length),
    ...retired.flatMap((row) => le32(row * HISTORY_ROW_BYTES)),
  ]
  words.push(...le32(lists.length))
  for (const list of lists) {
    words.push(...le32(list.length))
    let previous = 0
    list.forEach((row, k) => {
      const stored = k === 0 ? row * HISTORY_ROW_BYTES : row * HISTORY_ROW_BYTES - previous
      words.push(...le32(stored))
      previous = stored
    })
  }
  const empty = free ?? lists.flatMap((list, slot) => (list.length ? [] : [slot]))
  words.push(...le32(empty.length), ...empty.flatMap(le32))
  return new Uint8Array([...INDEX_HEADER, ...words, ...INDEX_FOOTER])
}

/** The numbers of a player's stats in the export: zigzag varints in base64. */
function unpackVarints(base64) {
  const values = []
  let value = 0
  let shift = 0
  for (const byte of Buffer.from(base64, 'base64')) {
    value |= (byte & 0x7f) << shift
    shift += 7
    if (byte > 0x7f) continue
    values.push((value >>> 1) ^ -(value & 1))
    value = 0
    shift = 0
  }
  return values
}

const compress = (bytes) => new Uint8Array(zstdCompressSync(bytes))

async function openSave(rows, index, decoys = []) {
  return SaveFile.open(
    bufferSource(
      buildSave([
        ['game_db', new Uint8Array([1])],
        ['non_pl_hist_ls', new Uint8Array([2]), [...decoys, index].map(compress)],
        ['player_stats_hist_dt', historySection(rows)],
      ])
    )
  )
}

describe('readHistorySlot', () => {
  const date = (year, day = 0x13) => [...le16(day), ...le16(year)]
  // [date] [u8] [date] [date] [i32 slot] [i32] [date], as in real saves.
  const record = (
    slot,
    { before = date(2046), middle = EMPTY_DATE, after = EMPTY_DATE, last = date(2024, 0x14f) } = {}
  ) => [...before, 0, ...middle, ...after, ...le32(slot), ...le32(-1), ...last]
  const read = (...parts) => {
    const bytes = new Uint8Array([...parts.flat(), 9, 9, 9, 9])
    return readHistorySlot(bytes, 0, bytes.length)
  }

  it('reads the slot among its dates, whichever are empty', () => {
    expect(read(record(112779))).toBe(112779)
    expect(read(record(143633, { after: date(2057, 0x1220) }))).toBe(143633)
    expect(read(record(5834, { middle: date(2026, 0x47) }))).toBe(5834)
    expect(read(record(7070, { before: EMPTY_DATE }))).toBe(7070)
    expect(read(record(6668, { before: EMPTY_DATE, last: EMPTY_DATE }))).toBe(6668)
  })

  it('takes the last one', () => {
    expect(read(record(7), record(42))).toBe(42)
  })

  it('is not taken in by other records with empty dates', () => {
    // An empty date where the slot would be, after bytes that read as the year 2098.
    const run = [0x8e, 0x32, 0x08, 0x08, ...EMPTY_DATE, ...EMPTY_DATE, ...EMPTY_DATE]
    // Three empty dates and a small number, without the last date.
    const count = [...EMPTY_DATE, 0, ...EMPTY_DATE, ...EMPTY_DATE, 0xff, 0, 0, 0, 0, 0, 0x24, 0x27]
    const zeros = new Array(24).fill(0)
    expect(read(record(77), zeros, run, zeros, count, zeros)).toBe(77)
    expect(read(zeros, run, zeros, count, zeros)).toBeUndefined()
    // Dates all round, but no slot of any save.
    const dates = [...record(0x076c0001), ...EMPTY_DATE]
    expect(read(record(77), zeros, dates)).toBe(77)
  })

  it('returns NO_HISTORY for -1', () => {
    expect(read(record(-1))).toBe(NO_HISTORY)
  })

  it('ignores a slot that would cross the closing header', () => {
    const bytes = new Uint8Array(record(3))
    expect(readHistorySlot(bytes, 0, bytes.length)).toBe(3)
    expect(readHistorySlot(bytes, 0, bytes.length - 1)).toBeUndefined()
  })
})

describe('parseCareerIndex and careerRows', () => {
  it('decodes each list back to its rows, oldest first', () => {
    const index = parseCareerIndex(indexFrame({ retired: [0, 1], lists: [[5, 2, 9], [], [3]] }), 10)
    expect(index.slots).toBe(3)
    expect(careerRows(index, 0)).toEqual([5, 2, 9])
    expect(careerRows(index, 1)).toEqual([])
    expect(careerRows(index, 2)).toEqual([3])
  })

  it('decodes stored values that wrap round 32 bits', () => {
    // v[k] = row[k] - v[k-1], so alternating far and near rows drive v past 2^31.
    const rowCount = 5_000_000
    const list = Array.from({ length: 12 }, (_, k) => (k % 2 ? 7 + k : rowCount - 1 - k))
    const stored = []
    for (const row of list) stored.push(row * HISTORY_ROW_BYTES - (stored.at(-1) ?? 0))
    expect(Math.max(...stored.map(Math.abs))).toBeGreaterThan(2 ** 31)
    const index = parseCareerIndex(indexFrame({ lists: [list] }), rowCount)
    expect(careerRows(index, 0)).toEqual(list)
  })

  it('fails closed on a moved layout', () => {
    const good = indexFrame({ lists: [[1]] })
    expect(() => parseCareerIndex(good.slice(1), 4)).toThrow(/header/)
    expect(() => parseCareerIndex(good.slice(0, -1), 4)).toThrow(/footer/)
    expect(() => parseCareerIndex(indexFrame({ retired: [9] }), 4)).toThrow(/not a history row/)
    expect(() => parseCareerIndex(indexFrame({ lists: [[1]], free: [0] }), 4)).toThrow(/free list/)
    const index = parseCareerIndex(indexFrame({ lists: [[7]] }), 4)
    expect(() => careerRows(index, 0)).toThrow(/not a history row/)
    expect(() => careerRows(index, 1)).toThrow(/outside/)
  })
})

describe('readCareerIndex', () => {
  it('finds the index among decoy schema-4 frames by peeking', async () => {
    const decoy = new Uint8Array([...INDEX_HEADER, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12])
    const other = new Uint8Array([0x03, 0x01, 0x74, 0x61, 0x64, 0x2e, 0x0f, 0x00, 1])
    const save = await openSave([historyRow(), historyRow()], indexFrame({ lists: [[1, 0]] }), [
      decoy,
      other,
    ])
    const index = await readCareerIndex(save, 2)
    expect(careerRows(index, 0)).toEqual([1, 0])
  })

  it('says so when no frame holds the index', async () => {
    const save = await openSave([historyRow()], new Uint8Array([...INDEX_HEADER, 0]))
    await expect(readCareerIndex(save, 1)).rejects.toThrow(/holds the career-history index/)
  })
})

describe('streamHistoryRows', () => {
  it('hands over wanted rows across decompressed-chunk boundaries', async () => {
    // 2,000 rows = 336 KB: several zstd blocks (128 KiB), so rows straddle chunks.
    const rows = Array.from({ length: 2000 }, (_, i) =>
      historyRow({ team: i, year: 2026 + (i % 20), minutes: i, goals: i % 7 })
    )
    const save = await openSave(rows, indexFrame({ lists: [] }))
    const wanted = new Int32Array(rows.length).fill(-1)
    const picks = [0, 779, 780, 1559, 1999]
    picks.forEach((row, target) => {
      wanted[row] = target
    })
    const seen = []
    await streamHistoryRows(save, rows.length, wanted, (target, row) => seen.push([target, row]))
    expect(seen.map(([target]) => target)).toEqual([0, 1, 2, 3, 4])
    expect(seen.map(([, row]) => row.team)).toEqual(picks)
    expect(seen[3][1]).toMatchObject({ minutes: 1559, goals: 1559 % 7, year: 2026 + (1559 % 20) })
  })

  it('fails on a section with a wrong header', async () => {
    const save = await SaveFile.open(
      bufferSource(buildSave([['player_stats_hist_dt', new Uint8Array(8 + HISTORY_ROW_BYTES)]]))
    )
    await expect(streamHistoryRows(save, 1, new Int32Array([0]), () => {})).rejects.toThrow(
      /header/
    )
  })
})

describe('foldSeasons', () => {
  const row = (year, team, competition, extra) => ({
    year,
    team,
    competition,
    ...{ starts: 0, subs: 0, goals: 0, assists: 0, minutes: 0, ratingSum: 0, rated: 0 },
    ...extra,
  })

  it('sums the competitions of a club season, without friendlies, and internationals apart', () => {
    const seasons = foldSeasons([
      row(2046, 1, 1, { starts: 30, goals: 9, stats: [1, 2] }),
      row(2046, 1, 0, { starts: 4, goals: 7 }),
      row(2046, 1, 2, { starts: 5, goals: 2, stats: [10, 20] }),
      row(2046, 1, 3, { starts: 1, goals: 1, stats: [100, 200] }),
      row(2046, 1, 4, { starts: 2, goals: 5, stats: [3, 4] }),
      // Moved after a friendly: the spell stays, without the match.
      row(2047, 1, 1),
      row(2047, 1, 0, { starts: 1, goals: 1 }),
      row(2047, 2, 1, { starts: 24, goals: 3 }),
      // Internationals of either club's time are one line.
      row(2047, 1, 4, { starts: 1 }),
      row(2047, 2, 4, { starts: 2 }),
      row(2048, -1, 1),
    ])
    expect(seasons.map((s) => [s.year, s.kind, s.team, s.starts, s.goals])).toEqual([
      [2046, ROW_KIND_CLUB, 1, 36, 12],
      [2046, ROW_KIND_INTERNATIONAL, -1, 2, 5],
      [2047, ROW_KIND_CLUB, 1, 0, 0],
      [2047, ROW_KIND_CLUB, 2, 24, 3],
      [2047, ROW_KIND_INTERNATIONAL, -1, 3, 0],
      [2048, ROW_KIND_CLUB, -1, 0, 0],
    ])
    expect(seasons[0].stats).toEqual([111, 222])
    expect(unpackSeasons(packSeasons(seasons.slice(2)))).toEqual(seasons.slice(2))
  })

  it('fails on a competition that is not known', () => {
    expect(() => foldSeasons([row(2046, 1, 5)])).toThrow(/unknown competition kind 5/)
  })
})

describe('currentSeasonEntries', () => {
  const line = statLine({ minutes: 1260, starts: 14, goals: 3, assists: 1, shots: 40 })
  const recorded = [{ year: 2047, kind: 7, team: 3, minutes: 1260, starts: 14, subs: 0 }]
  const entries = (seasons, player) =>
    currentSeasonEntries(seasons, { teamId: 3, ...player }).map((e) => [
      e.year,
      e.kind,
      e.team,
      e.minutes,
    ])

  it('adds the current season only when the history lacks it', () => {
    expect(entries(recorded, { seasonStats: line })).toEqual([])
    expect(entries([], { seasonStats: line })).toEqual([[0, ROW_KIND_CLUB, 3, 1260]])
    expect(entries([], { seasonStats: { ...line, minutes: 0 } })).toEqual([])
    expect(entries([], { seasonStats: null })).toEqual([])
    const [entry] = currentSeasonEntries([], { teamId: 3, seasonStats: line })
    expect(entry.stats[DETAIL_STATS.indexOf('shots')]).toBe(40)
  })

  it('adds only the spell that the history lacks after a move', () => {
    const now = statLine({ minutes: 400, starts: 5 })
    const seasonStints = [{ line: now }, { teamId: 9, line }]
    const player = { teamId: 4, seasonStats: statLine({ minutes: 1660, starts: 19 }), seasonStints }
    expect(entries(recorded, player)).toEqual([[0, ROW_KIND_CLUB, 4, 400]])
    expect(entries([], player)).toEqual([
      [0, ROW_KIND_CLUB, 4, 400],
      [0, ROW_KIND_CLUB, 9, 1260],
    ])
  })

  it('adds internationals as their own', () => {
    expect(entries(recorded, { seasonStats: line, internationalStats: line })).toEqual([
      [0, ROW_KIND_INTERNATIONAL, -1, 1260],
    ])
  })
})

describe('attachCareerHistory', () => {
  const rows = [
    historyRow({
      team: 10,
      year: 2040,
      starts: 20,
      minutes: 1800,
      goals: 4,
      ratingSum: 1400,
      rated: 20,
    }),
    historyRow({
      team: 11,
      year: 2041,
      starts: 30,
      minutes: 2700,
      goals: 8,
      assists: 3,
      shots: 60,
      distanceTenths: 3000,
      ratingSum: 2130,
      rated: 30,
    }),
    historyRow({
      team: 11,
      year: 2041,
      starts: 3,
      minutes: 270,
      goals: 1,
      ratingSum: 210,
      rated: 3,
    }),
    historyRow({
      team: 11,
      year: 2041,
      competition: 4,
      starts: 2,
      minutes: 180,
      ratingSum: 140,
      rated: 2,
      xgpHundredths: -50,
    }),
    historyRow({ team: 99, year: 2030 }), // a retired person's row
    historyRow({ team: 11, year: 2041, competition: 0, starts: 6, minutes: 540, goals: 5 }),
  ]

  it('gives each player their seasons and current season, and exports them by UID', async () => {
    const save = await openSave(rows, indexFrame({ retired: [4], lists: [[], [0, 1, 3, 2, 5]] }))
    const players = [
      {
        name: 'With history',
        uniqueId: 501,
        historySlot: 1,
        teamId: 11,
        seasonStats: null,
      },
      {
        name: 'No history yet',
        uniqueId: 502,
        historySlot: NO_HISTORY,
        teamId: 10,
        seasonStats: {
          minutes: 90,
          starts: 1,
          subs: 0,
          goals: 0,
          assists: 0,
          ratingSum: 70,
          rated: 1,
        },
      },
      { name: 'No slot', uniqueId: 503, teamId: 10 },
    ]
    const warnings = []
    const report = await attachCareerHistory(save, players, warnings)
    expect(warnings).toEqual([])
    expect(report).toMatchObject({ withCareer: 2, careerRows: 5 })
    expect(
      unpackSeasons(players[0].career).map((s) => [s.year, s.kind, s.team, s.starts, s.goals])
    ).toEqual([
      [2040, 7, 10, 20, 4],
      [2041, 7, 11, 33, 9],
      [2041, 8, -1, 2, 0],
    ])
    expect(unpackSeasons(players[1].career)).toEqual([
      expect.objectContaining({ year: 0, team: 10, starts: 1, minutes: 90 }),
    ])
    expect(players[2].career).toBeUndefined()

    const clubs = {
      teamFields: (id) =>
        ({ 10: { shortName: 'Etropole', slot: 0 }, 11: { name: 'CSKA 1948', slot: 1 } })[id],
    }
    const exported = JSON.parse(careerHistoryJson(players, clubs).json)
    expect(exported.version).toBe(2)
    expect(exported.clubs).toEqual(['Etropole', 'CSKA 1948'])
    expect(exported.players['501']).toEqual([
      [2040, 7, 0, 1, 20, 0, 4, 0, 1800, 1400, 20],
      [2041, 7, 1, 2, 33, 0, 9, 3, 2970, 2340, 33],
      [2041, 8, -1, 0, 2, 0, 0, 0, 180, 140, 2],
    ])
    expect(exported.players['502']).toEqual([[0, 7, 0, 1, 1, 0, 0, 0, 90, 70, 1]])
    expect(exported.players['503']).toBeUndefined()

    const { fields, players: stats } = exported.stats
    expect(Object.keys(stats)).toEqual(['501', '502'])
    const values = unpackVarints(stats['501'])
    expect(values).toHaveLength(3 * fields.length)
    const stat = (season, name) => values[season * fields.length + fields.indexOf(name)]
    expect([stat(0, 'shots'), stat(1, 'shots'), stat(2, 'xgpHundredths')]).toEqual([0, 60, -50])
    // The league matches of 2041 have the advanced block, the cup ones don't.
    expect([stat(0, 'advancedMinutes'), stat(1, 'advancedMinutes')]).toEqual([0, 2700])

    const without = JSON.parse(careerHistoryJson(players, clubs).jsonWithoutStats())
    expect(without).toEqual({ ...exported, stats: undefined })
  })

  it('drops only the players whose own history cannot be read', async () => {
    const count = 400
    const many = Array.from({ length: count }, () => historyRow({ team: 1, minutes: 90 }))
    const lists = many.map((_, row) => [row])
    const save = await openSave(many, indexFrame({ lists }))
    const players = many.map((_, slot) => ({ historySlot: slot }))
    players[5].historySlot = 124518401
    players[7].historySlot = 8 // also player 8's
    const warnings = []
    const report = await attachCareerHistory(save, players, warnings)
    expect(report.withCareer).toBe(count - 3)
    expect([5, 7, 8].every((i) => players[i].career === undefined)).toBe(true)
    expect(warnings).toEqual(['career history unavailable for 3 players'])
  })

  it("reads only the managed club's careers with teamOnly, but checks everyone's", async () => {
    // One bad slot in 100 is acceptable, though it is half of the managed club's.
    const count = 200
    const many = Array.from({ length: count }, (_, i) =>
      historyRow({ team: 10, year: 2040, starts: i % 30, minutes: 90 })
    )
    const save = await openSave(many, indexFrame({ lists: many.map((_, i) => [i]) }))
    const players = many.map((_, i) => ({
      name: `P${i}`,
      uniqueId: i + 1,
      historySlot: i,
      managed: i < 2,
    }))
    players[1].historySlot = 124518401
    const warnings = []
    const report = await attachCareerHistory(save, players, warnings, undefined, { teamOnly: true })
    expect(report.withCareer).toBe(1)
    expect(players.filter((p) => p.career)).toEqual([players[0]])

    const team = JSON.parse(
      careerHistoryJson(players, undefined, undefined, { teamOnly: true }).json
    )
    expect(team.scope).toBe('team')
    expect(Object.keys(team.players)).toEqual(['1'])

    await attachCareerHistory(save, players, warnings)
    const all = JSON.parse(careerHistoryJson(players, undefined).json)
    expect(all.scope).toBeUndefined()
    expect(Object.keys(all.players)).toHaveLength(count - 1)
  })

  it('leaves careers undefined with a warning when two players claim one row', async () => {
    const save = await openSave(rows, indexFrame({ lists: [[0], [0]] }))
    const players = [{ historySlot: 0 }, { historySlot: 1 }]
    const warnings = []
    const report = await attachCareerHistory(save, players, warnings)
    expect(report.withCareer).toBe(0)
    expect(players.every((p) => p.career === undefined)).toBe(true)
    expect(warnings[0]).toMatch(/career history unavailable: two players claim history row 0/)
  })

  it('leaves careers undefined with a warning when the save has no history section', async () => {
    const save = await SaveFile.open(bufferSource(buildSave([['game_db', new Uint8Array([1])]])))
    const warnings = []
    await attachCareerHistory(save, [{ historySlot: 0 }], warnings)
    expect(warnings[0]).toMatch(/career history unavailable/)
  })
})
