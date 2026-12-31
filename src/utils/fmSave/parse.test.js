import { afterEach, describe, expect, it, vi } from 'vitest'
import { ClubIndex } from './clubs.js'
import { FEMALE, MALE, NAME_POOL_SIGNATURE } from './layout.js'
import { parseGameDb } from './parse.js'
import { closingPersonHeader } from './playerScan.js'

const enc = new TextEncoder()

class Writer {
  constructor(size) {
    this.bytes = new Uint8Array(size)
    this.view = new DataView(this.bytes.buffer)
  }
  u8(at, v) {
    this.bytes[at] = v
  }
  u16(at, v) {
    this.view.setUint16(at, v, true)
  }
  i16(at, v) {
    this.view.setInt16(at, v, true)
  }
  u32(at, v) {
    this.view.setUint32(at, v, true)
  }
  put(at, arr) {
    this.bytes.set(arr, at)
  }
}

function pools(first, sur, common) {
  const out = [...NAME_POOL_SIGNATURE]
  const u32 = (v) => [v & 255, (v >> 8) & 255, (v >> 16) & 255, v >>> 24]
  for (const list of [first, sur, common]) {
    out.push(...u32(list.length))
    list.forEach((name, id) => {
      out.push(...u32(id), ...u32(enc.encode(name).length), ...enc.encode(name))
    })
  }
  return out
}

/** One synthetic FM27 player record (+ person block + closing header) after the name pools. */
function buildGameDb({
  commonName = 0xffffffff,
  closing = true,
  flags = 0,
  teamId = 0xffffffff,
  traits = [],
} = {}) {
  const poolBytes = pools(['Ana', 'Bruno'], ['Silva', 'Costa'], ['Brunão'])
  const w = new Writer(poolBytes.length + 64 + 400)
  w.put(0, poolBytes)
  const R = poolBytes.length + 64
  const pindex = 41
  // record header (negative offsets)
  w.u32(R - 19, pindex)
  w.u32(R - 15, 500) // uid
  w.u32(R - 11, 500) // uid copy
  w.u8(R - 7, 3) // object kind
  // record body
  w.u16(R + 0, 150) // CA
  w.i16(R + 2, 170) // PA
  w.u8(R + 8, 10) // reputation bucket
  w.u32(R + 16, teamId) // 0xffffffff: no team
  for (let i = 0; i < 15; i++) w.u8(R + 24 + i, 1)
  w.u8(R + 24 + 3, 20) // DC
  w.u8(R + 24 + 5, 16) // DM
  for (let i = 0; i < 54; i++) w.u8(R + 39 + i, 50) // raw 50 -> 10
  w.u8(R + 39 + 0, 100) // crossing -> 20
  w.u8(R + 39 + 24, 100) // left foot -> 20
  w.u8(R + 39 + 25, 30) // right foot -> 6
  w.u32(R + 93, 1_234_567) // transfer value
  w.put(R + 102, [0x01, 0x00, 0x6c, 0x07]) // marker
  w.u16(R + 106, 7_550) // match sharpness
  w.u16(R + 110, 9_262) // condition
  w.u8(R + 121, 188) // height
  // person block: legal name length 0 -> birth = blockStart + 19
  const birth = R + 160
  const block = birth - 19
  for (const half of [0, 1]) {
    const bits = traits.filter((bit) => bit >> 5 === half)
    w.u32(
      block - 8 + 4 * half,
      bits.reduce((word, bit) => (word | (1 << (bit & 31))) >>> 0, 0)
    )
  }
  w.u32(block, 1) // first name "Bruno"
  w.u32(block + 5, 1) // surname "Costa"
  w.u32(block + 10, commonName)
  w.u32(birth, (2010 << 16) | 32) // 1 Feb 2010
  w.u16(birth + 14, 7) // nation id
  w.put(birth + 22, [11, 12, 13, 14, 15, 16, 17, 18]) // personality
  // closing person header: pindex + 1, then the unique id twice
  if (closing) {
    w.u8(R + 213, flags) // person flags, 7 bytes before the header
    w.u32(R + 220, pindex + 1)
    w.u32(R + 224, 2_002_330_039)
    w.u32(R + 228, 2_002_330_039)
  }
  return { gameDb: w.bytes, recordOffset: R }
}

describe('parseGameDb', () => {
  it('decodes a synthetic player record end to end', () => {
    const { gameDb } = buildGameDb()
    const { players, report } = parseGameDb(gameDb, '2036-07-01')
    expect(report).toMatchObject({ players: 1, markerless: 0, withPerson: 1 })
    const [p] = players
    expect(p).toMatchObject({
      uid: 500,
      uniqueId: 2_002_330_039,
      name: 'Bruno Costa',
      birthDate: '2010-02-01',
      age: 26,
      nationId: 7,
      ca: 150,
      pa: 170,
      heightCm: 188,
      transferValue: 1_234_567,
      leftFoot: 20,
      rightFoot: 6,
      condition: 93,
      sharpness: 76,
      teamSlot: undefined, // no club
    })
    expect(p.attributes.crossing).toBe(20)
    expect(p.attributes.flair).toBe(10) // first attribute stored after the feet
    expect(p.attributes.concentration).toBe(10)
    expect(p.positions).toMatchObject({ DC: 20, DM: 16, GK: 1 })
    expect(p.personality).toMatchObject({ adaptability: 11, controversy: 18 })
  })

  it('prefers the common name', () => {
    const { gameDb } = buildGameDb({ commonName: 0 })
    expect(parseGameDb(gameDb, '2036-07-01').players[0].name).toBe('Brunão')
  })

  it('leaves uniqueId empty without a closing header', () => {
    const { gameDb } = buildGameDb({ closing: false })
    const [p] = parseGameDb(gameDb, '2036-07-01').players
    expect(p.uniqueId).toBeUndefined()
    expect(p.name).toBe('Bruno Costa')
  })

  it('fails when the save holds no player records', () => {
    expect(() => parseGameDb(new Uint8Array(pools(['A'], ['B'], ['C'])), '2036-07-01')).toThrow(
      /no player records/
    )
  })
})

describe('parseGameDb gender filter', () => {
  const MENS_CLUB = 353
  const WOMENS_CLUB = 354
  const FEMALE_FLAGS = 0x12
  const CLOCK = '2036-07-01'

  afterEach(() => vi.restoreAllMocks())

  const parse = (save, managedClubUid) => {
    const clubs = new ClubIndex()
    clubs.clubs = [
      { uid: MENS_CLUB, gender: MALE, teams: [] },
      { uid: WOMENS_CLUB, gender: FEMALE, teams: [] },
    ]
    clubs.clubByUid = new Map(clubs.clubs.map((club) => [club.uid, club]))
    vi.spyOn(ClubIndex, 'read').mockReturnValue(clubs)
    return parseGameDb(buildGameDb(save).gameDb, CLOCK, undefined, managedClubUid)
  }

  // The synthetic player has no club, so these also cover free agents.
  it('reads traits from both halves of their bits, without those of unknown meaning', () => {
    const traitsOf = (traits) =>
      parseGameDb(buildGameDb({ traits }).gameDb, '2036-07-01').players[0].traits
    expect(traitsOf([0, 11, 31, 35, 48, 53, 63])).toEqual([
      'Runs with ball down left',
      'Curls ball',
      "Arrives late in opponents' area",
      'Tries tricks',
      'Will retire at top',
    ])
    expect(traitsOf([])).toEqual([])
  })

  it('reads gender from the person flags', () => {
    expect(parse({ flags: 0x22 }).players[0].gender).toBe(MALE)
    expect(parse({ flags: FEMALE_FLAGS }).players[0].gender).toBe(FEMALE)
    expect(parse({ closing: false }).players[0].gender).toBeUndefined()
  })

  it("keeps players of the managed club's gender", () => {
    const men = parse({ flags: 2 }, MENS_CLUB)
    expect(men.players).toHaveLength(1)
    expect(men.report).toMatchObject({ keptGender: MALE, excludedByGender: 0 })
    expect(parse({ flags: FEMALE_FLAGS }, WOMENS_CLUB).players).toHaveLength(1)
  })

  it('drops players of the other gender', () => {
    // The only player is dropped, which parseGameDb reports as an empty save.
    expect(() => parse({ flags: FEMALE_FLAGS }, MENS_CLUB)).toThrow(/no players decoded/)
    expect(() => parse({ flags: 2 }, WOMENS_CLUB)).toThrow(/no players decoded/)
  })

  it('keeps everyone without a known managed club, and players of unknown gender', () => {
    const unmanaged = parse({ flags: FEMALE_FLAGS })
    expect(unmanaged.players).toHaveLength(1)
    expect(unmanaged.report.keptGender).toBeUndefined()
    expect(parse({ flags: FEMALE_FLAGS }, 999).players).toHaveLength(1)
    expect(parse({ closing: false }, MENS_CLUB).players).toHaveLength(1)
  })
})

describe('parseGameDb squad first', () => {
  const MANAGED_CLUB = 353
  const TEAM_ID = 9001
  const CLOCK = '2036-07-01'

  afterEach(() => vi.restoreAllMocks())

  const withClubTable = (uniqueId) => {
    const clubs = new ClubIndex()
    clubs.clubs = [{ uid: MANAGED_CLUB, uniqueId, name: 'Managed FC', gender: MALE, teams: [] }]
    clubs.clubByUid = new Map(clubs.clubs.map((club) => [club.uid, club]))
    clubs.teamToClub.set(TEAM_ID, [MANAGED_CLUB, 0])
    vi.spyOn(ClubIndex, 'read').mockReturnValue(clubs)
  }

  it("hands over the managed club's players before decoding everyone", () => {
    withClubTable()
    const events = []
    const result = parseGameDb(
      buildGameDb({ teamId: TEAM_ID }).gameDb,
      CLOCK,
      ({ stage }) => events.push(stage),
      MANAGED_CLUB,
      (squad, clubs) => {
        events.push('onSquad')
        expect(squad).toHaveLength(1)
        expect(squad[0]).toMatchObject({ name: 'Bruno Costa', clubUid: MANAGED_CLUB })
        expect(clubs.clubByUid.has(MANAGED_CLUB)).toBe(true)
      }
    )
    expect(events.indexOf('squad')).toBeLessThan(events.indexOf('onSquad'))
    expect(events.indexOf('onSquad')).toBeLessThan(events.indexOf('decoding'))
    expect(result.players).toHaveLength(1)
  })

  it('finds the managed club by a unique id that differs from its uid', () => {
    withClubTable(MANAGED_CLUB + 1)
    const onSquad = vi.fn()
    const gameDb = buildGameDb({ teamId: TEAM_ID }).gameDb
    const result = parseGameDb(gameDb, CLOCK, undefined, MANAGED_CLUB + 1, onSquad)
    expect(onSquad).toHaveBeenCalledTimes(1)
    expect(result.players[0].managed).toBe(true)
    expect(result.report.keptGender).toBe(MALE)
  })

  it('decodes everyone the same with or without a squad pass', () => {
    withClubTable()
    const gameDb = buildGameDb({ teamId: TEAM_ID }).gameDb
    const plain = parseGameDb(gameDb, CLOCK, undefined, MANAGED_CLUB)
    const squadFirst = parseGameDb(gameDb, CLOCK, undefined, MANAGED_CLUB, () => {})
    expect(squadFirst.players).toEqual(plain.players)
    expect(squadFirst.report).toEqual(plain.report)
  })

  it('skips the squad pass without a managed club in the club table or any squad player', () => {
    withClubTable()
    const onSquad = vi.fn()
    parseGameDb(buildGameDb({ teamId: TEAM_ID }).gameDb, CLOCK, undefined, undefined, onSquad)
    parseGameDb(buildGameDb({ teamId: TEAM_ID }).gameDb, CLOCK, undefined, 999, onSquad)
    parseGameDb(buildGameDb().gameDb, CLOCK, undefined, MANAGED_CLUB, onSquad)
    expect(onSquad).not.toHaveBeenCalled()
  })
})

describe('parseGameDb topPercent', () => {
  const MANAGED_CLUB = 353
  const TEAM_ID = 9001
  const CLOCK = '2036-07-01'

  afterEach(() => vi.restoreAllMocks())

  /** A game_db of players like buildGameDb's, with their own potential and team. */
  // Indexes apart from each other: one record's index must not look like the last one's header.
  const gameDbOf = (players) => {
    const parts = players.map(({ pa, teamId, flags }, i) => {
      const { gameDb, recordOffset: R } = buildGameDb({ teamId, flags })
      const view = new DataView(gameDb.buffer)
      view.setUint32(R - 19, 100 + 10 * i, true)
      view.setUint32(R - 15, 1000 + i, true)
      view.setUint32(R - 11, 1000 + i, true)
      view.setInt16(R + 2, pa, true)
      view.setUint32(R + 220, 101 + 10 * i, true)
      view.setUint32(R + 224, 5000 + i, true)
      view.setUint32(R + 228, 5000 + i, true)
      return i === 0 ? gameDb : gameDb.subarray(R - 64)
    })
    const out = new Uint8Array(parts.reduce((sum, part) => sum + part.length, 0))
    let at = 0
    for (const part of parts) {
      out.set(part, at)
      at += part.length
    }
    return out
  }
  const withClubTable = () => {
    const clubs = new ClubIndex()
    clubs.clubs = [{ uid: MANAGED_CLUB, name: 'Managed FC', gender: MALE, teams: [] }]
    clubs.clubByUid = new Map(clubs.clubs.map((club) => [club.uid, club]))
    clubs.teamToClub.set(TEAM_ID, [MANAGED_CLUB, 0])
    vi.spyOn(ClubIndex, 'read').mockReturnValue(clubs)
  }
  const parse = (players, topPercent) =>
    parseGameDb(gameDbOf(players), CLOCK, undefined, MANAGED_CLUB, undefined, topPercent)

  it("keeps the players of highest potential and all of the managed club's, unchanged", () => {
    withClubTable()
    const save = [{ pa: 120 }, { pa: 180 }, { pa: 60, teamId: TEAM_ID }, { pa: 90 }]
    const all = parse(save)
    expect(all.players).toHaveLength(4)
    expect(all.report.topPercent).toBeUndefined()

    const best = parse(save, 25)
    expect(best.players).toEqual([all.players[1], all.players[2]])
    expect(best.players.map((p) => p.managed)).toEqual([false, true])
    expect(best.report).toMatchObject({ topPercent: 25, playersInSave: 4, players: 2 })
  })

  it('takes the share of the players of the right gender only', () => {
    withClubTable()
    const best = parse([{ pa: 199, flags: 0x12 }, { pa: 100 }, { pa: 150 }], 50)
    expect(best.players.map((p) => p.pa)).toEqual([150])
    expect(best.report).toMatchObject({ playersInSave: 2, excludedByGender: 1 })
  })
})

describe('closingPersonHeader', () => {
  it('only searches inside its window', () => {
    const { gameDb, recordOffset } = buildGameDb()
    const end = recordOffset + 232
    expect(closingPersonHeader(gameDb, 41, recordOffset + 122, end)).toEqual([
      recordOffset + 220,
      2_002_330_039,
    ])
    expect(closingPersonHeader(gameDb, 41, recordOffset + 122, recordOffset + 223)).toBeUndefined()
  })

  // pindex 41 -> needle 42, then uid twice.
  const header = (uid) => [42, 0, 0, 0, ...u32(uid), ...u32(uid)]
  const u32 = (v) => [v & 0xff, (v >>> 8) & 0xff, (v >>> 16) & 0xff, v >>> 24]
  const window = (...parts) => new Uint8Array([0, 0, 0, 0, ...parts.flat(), 0, 0, 0, 0])

  it('accepts unique ids outside the old record-uid ordering', () => {
    // Formerly rejected: below the record uid (floor) and above the next record uid (ceiling).
    const low = window(header(7))
    expect(closingPersonHeader(low, 41, 0, low.length)).toEqual([4, 7])
    const high = window(header(4_000_000_000))
    expect(closingPersonHeader(high, 41, 0, high.length)).toEqual([4, 4_000_000_000])
  })

  it('accepts a repeated identical uid and keeps the first hit', () => {
    const bytes = window(header(123_456), [9, 9], header(123_456))
    expect(closingPersonHeader(bytes, 41, 0, bytes.length)).toEqual([4, 123_456])
  })

  it('rejects two distinct uids', () => {
    const bytes = window(header(123_456), header(654_321))
    expect(closingPersonHeader(bytes, 41, 0, bytes.length)).toBeUndefined()
  })

  it('ignores pairs whose copy differs or that are 0 / missing', () => {
    const bad = [42, 0, 0, 0, ...u32(5), ...u32(6)]
    const zero = header(0)
    const missing = header(0xffffffff)
    const bytes = window(bad, zero, missing, header(77))
    expect(closingPersonHeader(bytes, 41, 0, bytes.length)).toEqual([4 + 36, 77])
  })
})
