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
    // Every player is at this club, so the table leaves the Club column out.
    expect(table.props('excludeColumns')).toEqual(['club'])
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

  it('shows the season leaders as tiles', async () => {
    const leader = squad('Everton')
    leader.data.players[0].performanceStatsNumeric = { Mins: 900, 'Gls/90': 0.5, 'Av Rat': 7.1 }
    api.fetchTeamData.mockResolvedValue(leader)
    const wrapper = await mountPage()
    const tiles = wrapper.findAll('.leader-tile')
    expect(tiles.map((t) => t.find('.leader-tile__label').text())).toEqual([
      'Goals',
      'Average rating',
      'Minutes played',
    ])
    expect(tiles[0].find('.leader-tile__value').text()).toBe('5')
    expect(tiles[0].find('.leader-tile__player').text()).toBe('Everton One')
  })

  it('shortens long contract lists until asked for all of them', async () => {
    const long = squad('Everton')
    long.data.players = Array.from({ length: 7 }, (_, i) => ({
      ...long.data.players[0],
      uid: i + 1,
      name: `Player ${i + 1}`,
      contractDays: 10 + i,
    }))
    api.fetchTeamData.mockResolvedValue(long)
    const wrapper = await mountPage()
    const rows = () => wrapper.findAll('.contract-list li')
    expect(rows()).toHaveLength(5)
    await wrapper.find('.insight-more').trigger('click')
    expect(rows()).toHaveLength(7)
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

  it('lists loaned-out players apart from the squad', async () => {
    const loans = squad('Everton')
    loans.data.loaned_out = [
      {
        uid: 3,
        name: 'Loanee',
        age: '19',
        overall: 60,
        club: 'Leeds',
        parentClub: 'Everton',
        loanEnd: '2049-05-31',
        transferValueAmount: 9_000_000,
      },
    ]
    api.fetchTeamData.mockResolvedValue(loans)
    const wrapper = await mountPage()
    const table = () => wrapper.findComponent({ name: 'PlayerDataTable' })
    const names = () =>
      table()
        .props('players')
        .map((p) => p.name)
    expect(wrapper.vm.squadViews.map((view) => view.label)).toEqual([
      'All (2)',
      'First team (1)',
      'Youth & reserves (1)',
      'Out on loan (1)',
    ])
    expect(names()).toEqual(['Everton One', 'Everton Two'])
    expect(table().props('showLoanEnd')).toBe(false)

    wrapper.vm.squadFilter = 'loanedOut'
    await flushPromises()
    expect(names()).toEqual(['Loanee'])
    // The loan club is the point of this view, so it gets the Club column.
    expect(table().props('excludeColumns')).toEqual([])
    expect(table().props('showLoanEnd')).toBe(true)
    expect(wrapper.find('.team-value__amount').text()).toBe('£2.5M')
  })

  describe('the Progress column', () => {
    const withTrends = (response) => {
      fetch.mockImplementation(async (url) =>
        String(url).includes('/overall-trends')
          ? await response
          : { ok: true, status: 200, json: async () => managed }
      )
    }
    const found = (body) => ({ ok: true, status: 200, json: async () => body })
    const tableTrends = (wrapper) =>
      wrapper.findComponent({ name: 'PlayerDataTable' }).props('trends')

    it('gets the trends of the whole squad from one request', async () => {
      const trends = { end: '2048-06', players: { 1: [79, 80] } }
      withTrends(found(trends))
      const wrapper = await mountPage()
      expect(tableTrends(wrapper)).toEqual(trends)
      const requests = fetch.mock.calls.filter(([url]) => String(url).includes('career-history'))
      expect(requests).toHaveLength(1)
      // Nobody in this view has any.
      wrapper.vm.squadFilter = 'others'
      await flushPromises()
      expect(tableTrends(wrapper)).toBeNull()
    })

    it('keeps its place while they load, and goes when the save has none', async () => {
      let answer
      withTrends(
        new Promise((resolve) => {
          answer = resolve
        })
      )
      const wrapper = await mountPage()
      expect(tableTrends(wrapper)).toEqual({})
      answer({ ok: false, status: 404, json: async () => ({}) })
      await flushPromises()
      expect(tableTrends(wrapper)).toBeNull()
    })

    it('never shows for a CSV dataset', async () => {
      const csv = squad('Everton')
      for (const player of csv.data.players) player.saveCa = undefined
      api.fetchTeamData.mockResolvedValue(csv)
      withTrends(new Promise(() => {}))
      expect(tableTrends(await mountPage())).toBeNull()
    })
  })

  it('offers no loan view without loaned-out players', async () => {
    const wrapper = await mountPage()
    expect(wrapper.vm.squadViews.map((view) => view.value)).toEqual(['all', 'firstTeam', 'others'])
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
