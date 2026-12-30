import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { effectScope, shallowRef } from 'vue'
import { usePerformanceFilters } from './usePerformanceFilters'

const api = vi.hoisted(() => ({ fetchPerformancePlayers: vi.fn() }))
vi.mock('../../../services/datasetPlayers', () => api)

const answer = (fields) => ({
  players: [{ uid: 1 }],
  playerCount: 500,
  divisions: ['Serie A'],
  minMinutes: 1250,
  minOverall: 62,
  maxMinutes: 4000,
  maxOverall: 100,
  ...fields,
})
let scope
let filters
const dataset = shallowRef(null)
const asked = () => {
  const { signal: _signal, ...params } = api.fetchPerformancePlayers.mock.lastCall[1]
  return params
}
const settle = async (ms = 500) => {
  await vi.advanceTimersByTimeAsync(ms)
  await flushPromises()
}

beforeEach(async () => {
  vi.useFakeTimers()
  api.fetchPerformancePlayers.mockReset().mockResolvedValue(answer())
  dataset.value = { datasetId: 'save', revision: 0 }
  scope = effectScope()
  filters = scope.run(() => usePerformanceFilters(() => dataset.value))
  await settle()
})
afterEach(() => {
  scope.stop()
  vi.useRealTimers()
})

it('lets the server choose the minimums until the user sets one', async () => {
  expect(asked()).toEqual({ division: [], position: [] })
  expect([filters.sliderValue.value, filters.overallSliderValue.value]).toEqual([1250, 62])

  filters.selectedPositions.value = ['Attacker']
  api.fetchPerformancePlayers.mockResolvedValue(answer({ minMinutes: 900 }))
  await settle()
  expect(asked()).toEqual({ division: [], position: ['AMC', 'AMR', 'AML', 'ST'] })
  expect(filters.sliderValue.value).toBe(900)

  filters.setMinutes(300)
  filters.setMinutes(400)
  expect(filters.sliderValue.value).toBe(400)
  const calls = api.fetchPerformancePlayers.mock.calls.length
  await settle()
  expect(api.fetchPerformancePlayers).toHaveBeenCalledTimes(calls + 1)
  expect(asked()).toMatchObject({ minMinutes: 400, minOverall: 62 })
  expect(filters.sliderValue.value).toBe(400) // not the server's choice any more
})

it('starts afresh for another dataset, and asks again when the players changed', async () => {
  filters.setOverall(80)
  filters.selectedDivisions.value = ['Serie A']
  await settle()
  filters.reset()
  dataset.value = { datasetId: 'other', revision: 0 }
  await settle()
  expect(api.fetchPerformancePlayers.mock.lastCall[0]).toBe('other')
  expect(asked()).toEqual({ division: [], position: [] })
  const calls = api.fetchPerformancePlayers.mock.calls.length
  dataset.value = { datasetId: 'other', revision: 1 }
  await settle()
  expect(api.fetchPerformancePlayers).toHaveBeenCalledTimes(calls + 1)
})
