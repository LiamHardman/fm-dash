import { flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import PlayerFilters from '../components/filters/PlayerFilters.vue'
import PlayerDataTable from '../components/PlayerDataTable.vue'
import { usePlayerStore } from '../stores/playerStore'
import { useSavedSearchStore } from '../stores/savedSearchStore'
import { decodeSearchRecipe, encodeSearchRecipe } from '../utils/savedSearch'
import DatasetPage from './DatasetPage.vue'

vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => ({ dark: { isActive: false }, notify: vi.fn() }),
}))
// Vite defines it in the app.
vi.hoisted(() => {
  globalThis.__GA_TRACKING_ID__ = ''
})
vi.mock('../composables/useAnalytics', () => ({
  useAnalytics: () => new Proxy({}, { get: () => vi.fn() }),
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
const shown = () =>
  wrapper
    .findComponent(PlayerDataTable)
    .props('players')
    .map(({ name }) => name)
const ALL = PLAYERS.map(({ name }) => name)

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
        PlayerFilters: false,
      },
    },
  })
  await flushPromises()
}
const filters = () => wrapper.findComponent(PlayerFilters).vm

describe('DatasetPage filters', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({ ok: false, status: 404, json: async () => ({}) }))
    )
    const store = usePlayerStore()
    store.currentDatasetId = 'save'
    store.allPlayers = PLAYERS
    store.allAvailableRoles = ['MC - Playmaker']
    const saved = useSavedSearchStore()
    saved.loaded = true
  })

  it('counts no filters on a page that has just opened', async () => {
    await mountPage()
    expect(shown()).toEqual(ALL)
    expect(wrapper.vm.activeFilterCount).toBe(0)
    expect(filters().hasActiveFilters).toBe(false)
  })

  it.each([
    ['first-team-ready', ['Star']],
    ['high-potential-wonderkid', ['Wonderkid']],
    ['affordable-target', ['Regular', 'Wonderkid']],
    ['free-agent-depth', ['Clubless']],
  ])('applies the %s preset, and clears it again', async (preset, expected) => {
    await mountPage()
    await wrapper.vm.applyStarterPreset(preset)
    await flushPromises()
    expect(shown()).toEqual(expected)
    expect(wrapper.vm.activeFilterCount).toBeGreaterThan(0)
    expect(filters().hasActiveFilters).toBe(true)

    filters().clearAllFilters()
    await flushPromises()
    expect(shown()).toEqual(ALL)
    expect(wrapper.vm.activeFilterCount).toBe(0)
  })

  it.each([
    ['starter', (vm) => vm.applyStarterPreset('high-potential-wonderkid')],
    ['picker', () => filters().applyPresetFilter('wonderkids')],
  ])('goes by PA for the %s wonderkid preset where the Dataset has it', async (_name, apply) => {
    usePlayerStore().allPlayers = [
      player('Raw', { age: 17, Overall: 55, ca: 90, pa: 170 }),
      player('Capped', { age: 19, Overall: 80, ca: 140, pa: 145 }),
      player('Older', { age: 24, Overall: 80, ca: 140, pa: 170 }),
    ]
    await mountPage()
    await apply(wrapper.vm)
    await flushPromises()
    expect(shown()).toEqual(['Raw'])
  })

  it('lists free agents for the Free Transfers preset', async () => {
    await mountPage()
    filters().applyPresetFilter('free-transfers')
    await flushPromises()
    expect(shown()).toEqual(['Clubless'])
  })

  it('opens a shared search', async () => {
    await mountPage({ recipe: encodeSearchRecipe({ minOverall: 80 }) })
    expect(shown()).toEqual(['Star'])
  })

  it('filters by CA and PA although Settings hides both, and clears them again', async () => {
    usePlayerStore().allPlayers = [
      player('Low', { ca: 100, saveCa: 100, pa: 170 }),
      player('Capped', { ca: 140, saveCa: 140, pa: 145 }),
      player('Both', { ca: 130, saveCa: 130, pa: 165 }),
    ]
    await mountPage({ recipe: encodeSearchRecipe({ minCA: 120, minPA: 160 }) })
    expect(shown()).toEqual(['Both'])
    expect(wrapper.vm.activeFilterCount).toBe(2)
    expect(filters().hasActiveStatFilters).toBe(true)
    expect(filters().$props).toMatchObject({ paAvailable: true, caLabel: 'CA' })

    filters().resetMinimumStats()
    filters().applyMinimumStats()
    await flushPromises()
    expect(shown()).toHaveLength(3)
    expect(wrapper.vm.activeFilterCount).toBe(0)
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
    expect(shown()).toEqual(['Wonderkid'])
  })

  it('shares only what the user set, not the limits of this Dataset', async () => {
    const writeText = vi.fn()
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } })
    await mountPage()
    await wrapper.vm.applyStarterPreset('high-potential-wonderkid')
    await flushPromises()
    await wrapper.vm.shareCurrentSearch()
    const recipe = new URL(writeText.mock.calls[0][0]).searchParams.get('recipe')
    expect(decodeSearchRecipe(recipe)).toEqual({ ageRange: { min: 15, max: 21 }, minOverall: 75 })
    vi.unstubAllGlobals()
  })
})
