import { flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import PlayerFilterBar from '../components/filters/PlayerFilterBar.vue'
import StatFilterPanel from '../components/filters/StatFilterPanel.vue'
import PlayerDataTable from '../components/PlayerDataTable.vue'
import { fetchDatasetSummary, queryPlayers } from '../services/datasetPlayers'
import { usePlayerStore } from '../stores/playerStore'
import { useSavedSearchStore } from '../stores/savedSearchStore'
import { useUiStore } from '../stores/uiStore'
import { summaryOf } from '../testing/datasetSummary'
import { decodeSearchRecipe, encodeSearchRecipe } from '../utils/savedSearch'
import DatasetPage from './DatasetPage.vue'

vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => ({ dark: { isActive: false }, screen: { width: 1440 }, notify: vi.fn() }),
}))
// Vite defines it in the app.
vi.hoisted(() => {
  globalThis.__GA_TRACKING_ID__ = ''
})
vi.mock('../composables/useAnalytics', () => ({
  useAnalytics: () => new Proxy({}, { get: () => vi.fn() }),
}))

vi.mock('../services/datasetPlayers', () => ({
  fetchDatasetSummary: vi.fn(),
  queryPlayers: vi.fn(),
}))

const player = (name, fields) => ({
  uid: name,
  name,
  position: 'M (C)',
  shortPositions: ['MC'],
  club: 'Levski Sofia',
  division: 'First League',
  age: 26,
  Overall: 60,
  transfer_value: '£1M',
  transferValueAmount: 1000000,
  wageAmount: 1000,
  roleSpecificOveralls: [],
  ...fields,
})
const PLAYERS = [
  player('Regular'),
  player('Star', { Overall: 85, transferValueAmount: 90000000, wageAmount: 200000 }),
  player('Wonderkid', { Overall: 78, age: 19 }),
  player('Clubless', { club: '', transfer_value: '', transferValueAmount: 0, wageAmount: 0 }),
]

let wrapper
const table = () => wrapper.findComponent(PlayerDataTable)
// The server does the filtering (src/api/player_query_test.go): what the page asks of it.
const asked = () => queryPlayers.mock.lastCall[1]
const answer = (players) => ({
  ...{ players, total: players.length, browsable: PLAYERS.length },
  ...{ goalkeeperView: false, maxTotalStats: 500 },
})
const useDataset = (players) => fetchDatasetSummary.mockResolvedValue(summaryOf(players))
// The page waits a moment for more changes before it asks again.
const settle = async () => {
  await flushPromises()
  await vi.advanceTimersByTimeAsync(100)
  await flushPromises()
}

const mountPage = async (query = {}) => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/dataset/:datasetId', component: DatasetPage }],
  })
  await router.push({ path: '/dataset/save', query })
  wrapper = shallowMount(DatasetPage, {
    global: {
      plugins: [router],
      stubs: {
        'q-page': { template: '<div><slot /></div>' },
        'q-slide-transition': { template: '<div><slot /></div>' },
        PlayerFilterBar: false,
        FilterPill: {
          name: 'FilterPill',
          props: ['label', 'summary'],
          template: '<div><slot :close="() => {}" /></div>',
        },
      },
    },
  })
  await flushPromises()
}
const bar = () => wrapper.findComponent(PlayerFilterBar)
const panel = () => wrapper.findComponent(StatFilterPanel)
const clear = () => bar().vm.$emit('clear')
const active = () => Object.keys(wrapper.vm.activeFilters)
const chips = () => wrapper.findAll('.filter-chip > span').map((chip) => chip.text())

describe('DatasetPage filters', () => {
  afterEach(() => {
    wrapper.unmount()
    vi.useRealTimers()
  })
  beforeEach(() => {
    vi.useFakeTimers()
    queryPlayers.mockReset().mockResolvedValue(answer(PLAYERS))
    useDataset(PLAYERS)
    setActivePinia(createPinia())
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({ ok: false, status: 404, json: async () => ({}) }))
    )
    const store = usePlayerStore()
    store.allAvailableRoles = ['MC - Playmaker']
    const saved = useSavedSearchStore()
    saved.loaded = true
  })

  it('shows what the server gives, and counts no filters on a page that has just opened', async () => {
    await mountPage()
    expect(queryPlayers).toHaveBeenCalledTimes(1)
    expect(queryPlayers.mock.lastCall[0]).toBe('save')
    expect(asked()).toMatchObject({
      ...{ filters: {}, role: '', without: null },
      sort: { field: 'Overall', direction: 'desc' },
    })
    expect(table().props('players')).toEqual(PLAYERS)
    expect(table().props('served')).toMatchObject({ total: 4, maxTotalStats: 500 })
    expect(active()).toEqual([])
    expect(panel().exists()).toBe(false)
  })

  it.each([
    ['first-team-ready', { ageRange: { min: 23, max: 30 }, minOverall: 75 }],
    ['wonderkids', { ageRange: { min: 15, max: 21 }, minOverall: 75 }],
    ['affordable-target', { transferValueRangeLocal: { min: 0, max: 22500000, userSet: true } }],
    ['free-agents', { freeAgentsOnly: true }],
  ])('applies the %s preset, and clears it again', async (preset, filters) => {
    await mountPage()
    bar().vm.$emit('preset', preset)
    await settle()
    expect(asked().filters).toEqual(filters)
    expect(active()).not.toEqual([])

    clear()
    await settle()
    expect(asked().filters).toEqual({})
    expect(active()).toEqual([])
  })

  it('sorts all players, not only those it has', async () => {
    await mountPage()
    table().vm.$emit('update:sort', { key: 'age', direction: 'asc' })
    await settle()
    expect(asked().sort).toEqual({ field: 'age', direction: 'asc' })
  })

  it('leaves out the club the user manages, and asks again when the ratings change', async () => {
    const team = { club: 'Levski Sofia', division: 'First League' }
    fetch.mockResolvedValue({ ok: true, json: async () => team })
    await mountPage()
    expect(asked().without).toEqual(team)
    usePlayerStore().revision++
    await settle()
    expect(queryPlayers).toHaveBeenCalledTimes(2)
  })

  describe('with the budgets of the managed club', () => {
    const team = { club: 'Levski Sofia', division: 'First League' }
    const manage = (budgets) =>
      fetch.mockResolvedValue({ ok: true, json: async () => ({ ...team, ...budgets }) })
    const limits = {
      transferValueRangeLocal: { min: 0, max: 8819827, userSet: true },
      maxSalary: 1019748,
    }
    beforeEach(() => manage({ transferBudget: 8819827, spareWages: 1019748 }))

    it('opens with them as the limits, which can be cleared', async () => {
      await mountPage()
      expect(queryPlayers).toHaveBeenCalledTimes(1)
      expect(asked().filters).toEqual(limits)
      const summaries = wrapper
        .findAllComponents({ name: 'FilterPill' })
        .map((p) => p.props('summary'))
      expect(summaries).toEqual(expect.arrayContaining(['up to £8.8M', 'up to £1M']))
      clear()
      await settle()
      expect(asked().filters).toEqual({})
    })

    it('sets no limit for a budget that is spent', async () => {
      manage({ transferBudget: -5000, spareWages: 1019748 })
      await mountPage()
      expect(asked().filters).toEqual({ maxSalary: 1019748 })
    })

    it('leaves a shared search and a searched name without them', async () => {
      await mountPage({ recipe: encodeSearchRecipe({ minOverall: 80 }) })
      expect(asked().filters).toEqual({ minOverall: 80 })
      wrapper.unmount()
      await mountPage({ search: 'Star' })
      expect(asked().filters).toEqual({ name: 'Star' })
    })

    it('drops them for a name searched later, but not limits the user set', async () => {
      await mountPage()
      await wrapper.vm.router.push({ path: '/dataset/save', query: { search: 'Star' } })
      await settle()
      expect(asked().filters).toEqual({ name: 'Star' })

      bar().vm.$emit('update', { name: '', maxSalary: 5000 })
      await wrapper.vm.router.push({ path: '/dataset/save', query: { search: 'Regular' } })
      await settle()
      expect(asked().filters).toEqual({ name: 'Regular', maxSalary: 5000 })
    })

    it('takes those of the next Dataset, unless the user has set filters', async () => {
      await mountPage()
      manage({ transferBudget: 500, spareWages: 0 })
      await wrapper.vm.router.push('/dataset/next')
      await settle()
      const next = { transferValueRangeLocal: { min: 0, max: 500, userSet: true } }
      expect(asked().filters).toEqual(next)

      bar().vm.$emit('update', { minOverall: 70 })
      await wrapper.vm.router.push('/dataset/save')
      await settle()
      expect(asked().filters).toEqual({ ...next, minOverall: 70 })
    })
  })

  it('offers another try when the players cannot be loaded', async () => {
    queryPlayers.mockRejectedValueOnce(new Error('HTTP 503'))
    await mountPage()
    expect(wrapper.vm.matchesError).toBe('HTTP 503')
    expect(table().exists()).toBe(false)
    wrapper.vm.reload()
    await settle()
    expect(table().props('players')).toEqual(PLAYERS)
  })

  it('goes by PA for the wonderkid preset where the Dataset has it', async () => {
    useDataset([
      player('Raw', { age: 17, Overall: 55, ca: 90, pa: 170 }),
      player('Capped', { age: 19, Overall: 80, ca: 140, pa: 145 }),
      player('Older', { age: 24, Overall: 80, ca: 140, pa: 170 }),
    ])
    await mountPage()
    bar().vm.$emit('preset', 'wonderkids')
    await settle()
    expect(asked().filters).toMatchObject({ minPA: 150 })
    expect(asked().filters).not.toHaveProperty('minOverall')
  })

  it('offers no contract filter without contracts in the Dataset', async () => {
    await mountPage()
    expect(bar().props('contractsAvailable')).toBe(false)
  })

  it('filters by the time left on the contract', async () => {
    useDataset([player('Leaving', { contractEnd: '2050-06-30', contractDays: 120 })])
    const contractMonths = { min: 0, max: 6 }
    await mountPage({ recipe: encodeSearchRecipe({ contractMonths }) })
    expect(bar().props('contractsAvailable')).toBe(true)
    expect(asked().filters).toEqual({ contractMonths })

    bar().vm.$emit('update', { contractMonths: { min: 0, max: 0 } })
    await settle()
    expect(asked().filters).toEqual({})
  })

  it('opens a shared search', async () => {
    await mountPage({ recipe: encodeSearchRecipe({ minOverall: 80 }) })
    expect(queryPlayers).toHaveBeenCalledTimes(1)
    expect(asked().filters).toEqual({ minOverall: 80 })
  })

  it('filters by CA and PA although Settings hides both, and clears them again', async () => {
    useDataset([
      player('Low', { ca: 100, saveCa: 100, pa: 170 }),
      player('Capped', { ca: 140, saveCa: 140, pa: 145 }),
      player('Both', { ca: 130, saveCa: 130, pa: 165 }),
    ])
    await mountPage({ recipe: encodeSearchRecipe({ minCA: 120, minPA: 160 }) })
    expect(asked().filters).toEqual({ minCA: 120, minPA: 160 })
    expect(chips()).toEqual(['Current ability ≥ 120', 'Potential ability ≥ 160'])
    expect(wrapper.findComponent(PlayerDataTable).props('statColumns')).toMatchObject([
      { name: 'CA', label: 'CA' },
      { name: 'PA', label: 'PA' },
    ])

    panel().vm.$emit('reset')
    await settle()
    expect(asked().filters).toEqual({})
    expect(active()).toEqual([])
  })

  it('opens a saved search, also one from before unset filters were left out', async () => {
    const filters = {
      position: '',
      club: '',
      ageRange: { min: 15, max: 21 },
      nationality: [],
    }
    useSavedSearchStore().document = {
      version: 1,
      searches: [{ id: 'young', name: 'Young', filters }],
    }
    await mountPage({ savedSearchId: 'young' })
    expect(asked().filters).toEqual({ ageRange: { min: 15, max: 21 } })
  })

  it('shares only what the user set, not the limits of this Dataset', async () => {
    const writeText = vi.fn()
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } })
    await mountPage()
    bar().vm.$emit('preset', 'wonderkids')
    await flushPromises()
    await wrapper.vm.shareCurrentSearch()
    const recipe = new URL(writeText.mock.calls[0][0]).searchParams.get('recipe')
    expect(decodeSearchRecipe(recipe)).toEqual({ ageRange: { min: 15, max: 21 }, minOverall: 75 })
    vi.unstubAllGlobals()
  })

  it('clears every stat, the pace rating included', async () => {
    useDataset([player('Quick', { pac: 90 }), player('Slow', { pac: 40 })])
    await mountPage()
    bar().vm.$emit('toggle-stats')
    await flushPromises()
    panel().vm.$emit('set', 'minPAC', 80)
    await settle()
    expect(asked().filters).toEqual({ minPAC: 80 })
    expect(chips()).toEqual(['Pace rating ≥ 80'])

    clear()
    await settle()
    expect(asked().filters).toEqual({})
    expect(panel().exists()).toBe(false)
  })

  it('shows the stats panel while stats are filtered by, and closes it with the last', async () => {
    await mountPage()
    bar().vm.$emit('preset', 'free-agents')
    await flushPromises()
    expect(panel().exists()).toBe(false)

    bar().vm.$emit('preset', 'first-team-ready')
    await flushPromises()
    expect(panel().exists()).toBe(true)
    await wrapper.find('.filter-chip button').trigger('click')
    expect(active()).toEqual(['ageRange'])
    expect(panel().exists()).toBe(false)
  })

  it('filters by match stats, and ignores those the Dataset does not have', async () => {
    useDataset([
      player('Scorer', { performanceStatsNumeric: { 'Gls/90': 0.8 } }),
      player('Unused', { performanceStatsNumeric: {} }),
    ])
    await mountPage({ recipe: encodeSearchRecipe({ 'minStat:Gls/90': 0.5, 'minStat:Sv %': 70 }) })
    expect(asked().filters).toEqual({ 'minStat:Gls/90': 0.5 })
    expect(chips()).toEqual(['Goals per 90 ≥ 0.5', 'Saves % ≥ 70 (not in this Dataset)'])
    expect(
      wrapper
        .findComponent(PlayerDataTable)
        .props('statColumns')
        .map(({ name }) => name)
    ).toEqual(['stat:Gls/90'])
  })

  it('filters by hidden attributes only while Settings shows them', async () => {
    useDataset([
      player('Steady', { hiddenAttributes: { Consistency: 18 } }),
      player('Erratic', { hiddenAttributes: { Consistency: 5 } }),
    ])
    const uiStore = useUiStore()
    uiStore.showHiddenAttributes = false
    await mountPage({ recipe: encodeSearchRecipe({ minHiddenConsistency: 15 }) })
    const columns = () => wrapper.findComponent(PlayerDataTable).props('statColumns')
    const groups = () => wrapper.vm.statGroups.map(({ name }) => name)
    expect(asked().filters).toEqual({})
    expect(chips()).toEqual(['Consistency ≥ 15 (off in Settings)'])
    expect(columns()).toEqual([])
    expect(groups()).not.toContain('Hidden')

    uiStore.showHiddenAttributes = true
    await settle()
    expect(asked().filters).toEqual({ minHiddenConsistency: 15 })
    expect(chips()).toEqual(['Consistency ≥ 15'])
    expect(columns()).toMatchObject([{ name: 'hidden:Consistency' }])
    expect(groups()).toContain('Hidden')
  })

  it('survives a shared search with values of the wrong kind', async () => {
    await mountPage({
      recipe: encodeSearchRecipe({
        name: 5,
        position: [7],
        ageRange: 'x',
        minOverall: '80',
        junk: 1,
      }),
    })
    expect(asked().filters).toEqual({})
    expect(active()).toEqual([])
  })
})
