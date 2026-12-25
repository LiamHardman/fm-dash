import { describe, expect, it } from 'vitest'
import {
  HISTORY_ATTRIBUTE_KEYS,
  readAttributeHistory,
  SNAPSHOT_BYTES,
  SNAPSHOT_LEAD,
} from './attributeHistory.js'
import { careerHistoryJson } from './careerExport.js'
import {
  ATTRIBUTE_KEYS,
  HIDDEN_ATTRIBUTE_KEYS,
  PlayerLayout,
  storedAttributeIndex,
} from './layout.js'

const RECORD = 40
// Every attribute its own value, so that a wrong order shows.
const valuesNow = HISTORY_ATTRIBUTE_KEYS.map((_, i) => 20 + i)
const older = (by) => valuesNow.map((value) => value - by)

/** A player's record, some other data, and the list of snapshots. */
function gameDb(snapshots, { count = snapshots.length, tail = 200 } = {}) {
  const listAt = RECORD + PlayerLayout.DECODE_EXTENT + 50
  const db = new Uint8Array(listAt + 4 + snapshots.length * SNAPSHOT_BYTES + tail)
  HISTORY_ATTRIBUTE_KEYS.forEach((key, i) => {
    const stored = storedAttributeIndex(ATTRIBUTE_KEYS.indexOf(key))
    db[RECORD + PlayerLayout.ATTRIBUTES_OFFSET + stored] = valuesNow[i]
  })
  new DataView(db.buffer).setUint32(listAt, count, true)
  snapshots.forEach((values, i) => {
    const at = listAt + 4 + i * SNAPSHOT_BYTES
    db[at] = SNAPSHOT_LEAD
    db.set(values, at + 1)
  })
  return db
}
const read = (db) => readAttributeHistory(db, RECORD, db.length)

describe('readAttributeHistory', () => {
  it('covers every attribute but the hidden ones', () => {
    expect([...HISTORY_ATTRIBUTE_KEYS, ...HIDDEN_ATTRIBUTE_KEYS].sort()).toEqual(
      [...ATTRIBUTE_KEYS].sort()
    )
  })

  it('reads the snapshots, oldest first', () => {
    const snapshots = [older(9), older(4), older(1)]
    expect(read(gameDb(snapshots))).toEqual(snapshots)
    expect(read(gameDb([valuesNow]))).toEqual([valuesNow])
  })

  it('finds nothing when the newest is not like the current attributes', () => {
    expect(read(gameDb([valuesNow, older(9)]))).toBeUndefined()
  })

  it('finds nothing without a list, or with one that is damaged', () => {
    expect(read(gameDb([]))).toBeUndefined()
    expect(read(gameDb([valuesNow], { count: 5000 }))).toBeUndefined()
    expect(read(gameDb([valuesNow], { count: 2 }))).toBeUndefined()
    expect(read(gameDb([valuesNow.with(3, 0), valuesNow]))).toBeUndefined()
  })
})

describe('careerHistoryJson with monthly attributes', () => {
  const player = { uniqueId: 7, name: 'A', attributeHistory: [older(1), valuesNow] }

  it('sends them even when nobody has a career', () => {
    const { json, players, progress } = careerHistoryJson([player], undefined, '2048-06-17')
    expect({ players, progress }).toEqual({ players: 0, progress: 1 })
    expect(JSON.parse(json).progress).toEqual({
      attributes: HISTORY_ATTRIBUTE_KEYS,
      end: '2048-06',
      players: { 7: [older(1), valuesNow] },
    })
  })

  it('leaves them out when there are none', () => {
    expect(careerHistoryJson([{ uniqueId: 7, name: 'A' }], undefined, '2048-06-17')).toBeUndefined()
  })
})
