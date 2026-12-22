import { zstdCompressSync } from 'node:zlib'
import { describe, expect, it } from 'vitest'
import { careerHistoryJson } from './careerExport.js'
import {
  attachCareerHistory,
  careerRows,
  currentSeasonEntry,
  foldSeasons,
  HISTORY_HEADER,
  HISTORY_ROW_BYTES,
  INDEX_FOOTER,
  INDEX_HEADER,
  NO_HISTORY,
  packSeasons,
  parseCareerIndex,
  ROW_KIND_CLUB,
  ROW_KIND_UNATTRIBUTED,
  readCareerIndex,
  readHistorySlot,
  SLOT_MARKER,
  streamHistoryRows,
  unpackSeasons,
} from './careerHistory.js'
import { bufferSource, SaveFile } from './container.js'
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
  return row
}

function historySection(rows) {
  const out = new Uint8Array(HISTORY_HEADER.length + rows.length * HISTORY_ROW_BYTES)
  out.set(HISTORY_HEADER, 0)
  rows.forEach((row, i) => out.set(row, HISTORY_HEADER.length + i * HISTORY_ROW_BYTES))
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
  // [u16 day][u16 year][u8] marker [i32 slot], inside a window ending at the closing header.
  const window = (year, slot, extra = []) =>
    new Uint8Array([
      ...extra,
      ...le16(0x13),
      ...le16(year),
      0,
      ...SLOT_MARKER,
      ...le32(slot),
      9,
      9,
      9,
      9,
    ])

  it('reads the slot after the marker that follows a year', () => {
    const bytes = window(2046, 112779)
    expect(readHistorySlot(bytes, 0, bytes.length)).toBe(112779)
  })

  it('skips markers not preceded by a plausible year and takes the last good one', () => {
    const decoy = [...le16(0), ...le16(1900), 0, ...SLOT_MARKER, ...le32(5)]
    const bytes = new Uint8Array([...window(2030, 7), ...decoy, ...window(2041, 42).slice()])
    expect(readHistorySlot(bytes, 0, bytes.length)).toBe(42)
  })

  it('returns NO_HISTORY for -1 and undefined without a marker', () => {
    const none = window(2040, 0xffffffff)
    expect(readHistorySlot(none, 0, none.length)).toBe(NO_HISTORY)
    expect(readHistorySlot(new Uint8Array(40), 0, 40)).toBeUndefined()
  })

  it('ignores a marker whose slot would cross the closing header', () => {
    const bytes = window(2046, 3)
    expect(readHistorySlot(bytes, 0, bytes.length - 6)).toBeUndefined()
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

describe('foldSeasons and currentSeasonEntry', () => {
  it('sums a club season split across competitions and keeps first-seen order', () => {
    const rows = [
      {
        year: 2046,
        team: 1,
        starts: 30,
        subs: 1,
        goals: 9,
        assists: 4,
        minutes: 2700,
        ratingSum: 2100,
        rated: 31,
      },
      {
        year: 2046,
        team: 1,
        starts: 5,
        subs: 2,
        goals: 2,
        assists: 5,
        minutes: 439,
        ratingSum: 515,
        rated: 7,
      },
      {
        year: 2047,
        team: 2,
        starts: 24,
        subs: 0,
        goals: 3,
        assists: 5,
        minutes: 2126,
        ratingSum: 1640,
        rated: 24,
      },
      {
        year: 2046,
        team: -1,
        starts: 2,
        subs: 0,
        goals: 0,
        assists: 0,
        minutes: 180,
        ratingSum: 140,
        rated: 2,
      },
      {
        year: 2047,
        team: -1,
        starts: 0,
        subs: 0,
        goals: 0,
        assists: 0,
        minutes: 0,
        ratingSum: 0,
        rated: 0,
      },
    ]
    const seasons = foldSeasons(rows)
    expect(seasons.map((s) => [s.year, s.kind, s.team, s.starts, s.goals])).toEqual([
      [2046, ROW_KIND_CLUB, 1, 35, 11],
      [2047, ROW_KIND_CLUB, 2, 24, 3],
      [2046, ROW_KIND_UNATTRIBUTED, -1, 2, 0],
      [2047, ROW_KIND_CLUB, -1, 0, 0],
    ])
    expect(unpackSeasons(packSeasons(seasons))).toEqual(seasons)
  })

  it('adds the current season only when the history lacks it', () => {
    const line = {
      minutes: 1260,
      starts: 14,
      subs: 0,
      goals: 3,
      assists: 1,
      ratingSum: 980,
      rated: 14,
    }
    const recorded = [{ year: 2047, kind: 7, team: 3, minutes: 1260, starts: 14, subs: 0 }]
    expect(currentSeasonEntry(recorded, line, 3)).toBeUndefined()
    expect(currentSeasonEntry([], line, 3)).toMatchObject({
      year: 0,
      team: 3,
      starts: 14,
      goals: 3,
    })
    expect(currentSeasonEntry([], { ...line, minutes: 0 }, 3)).toBeUndefined()
    expect(currentSeasonEntry([], null, 3)).toBeUndefined()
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
    historyRow({ team: -1, year: 2041, starts: 2, minutes: 180, ratingSum: 140, rated: 2 }), // minutes without a team
    historyRow({ team: 99, year: 2030 }), // a retired person's row
  ]

  it('gives each player their seasons and current season, and exports them by UID', async () => {
    const save = await openSave(rows, indexFrame({ retired: [4], lists: [[], [0, 1, 3, 2]] }))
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
    expect(report).toMatchObject({ withCareer: 2, careerRows: 4 })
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
    expect(exported.version).toBe(1)
    expect(exported.clubs).toEqual(['Etropole', 'CSKA 1948'])
    expect(exported.players['501']).toEqual([
      [2040, 7, 0, 1, 20, 0, 4, 0, 1800, 1400, 20],
      [2041, 7, 1, 2, 33, 0, 9, 3, 2970, 2340, 33],
      [2041, 8, -1, 0, 2, 0, 0, 0, 180, 140, 2],
    ])
    expect(exported.players['502']).toEqual([[0, 7, 0, 1, 1, 0, 0, 0, 90, 70, 1]])
    expect(exported.players['503']).toBeUndefined()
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
