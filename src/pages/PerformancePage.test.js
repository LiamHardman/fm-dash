import { flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { fetchDatasetSummary, fetchPerformancePlayers } from '../services/datasetPlayers'
import PerformancePage from './PerformancePage.vue'
import ExplorerView from './performance/components/ExplorerView.vue'
import SegmentedControl from './performance/components/SegmentedControl.vue'
import StatTableView from './performance/components/StatTableView.vue'

vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => ({ dark: { isActive: false }, notify: vi.fn() }),
}))

vi.mock('../services/datasetPlayers', () => ({
  fetchDatasetSummary: vi.fn(),
  fetchPerformancePlayers: vi.fn(),
}))

const listed = (name, position) => ({
  UID: name,
  name,
  club: 'PFK Montana',
  division: 'First League',
  shortPositions: [position],
  Overall: 70,
  performanceStatsNumeric: { Mins: 2000, 'Gls/90': 0.5 },
})

const mountPage = async () => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/performance/:datasetId', component: PerformancePage }],
  })
  await router.push('/performance/save')
  const wrapper = shallowMount(PerformancePage, {
    global: {
      plugins: [router],
      stubs: {
        'q-page': { template: '<div><slot /></div>' },
        PageHeader: { template: '<div><slot name="actions" /></div>' },
      },
    },
  })
  await flushPromises()
  return wrapper
}

describe('PerformancePage', () => {
  let saved

  beforeEach(() => {
    setActivePinia(createPinia())
    saved = {}
    vi.spyOn(localStorage, 'getItem').mockImplementation((key) => saved[key] ?? null)
    vi.spyOn(localStorage, 'setItem').mockImplementation((key, value) => {
      saved[key] = value
    })
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({ ok: true, json: async () => ({ club: 'PFK Montana' }) }))
    )
    fetchDatasetSummary.mockResolvedValue({ playerCount: 2, currencySymbol: '€' })
    fetchPerformancePlayers.mockReset().mockImplementation(async (_id, { position }) => ({
      ...{ playerCount: 2, divisions: ['First League'], currencySymbol: '€' },
      ...{ minOverall: 0, minMinutes: 0, maxOverall: 70, maxMinutes: 2000 },
      players: [listed('Striker', 'ST'), listed('Keeper', 'GK')].filter((player) =>
        position.includes(player.shortPositions[0])
      ),
    }))
  })

  it('opens on the attackers in the Explorer, with the managed club marked', async () => {
    const explorer = (await mountPage()).findComponent(ExplorerView)
    expect(explorer.props('players').map((p) => p.name)).toEqual(['Striker'])
    expect(explorer.props('ownClub')).toBe('PFK Montana')
  })

  it('says why there are no players, and nothing of an empty table', async () => {
    fetchPerformancePlayers.mockRejectedValue(new Error('HTTP 503'))
    const wrapper = await mountPage()
    expect(wrapper.vm.pageLoadingError).toContain('HTTP 503')
    expect(wrapper.findComponent(ExplorerView).exists()).toBe(false)
  })

  it('keeps the selected player when the view is switched, and remembers the view', async () => {
    const wrapper = await mountPage()
    const [striker] = wrapper.findComponent(ExplorerView).props('players')
    wrapper.findComponent(ExplorerView).vm.$emit('select', striker)
    wrapper.findComponent(SegmentedControl).vm.$emit('update:modelValue', 'table')
    await flushPromises()

    expect(wrapper.findComponent(ExplorerView).exists()).toBe(false)
    expect(wrapper.findComponent(StatTableView).props('selected')).toBe(striker)
    wrapper.unmount()

    expect((await mountPage()).findComponent(StatTableView).exists()).toBe(true)
  })
})
