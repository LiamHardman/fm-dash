import { describe, expect, it } from 'vitest'
import { ref, shallowRef } from 'vue'
import { positionRank, sortPlayers } from '../utils/playerSorting'
import { usePlayerSorting } from './usePlayerSorting'

it('applies shared sides to Football Manager combined positions', () => {
  expect(positionRank('D/WB (R)')).toBe(positionRank('DR'))
  expect(positionRank('M/AM (LC)')).toBe(positionRank('MC'))
  expect(positionRank('ST (C)')).toBe(positionRank('ST'))
})

describe('sortPlayers', () => {
  const order = (players, spec) => sortPlayers(players, spec).map((p) => p.uid)

  it('sorts text without case, missing values last ascending and first descending', () => {
    const players = [{ uid: 1, name: 'b' }, { uid: 2 }, { uid: 3, name: 'A' }]
    expect(order(players, { field: 'name', direction: 'asc' })).toEqual([3, 1, 2])
    expect(order(players, { field: 'name', direction: 'desc' })).toEqual([2, 1, 3])
  })

  it('sorts positions by pitch order and keeps ties in their original order', () => {
    const players = [
      { uid: 1, position: 'ST (C)' },
      { uid: 2, position: 'GK' },
      { uid: 3, position: 'ST (C)' },
    ]
    expect(order(players, { field: 'position', direction: 'asc' })).toEqual([2, 1, 3])
    expect(order(players, { field: 'position', direction: 'desc' })).toEqual([1, 3, 2])
  })
})

describe('usePlayerSorting', () => {
  it('sorts a large Dataset before the first render and follows later changes', () => {
    const source = shallowRef(Array.from({ length: 5000 }, (_, i) => ({ uid: i, age: i })))
    const spec = ref({ field: 'age', direction: 'desc', goalkeeper: false })
    const state = usePlayerSorting(source, spec, 1000)
    expect(state.sortedPlayers.value).toHaveLength(1000)
    expect(state.sortedPlayers.value[0].uid).toBe(4999)
    expect(state.totalSortedCount.value).toBe(5000)
    expect(state.isSliced.value).toBe(true)

    spec.value = { ...spec.value, direction: 'asc' }
    expect(state.sortedPlayers.value[0].uid).toBe(0)
    source.value = source.value.slice(10, 20)
    expect(state.sortedPlayers.value[0].uid).toBe(10)
    expect(state.isSliced.value).toBe(false)
  })

  it('sorts by the goalkeeper stat in goalkeeper view', () => {
    const source = [
      { uid: 1, pac: 90, div: 20 },
      { uid: 2, pac: 20, div: 90 },
    ]
    const spec = { field: 'pac', direction: 'desc', goalkeeper: true }
    expect(usePlayerSorting(source, spec).sortedPlayers.value[0].uid).toBe(2)
  })
})
