import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createRouter, createWebHistory } from 'vue-router'
import LeaguesPage from './LeaguesPage.vue'
import NationsPage from './NationsPage.vue'
import TeamViewPage from './TeamViewPage.vue'

vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => ({ dark: { isActive: false }, notify: vi.fn() }),
}))

const api = vi.hoisted(() => ({
  fetchNationsSummary: vi.fn(),
  fetchNationTopPlayers: vi.fn(),
  fetchTeamData: vi.fn(),
}))
vi.mock('../services/playerService', async (importOriginal) => ({
  ...(await importOriginal()),
  ...api,
}))

const passthrough = { template: '<div><slot /></div>' }

async function mountPage(page, path) {
  const router = createRouter({
    history: createWebHistory(),
    routes: [{ path: '/:any(.*)*', component: page }],
  })
  await router.push(path)
  const wrapper = mount(page, {
    global: {
      plugins: [router],
      stubs: {
        QPage: passthrough,
        SectionCard: {
          props: ['title'],
          template: '<section><h3>{{ title }}</h3><slot /></section>',
        },
        GradientBackground: passthrough,
        QBanner: { template: '<p class="banner"><slot /></p>' },
        PageHeader: true,
        PitchDisplay: true,
        PlayerDataTable: true,
        PlayerCards: true,
        PlayerDetailDialog: true,
        TeamLogo: true,
        EmptyState: { props: ['title'], template: '<p class="empty">{{ title }}</p>' },
      },
    },
  })
  await flushPromises()
  return { wrapper, router }
}

const POSITIONS = ['GK', 'DR', 'DL', 'DC', 'DC', 'DM', 'MR', 'ML', 'MC', 'MC', 'AMC', 'ST', 'ST']

// A squad that covers every line, each player rated `rating` and a little less per place.
const nationSquad = (nation, rating) =>
  POSITIONS.map((position, i) => ({
    uid: i + 1,
    name: `${nation} ${position} ${i}`,
    Overall: rating - i,
    shortPositions: [position],
    roleSpecificOveralls: [{ roleName: `${position} - Role`, score: rating - i }],
    nationalityIso: nation.slice(0, 2),
  }))

beforeEach(() => {
  vi.clearAllMocks()
  setActivePinia(createPinia())
  sessionStorage.getItem.mockImplementation(() => null)
})

describe('NationsPage', () => {
  beforeEach(() => {
    api.fetchNationsSummary.mockResolvedValue([
      { name: 'France', nationalityIso: 'FR', playerCount: 40, bestFormationOverall: 86 },
      { name: 'Brazil', nationalityIso: 'BR', playerCount: 60, bestFormationOverall: 88 },
    ])
    api.fetchNationTopPlayers.mockImplementation(async (_id, nation) => ({
      data: {
        currency_symbol: '€',
        players: nationSquad(nation, nation === 'France' ? 90 : 80),
      },
    }))
  })

  const pitchPlayers = (wrapper) =>
    Object.values(wrapper.findComponent({ name: 'PitchDisplay' }).props('players')).map(
      (p) => p?.name
    )

  it('lists the nations, best first', async () => {
    const { wrapper } = await mountPage(NationsPage, '/nations/ds?datasetId=ds')
    const text = wrapper.text()
    expect(text.indexOf('Brazil')).toBeGreaterThan(-1)
    expect(text.indexOf('Brazil')).toBeLessThan(text.indexOf('France'))
  })

  it('picks the best formation and XI of a nation', async () => {
    const { wrapper } = await mountPage(NationsPage, '/nations/ds?datasetId=ds&nation=France')
    expect(api.fetchNationTopPlayers).toHaveBeenCalledWith('ds', 'France', 35)

    const starters = pitchPlayers(wrapper)
    expect(starters).toHaveLength(11)
    expect(new Set(starters).size).toBe(11)
    expect(starters).toContain('France GK 0')
    expect(wrapper.find('.overall-score').text()).toMatchInlineSnapshot(`"85"`)
    expect(wrapper.findAll('.metric-value').map((m) => m.text())).toMatchInlineSnapshot(`
      [
        "82",
        "82",
        "88",
      ]
    `)
    expect(wrapper.find('.banner').text()).toContain('Best XI & Depth calculated')
  })

  it('replaces the XI when another nation has the same best formation', async () => {
    const { wrapper, router } = await mountPage(
      NationsPage,
      '/nations/ds?datasetId=ds&nation=France'
    )
    await router.push('/nations/ds?datasetId=ds&nation=Brazil')
    await flushPromises()

    expect(wrapper.find('.nation-name-hero').text()).toBe('Brazil')
    expect(pitchPlayers(wrapper).every((name) => name.startsWith('Brazil'))).toBe(true)
  })

  it('says so when a nation has no players or cannot be loaded', async () => {
    api.fetchNationTopPlayers.mockResolvedValueOnce({ data: { players: [] } })
    const empty = await mountPage(NationsPage, '/nations/ds?datasetId=ds&nation=Tuvalu')
    expect(empty.wrapper.text()).toContain('No Players Found')

    api.fetchNationTopPlayers.mockRejectedValueOnce(new Error('HTTP 503'))
    const failed = await mountPage(NationsPage, '/nations/ds?datasetId=ds&nation=France')
    expect(failed.wrapper.find('.banner').text()).toContain('HTTP 503')
  })

  it('moves players that are dragged on the pitch', async () => {
    const { wrapper } = await mountPage(NationsPage, '/nations/ds?datasetId=ds&nation=France')
    const pitch = wrapper.findComponent({ name: 'PitchDisplay' })
    const slots = pitch.props('formation').flatMap((row) => row.positions)
    const [from, to] = [slots.at(-1), slots[0]]
    const before = pitch.props('players')
    pitch.vm.$emit('player-moved', {
      player: before[from.id],
      fromSlotId: from.id,
      toSlotId: to.id,
      toSlotRole: to.role,
    })
    await flushPromises()

    const after = pitch.props('players')
    expect(after[to.id].name).toBe(before[from.id].name)
    expect(after[from.id].name).toBe(before[to.id].name)
    expect(after[to.id].exactPositionMatch).toBe(false)
  })
})

describe('TeamViewPage', () => {
  // The page waits a moment before it loads, in case the user is still choosing.
  const settle = async () => {
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()
  }
  const pitchPlayers = (wrapper) =>
    Object.values(wrapper.findComponent({ name: 'PitchDisplay' }).props('players')).map(
      (player) => player.name
    )

  beforeEach(() => {
    vi.useFakeTimers()
    api.fetchTeamData.mockImplementation(async (datasetId, _type, team) => ({
      data: { players: nationSquad(`${team}-${datasetId}`, 80) },
    }))
  })
  afterEach(() => vi.useRealTimers())

  it('shows the XI of the team and dataset in the URL', async () => {
    const { wrapper, router } = await mountPage(TeamViewPage, '/team-view?datasetId=ds&team=Roma')
    await settle()
    expect(pitchPlayers(wrapper)).toHaveLength(11)
    expect(pitchPlayers(wrapper).every((name) => name.startsWith('Roma-ds '))).toBe(true)

    await router.push('/team-view?datasetId=ds&team=Lazio')
    await settle()
    expect(pitchPlayers(wrapper).every((name) => name.startsWith('Lazio-ds '))).toBe(true)

    await router.push('/team-view?datasetId=other&team=Milan')
    await settle()
    expect(pitchPlayers(wrapper).every((name) => name.startsWith('Milan-other '))).toBe(true)
  })

  it('shows real player cards for the standout players, with their real figures', async () => {
    const { wrapper } = await mountPage(TeamViewPage, '/team-view?datasetId=ds&team=Roma')
    await settle()
    const cards = wrapper.findAllComponents({ name: 'PlayerCards' }).map((c) => c.props())
    expect(cards.map((c) => c.edition)).toEqual(['icon', 'hero', 'motm'])
    expect(cards[0].player).toMatchObject({ name: 'Roma-ds GK 0', Overall: 90 })
    expect(wrapper.find('.standout__value').text()).toBe('80')
  })

  it('undoes moves on the pitch, and leaves the club out of the squad table', async () => {
    const { wrapper } = await mountPage(TeamViewPage, '/team-view?datasetId=ds&team=Roma')
    await settle()
    wrapper.vm.view = 'lineup'
    await flushPromises()
    const pitch = wrapper.findComponent({ name: 'PitchDisplay' })
    const slots = pitch.props('formation').flatMap((row) => row.positions)
    const before = pitch.props('players')
    pitch.vm.$emit('player-moved', {
      player: before[slots.at(-1).id],
      fromSlotId: slots.at(-1).id,
      toSlotId: slots[0].id,
      toSlotRole: slots[0].role,
    })
    await flushPromises()
    expect(wrapper.vm.lineupMoved).toBe(true)
    wrapper.vm.resetLineup()
    await flushPromises()
    expect(wrapper.vm.lineupMoved).toBe(false)
    expect(pitch.props('players')).toEqual(before)

    wrapper.vm.view = 'squad'
    await flushPromises()
    const table = wrapper.findComponent({ name: 'PlayerDataTable' })
    expect(table.props('excludeColumns')).toEqual(['club'])
    expect(table.props('players')).toHaveLength(13)
  })

  it('steps through the squad, best first, while the table is not shown', async () => {
    const { wrapper } = await mountPage(TeamViewPage, '/team-view?datasetId=ds&team=Roma')
    await settle()
    wrapper.vm.handlePlayerSelectedFromTeam(wrapper.vm.teamPlayers[0])
    wrapper.vm.openBeside(-1)
    expect(wrapper.vm.playerForDetailView.uid).toBe(1)
    wrapper.vm.openBeside(1)
    expect(wrapper.vm.playerForDetailView.uid).toBe(2)
  })

  it('says why there are no players when a team cannot be loaded', async () => {
    api.fetchTeamData.mockRejectedValueOnce(new Error('HTTP 503'))
    const { wrapper } = await mountPage(TeamViewPage, '/team-view?datasetId=ds&team=Roma')
    await settle()
    expect(wrapper.find('.empty').text()).toBe('No Players Found')
    expect(wrapper.vm.calculationMessage).toContain('HTTP 503')
  })

  it('looks for a signing in a thin position on the Scouting page', async () => {
    const { wrapper, router } = await mountPage(TeamViewPage, '/team-view?datasetId=ds&team=Roma')
    await settle()
    wrapper.vm.openRecommendSigning({ role: 'D (L)' })
    await flushPromises()
    expect(router.currentRoute.value).toMatchObject({
      path: '/scouting/ds',
      query: { position: 'DL', team: 'Roma' },
    })
  })
})

describe('LeaguesPage', () => {
  const player = (uid, position, rating, extra = {}) => ({
    uid,
    name: `P${uid}`,
    position,
    division: 'Serie A',
    Overall: 70,
    pac: 70,
    dri: 70,
    sho: 70,
    def: 70,
    pas: 70,
    phy: 70,
    performanceStatsNumeric: { 'Av Rat': rating, Apps: 20 },
    ...extra,
  })
  const leagues = [
    { name: 'Serie A', country: 'Italy', teamCount: 20, playerCount: 500, bestOverall: 80 },
    { name: 'Serie A', country: 'Brazil', teamCount: 20, playerCount: 400, bestOverall: 72 },
  ]
  const teams = [
    {
      name: 'Roma',
      playerCount: 3,
      bestOverall: 80,
      players: [
        player(1, 'GK', 7.0),
        player(2, 'GK', 7.5),
        player(3, 'ST (C)', 7.8),
        player(4, 'ST (C)', 9.9, { performanceStatsNumeric: { 'Av Rat': 9.9, Apps: 4 } }),
        player(5, 'M (C)', 7.1),
        player(6, 'D (C)', 6.9),
        player(7, 'AM (L)', 7.2, { division: 'Serie B' }),
      ],
    },
  ]
  let fetched
  let leagueTables

  beforeEach(() => {
    fetched = []
    leagueTables = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url) => {
        fetched.push(url)
        if (url.startsWith('/api/league-tables/')) {
          return { ok: true, json: async () => ({ leagues: leagueTables }) }
        }
        return { ok: true, json: async () => (url.startsWith('/api/leagues/') ? leagues : teams) }
      })
    )
  })

  it('loads the teams of the league that was clicked, by country', async () => {
    const { wrapper } = await mountPage(LeaguesPage, '/leagues/ds?datasetId=ds')
    const rows = wrapper.findAll('.league-row')
    expect(rows.map((r) => r.find('.league-name').text())).toEqual([
      'Serie A (Italy)',
      'Serie A (Brazil)',
    ])
    await rows[1].trigger('click')
    await flushPromises()
    expect(fetched).toEqual([
      '/api/league-tables/ds',
      '/api/leagues/ds',
      '/api/teams/ds/Serie%20A?country=Brazil',
    ])
    expect(wrapper.find('.team-row').text()).toContain('Roma')
    expect(wrapper.find('.league-table').exists()).toBe(false)
  })

  it('shows the table of the league in the right country', async () => {
    const record = [0, 0, 0, 0, 0, 0, 0]
    const table = (country, club) => ({
      name: 'Serie A',
      country,
      phases: [[[{ club, all: record, home: record, away: record }]]],
    })
    leagueTables = [table('Italy', 'Roma'), table('Brazil', 'Santos')]
    const { wrapper } = await mountPage(LeaguesPage, '/leagues/ds?datasetId=ds')
    await wrapper.findAll('.league-row')[1].trigger('click')
    await flushPromises()
    expect(wrapper.find('.league-table').text()).toContain('Santos')
    expect(wrapper.find('.league-table').text()).not.toContain('Roma')

    // Only the other country's league is active in the save.
    leagueTables = [table('Italy', 'Roma')]
    const inactive = await mountPage(LeaguesPage, '/leagues/ds?datasetId=ds')
    await inactive.wrapper.findAll('.league-row')[1].trigger('click')
    await flushPromises()
    expect(inactive.wrapper.find('.league-table').exists()).toBe(false)
  })

  it('builds the team of the season from regular players of the division', async () => {
    const { wrapper } = await mountPage(LeaguesPage, '/leagues/ds?datasetId=ds')
    await wrapper.find('.league-row').trigger('click')
    await flushPromises()

    const cards = wrapper.findAllComponents({ name: 'PlayerCards' }).map((c) => c.props())
    expect(cards.map((c) => [c.player.name, c.positionOverride])).toEqual([
      ['P3', 'ST'],
      ['P5', 'CM'],
      ['P6', 'CB'],
      ['P2', 'GK'],
    ])
    const { player: striker } = cards[0]
    expect(striker.totsBaseOverall).toBe(70)
    expect(striker).toMatchInlineSnapshot(`
      {
        "Overall": 78,
        "cardEdition": "tots",
        "def": 73,
        "division": "Serie A",
        "dri": 81,
        "name": "P3",
        "overall": 78,
        "pac": 82,
        "pas": 73,
        "performanceStatsNumeric": {
          "Apps": 20,
          "Av Rat": 7.8,
        },
        "phy": 82,
        "position": "ST (C)",
        "sho": 84,
        "totsAppearances": 20,
        "totsBaseOverall": 70,
        "totsDisplayPosition": "ST",
        "totsRating": 7.8,
        "uid": 3,
      }
    `)
  })

  it('reports a failed load', async () => {
    fetch.mockResolvedValue({ ok: false, status: 503, statusText: 'Unavailable' })
    const { wrapper } = await mountPage(LeaguesPage, '/leagues/ds?datasetId=ds')
    expect(wrapper.find('.empty').text()).toBe("Couldn't load leagues")
  })
})
