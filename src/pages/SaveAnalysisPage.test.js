import { flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import SaveAnalysisScatter from '../components/SaveAnalysisScatter.vue'
import { fetchDatasetSummary, fetchSaveAnalysis } from '../services/datasetPlayers'
import SaveAnalysisPage from './SaveAnalysisPage.vue'

vi.mock('../services/datasetPlayers', () => ({
  fetchDatasetSummary: vi.fn(),
  fetchSaveAnalysis: vi.fn(),
}))

const row = (name) => ({ uid: name, name, shortPositions: ['ST'], bestRoleOverall: 'ST - Poacher' })
const charts = {
  ...{ total: 4, positions: ['GK', 'ST'], points: { ca: [] } },
  roles: [
    { role: 'ST - Poacher - In Possession', count: 3 },
    { role: '', count: 1 },
  ],
  overrated: [row('Over')],
  underrated: [row('Under')],
}
const table = { total: 4, rows: [row('Listed')] }
const passthrough = { template: '<div><slot /><slot name="actions" /></div>' }

let wrapper
const settle = async () => {
  await flushPromises()
  await vi.advanceTimersByTimeAsync(100)
  await flushPromises()
}
const lastAsked = (part) => fetchSaveAnalysis.mock.calls.findLast((call) => call[1] === part)[2]

beforeEach(async () => {
  vi.useFakeTimers()
  setActivePinia(createPinia())
  fetchDatasetSummary.mockResolvedValue({ playerCount: 9, saveCa: true })
  fetchSaveAnalysis
    .mockReset()
    .mockImplementation(async (_id, part) => (part === 'table' ? table : charts))
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/save_analysis/:datasetId', component: SaveAnalysisPage }],
  })
  await router.push('/save_analysis/save')
  wrapper = shallowMount(SaveAnalysisPage, {
    global: {
      plugins: [router],
      stubs: { 'q-page': passthrough, PageHeader: passthrough, SectionCard: passthrough },
    },
  })
  await settle()
})
afterEach(() => {
  wrapper.unmount()
  vi.useRealTimers()
})

it('shows what the server works out', () => {
  expect(fetchSaveAnalysis).toHaveBeenCalledTimes(2)
  expect(wrapper.findComponent(SaveAnalysisScatter).props('points')).toEqual(charts.points)
  expect(wrapper.vm.positionOptions).toEqual(['All', 'GK', 'ST'])
  expect(wrapper.vm.roleDistribution).toEqual([
    { role: 'ST - Poacher', count: 3, share: 75 },
    { role: 'Unknown', count: 1, share: 25 },
  ])
  expect(lastAsked('table')).toMatchObject({
    page: 1,
    rows: 20,
    sort: 'overall',
    direction: 'desc',
  })
})

it('asks again for other players, from the first page', async () => {
  wrapper.vm.pagination = { page: 3, rowsPerPage: 20, sortBy: 'ca', descending: false }
  await settle()
  expect(lastAsked('table')).toMatchObject({ page: 3, sort: 'ca', direction: 'asc' })
  expect(fetchSaveAnalysis).toHaveBeenCalledTimes(3) // the charts stay

  wrapper.vm.selectedPosition = 'GK'
  wrapper.vm.minOverall = 50
  await settle()
  expect(lastAsked('table')).toMatchObject({ page: 1, position: 'GK', minOverall: 50 })
  expect(lastAsked('charts')).toMatchObject({ position: 'GK', minOverall: 50, maxOverall: null })
})
