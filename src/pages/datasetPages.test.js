import { flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createRouter, createWebHistory } from 'vue-router'
import LeaguesPage from './LeaguesPage.vue'
import NationsPage from './NationsPage.vue'
import TeamsPage from './TeamsPage.vue'

vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => ({ dark: { isActive: false }, notify: vi.fn() }),
}))

const api = vi.hoisted(() => ({
  fetchTopTeams: vi.fn(async () => []),
  fetchNationsSummary: vi.fn(async () => []),
}))
vi.mock('../services/playerService', async (importOriginal) => ({
  ...(await importOriginal()),
  ...api,
}))

describe('pages that load a whole-dataset summary', () => {
  let fetchLeagues

  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    fetchLeagues = vi.fn(async () => ({ ok: true, json: async () => [] }))
    // The league tables are a small request of their own.
    const noTables = { ok: true, json: async () => ({ leagues: [] }) }
    vi.stubGlobal('fetch', async (url) =>
      url.startsWith('/api/league-tables/') ? noTables : fetchLeagues(url)
    )
  })

  // The summary of a save import is expensive: the mount handler adding ?datasetId= to the
  // URL must not make the page request it a second time.
  it.each([
    ['teams', TeamsPage, () => api.fetchTopTeams],
    ['nations', NationsPage, () => api.fetchNationsSummary],
    ['leagues', LeaguesPage, () => fetchLeagues],
  ])('loads %s once on mount and again only for another dataset', async (name, page, request) => {
    sessionStorage.getItem.mockImplementation((key) =>
      key === 'currentDatasetId' ? 'first' : null
    )
    const router = createRouter({
      history: createWebHistory(),
      routes: [{ path: `/${name}/:datasetId`, component: page }],
    })
    await router.push(`/${name}/first`)
    const wrapper = shallowMount(page, { global: { plugins: [router] } })
    await flushPromises()

    expect(router.currentRoute.value.query.datasetId).toBe('first')
    expect(request()).toHaveBeenCalledTimes(1)

    await router.push(`/${name}/first?datasetId=second`)
    await flushPromises()
    expect(request()).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
})
