import { flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createRouter, createWebHistory } from 'vue-router'
import { useUiStore } from '../stores/uiStore'
import MyTeamPage from './MyTeamPage.vue'

vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => ({ dark: { isActive: false }, notify: vi.fn() }),
}))

const api = vi.hoisted(() => ({ fetchTeamData: vi.fn() }))
vi.mock('../services/playerService', async (importOriginal) => ({
  ...(await importOriginal()),
  ...api,
}))

const squad = (club) => ({
  data: {
    currency_symbol: '£',
    division: 'Premier League',
    ratings: { bestOverall: 78, attRating: 85, midRating: 70, defRating: 55 },
    players: [
      {
        uid: 1,
        name: `${club} One`,
        age: '20',
        overall: 80,
        transferValueAmount: 2_000_000,
        saveCa: 120,
        pa: 150,
        contractEnd: '2048-06-30',
        contractDays: 13,
        teamSlot: 1,
      },
      {
        uid: 2,
        name: `${club} Two`,
        age: '30',
        overall: 70,
        transferValueAmount: 500_000,
        saveCa: 110,
        pa: 110,
        contractEnd: '2051-06-30',
        contractDays: 1107,
        teamSlot: 3,
      },
    ],
  },
})

describe('MyTeamPage', () => {
  let managed

  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    managed = { club: 'Everton', division: 'Premier League' }
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        managed
          ? { ok: true, status: 200, json: async () => managed }
          : { ok: false, status: 404, json: async () => ({}) }
      )
    )
    api.fetchTeamData.mockImplementation(async (_id, _type, club) => squad(club))
  })

  async function mountPage(datasetId = 'ds1') {
    const router = createRouter({
      history: createWebHistory(),
      routes: [{ path: '/:any(.*)*', component: MyTeamPage }],
    })
    const wrapper = shallowMount(MyTeamPage, {
      props: { datasetId },
      global: {
        plugins: [router],
        renderStubDefaultSlot: true,
      },
    })
    await flushPromises()
    return wrapper
  }

  it('shows the managed club, its value, ratings with stars, and its squad', async () => {
    const wrapper = await mountPage()
    // The division tells clubs that share a name apart.
    expect(api.fetchTeamData).toHaveBeenCalledWith('ds1', 'team', 'Everton', 'Premier League')
    expect(wrapper.find('.team-name').text()).toBe('Everton')
    expect(wrapper.find('.team-division').text()).toBe('Premier League')
    expect(wrapper.find('.team-value__amount').text()).toBe('£2.5M')
    expect(wrapper.findAll('.team-rating__value').map((n) => n.text())).toEqual([
      '85',
      '70',
      '55',
      '78',
    ])
    expect(wrapper.findAllComponents({ name: 'StarRating' }).map((s) => s.props('stars'))).toEqual([
      5, 3, 1, 4,
    ])
    const table = wrapper.findComponent({ name: 'PlayerDataTable' })
    // Normalised: the table sorts and displays `Overall`, the API sends `overall`.
    expect(table.props('players').map((p) => p.Overall)).toEqual([80, 70])
  })

  it('asks for a club when none is set, without requesting a squad', async () => {
    managed = null
    const wrapper = await mountPage()
    expect(wrapper.findComponent({ name: 'EmptyState' }).props('title')).toBe(
      'Which club do you manage?'
    )
    expect(api.fetchTeamData).not.toHaveBeenCalled()
  })

  it('offers a way out when the club has no players in the dataset', async () => {
    api.fetchTeamData.mockRejectedValue(new Error('HTTP 404: Not Found'))
    const wrapper = await mountPage()
    expect(wrapper.findComponent({ name: 'EmptyState' }).props('description')).toContain('Everton')
  })

  it('only reveals potential when the PA setting is on', async () => {
    const wrapper = await mountPage()
    expect(wrapper.html()).not.toContain('PA 150')
    useUiStore().setPADisplay(true)
    await flushPromises()
    expect(wrapper.html()).toContain('PA 150')
  })

  it('lists contracts ending within 12 months', async () => {
    const wrapper = await mountPage()
    const list = wrapper.find('.contract-list')
    expect(list.text()).toContain('Everton One')
    expect(list.text()).toContain('13 days left')
    expect(list.text()).not.toContain('Everton Two')
  })

  it('splits the squad table into first team and the rest', async () => {
    const wrapper = await mountPage()
    const shown = () =>
      wrapper
        .findComponent({ name: 'PlayerDataTable' })
        .props('players')
        .map((p) => p.name)
    expect(shown()).toEqual(['Everton One', 'Everton Two'])
    wrapper.vm.squadFilter = 'firstTeam'
    await flushPromises()
    expect(shown()).toEqual(['Everton One'])
    wrapper.vm.squadFilter = 'others'
    await flushPromises()
    expect(shown()).toEqual(['Everton Two'])
  })

  it('shows Matchday for the whole squad in place of the overview', async () => {
    const wrapper = await mountPage()
    expect(wrapper.findComponent({ name: 'MatchdayPanel' }).exists()).toBe(false)
    wrapper.vm.view = 'matchday'
    await flushPromises()
    expect(wrapper.findComponent({ name: 'MatchdayPanel' }).props('players')).toHaveLength(2)
    expect(wrapper.findComponent({ name: 'PlayerDataTable' }).exists()).toBe(false)
  })

  it('ignores a slow response for the dataset that was left', async () => {
    let finishFirst
    api.fetchTeamData.mockImplementation((id) =>
      id === 'ds1'
        ? new Promise((resolve) => {
            finishFirst = () => resolve(squad('Old'))
          })
        : Promise.resolve(squad('New'))
    )
    const wrapper = await mountPage('ds1')
    await wrapper.setProps({ datasetId: 'ds2' })
    await flushPromises()
    finishFirst()
    await flushPromises()
    const table = wrapper.findComponent({ name: 'PlayerDataTable' })
    expect(table.props('players')[0].name).toBe('New One')
  })
})
