import { flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { useSaveImportStore } from '../stores/saveImportStore'
import { useOverallTrends } from './useOverallTrends'

const api = vi.hoisted(() => ({ fetchOverallTrends: vi.fn() }))
vi.mock('../services/careerHistoryService', () => api)

beforeEach(() => {
  setActivePinia(createPinia())
  api.fetchOverallTrends.mockReset()
})

const use = (datasetId) => effectScope().run(() => useOverallTrends(() => datasetId.value))

it('loads the trends of a dataset with one request, and of the next one', async () => {
  const datasetId = ref('a')
  api.fetchOverallTrends.mockImplementation(async (id) => ({ end: id, players: {} }))
  const { trends, loading } = use(datasetId)
  expect(loading.value).toBe(true)
  await flushPromises()
  expect(loading.value).toBe(false)
  expect(trends.value.end).toBe('a')
  datasetId.value = 'b'
  await flushPromises()
  expect(trends.value.end).toBe('b')
  expect(api.fetchOverallTrends.mock.calls).toEqual([['a'], ['b']])
})

it('waits for the career history of a save that is importing', async () => {
  const store = useSaveImportStore()
  store.careerHistory.a = 'pending'
  api.fetchOverallTrends.mockResolvedValue({ end: '2048-06', players: { 1: [70] } })
  const { trends, loading } = use(ref('a'))
  await flushPromises()
  expect(api.fetchOverallTrends).not.toHaveBeenCalled()
  expect(loading.value).toBe(true)
  store.careerHistory.a = 'team'
  await flushPromises()
  expect(trends.value.players).toEqual({ 1: [70] })
  expect(loading.value).toBe(false)
})

it('has none without a career history, or after an error', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
  api.fetchOverallTrends.mockResolvedValueOnce(null).mockRejectedValueOnce(new Error('500'))
  for (const id of ['csv', 'broken']) {
    const { trends, loading } = use(ref(id))
    await flushPromises()
    expect(trends.value).toBeNull()
    expect(loading.value).toBe(false)
  }
})
