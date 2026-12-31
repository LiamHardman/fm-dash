import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { fetchScouting } from '../services/datasetPlayers'
import { usePlayerStore } from '../stores/playerStore'
import { useShortlistStore } from '../stores/shortlistStore'
import ScoutingPage from './ScoutingPage.vue'
import ResultsChart from './scouting/components/ResultsChart.vue'
import ScoutReport from './scouting/components/ScoutReport.vue'
import TeamMenu from './scouting/components/TeamMenu.vue'

// Vite defines it in the app.
vi.hoisted(() => {
  globalThis.__GA_TRACKING_ID__ = ''
})
const notify = vi.hoisted(() => vi.fn())
vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => ({ dark: { isActive: false }, notify }),
}))
const uploadPlayerFile = vi.hoisted(() => vi.fn())
vi.mock('../services/playerService', async (importOriginal) => {
  const original = await importOriginal()
  return { ...original, default: { ...original.default, uploadPlayerFile } }
})

const datasets = vi.hoisted(() => ({}))
vi.mock('../services/datasetPlayers', async (importOriginal) => {
  // The players go by their names here, which are no numbers.
  const { summaryOf } = await import('../testing/datasetSummary')
  return {
    ...(await importOriginal()),
    fetchDatasetSummary: vi.fn(async (id) => summaryOf(datasets[id])),
    fetchClubPlayers: vi.fn(async (id, club) => datasets[id].filter((p) => p.club === club)),
    fetchScouting: vi.fn(),
    fetchPlayersByUid: vi.fn(
      async (id, uids) =>
        new Map(datasets[id].filter((p) => uids.includes(p.uid)).map((p) => [p.uid, { ...p }]))
    ),
  }
})

const control = (name, tag) => ({
  name,
  inheritAttrs: false,
  props: ['modelValue', 'options', 'label', 'disable', 'ariaLabel', 'min', 'max'],
  emits: ['update:modelValue', 'click'],
  template: `<${tag} @click="$emit('click', $event)">{{ label }}<slot /></${tag}>`,
})
const passthrough = { template: '<div><slot /></div>' }

const player = (name, position, rating, extra = {}) => ({
  uid: name,
  name,
  club: 'Lazio',
  division: 'Serie A',
  position,
  age: 25,
  Overall: rating,
  shortPositions: [position],
  roleSpecificOveralls: [
    { roleName: `${position} - Poacher - Attack`, score: rating },
    { roleName: `${position} - Target Man - Support`, score: rating - 10 },
  ],
  transferValueAmount: 5e6,
  transfer_value: '£5M',
  wageAmount: 20000,
  wage: '£20K p/w',
  contractDays: 500,
  pac: 70,
  ...extra,
})
const own = { club: 'Roma' }
const SQUAD = [
  player('Own Keeper', 'GK', 80, own),
  player('Own Right', 'DR', 81, own),
  player('Own Left', 'DL', 82, own),
  player('Own Back', 'DC', 83, own),
  player('Own Rock', 'DC', 84, own),
  player('Own Anchor', 'DM', 85, own),
  player('Own Engine', 'MC', 86, own),
  player('Own Runner', 'MC', 87, own),
  player('Own Ten', 'AMC', 88, own),
  player('Own Second', 'ST', 88, own),
  player('Own Star', 'ST', 89, own),
  player('Own Spare', 'ST', 60, own),
]
const MARKET = [
  player('Top Striker', 'ST', 98, { transferValueAmount: 9e7 }),
  player('Fair Striker', 'ST', 92, { age: 19 }),
  player('Hidden Price', 'ST', 90, { transferValueAmount: 0, transfer_value: '' }),
  player('Bench Striker', 'ST', 65),
  player('Free Striker', 'ST', 50, { club: '', division: '', contractDays: undefined }),
  player('Other Keeper', 'GK', 90, { gk: 88 }),
]

// Just enough of the server for the page to have something to show: the better players in the
// position, best first. src/api/scouting_test.go has the rules.
const answerOf = (request, changes) => {
  const { view, need, baseRating, squad, limit } = request
  const found = [...SQUAD, ...MARKET]
    .filter((p) => squad?.datasetId || p.club !== squad?.club)
    .filter((p) => (need.position ? p.position === need.position : view !== 'upgrades'))
    .map((p) => ({ player: p, rating: p.Overall, value: 50, peer: 0 }))
    .filter(({ rating }) => view !== 'upgrades' || baseRating === null || rating > baseRating)
    .sort((a, b) => b.rating - a.rating)
  return {
    results: found.slice(0, limit),
    points: found.map(({ player: p, rating }, at) => ({
      ...{ uid: p.uid, name: p.name, rating, age: p.age, fee: p.transferValueAmount },
      ...{ isFree: false, at },
    })),
    total: found.length,
    counts: { upgrades: found.length, bargains: 7, wonderkids: 1, free: 1 },
    roles: need.position ? [`${need.position} - Poacher - Attack`] : [],
    ...{ selected: null, hiddenWithoutFee: 0, relaxations: [], coverCount: 0 },
    ...changes,
  }
}
const nobody = { results: [], points: [], total: 0 }

const json = (body, status = 200) => ({ ok: status < 400, status, json: async () => body })
const sse = (event, data) =>
  new Response(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`, { status: 200 })

describe('ScoutingPage', () => {
  let wrapper
  let router
  let store
  let managed
  let scoutAnswer

  async function open(query = { position: 'ST' }) {
    router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/scouting/:datasetId', component: ScoutingPage },
        { path: '/:any(.*)*', component: passthrough },
      ],
    })
    await router.push({ path: '/scouting/save', query })
    wrapper = mount(ScoutingPage, {
      global: {
        plugins: [router],
        stubs: {
          QPage: passthrough,
          QSelect: control('QSelect', 'div'),
          QSlider: control('QSlider', 'i'),
          QRange: control('QRange', 'i'),
          QInput: control('QInput', 'i'),
          QBtn: control('QBtn', 'button'),
          QCheckbox: control('QCheckbox', 'i'),
          QMenu: passthrough,
          QIcon: true,
          QSpinner: true,
          QSpinnerOrbit: true,
          ManagedTeamDialog: true,
          PlayerDetailDialog: true,
          PlayerComparisonDialog: true,
          PlayerCards: true,
          PlayerDataTable: true,
        },
      },
    })
    await settle()
  }

  const all = (type) => wrapper.findAllComponents({ name: type })
  const asked = () => fetchScouting.mock.lastCall[1]
  const answerWith = (changes) =>
    fetchScouting.mockImplementation(async (_id, request) => answerOf(request, changes))
  // The page waits a moment for more changes before it asks again.
  const settle = async () => {
    await flushPromises()
    await vi.advanceTimersByTimeAsync(100)
    await flushPromises()
  }
  const named = (type, label) =>
    all(type).find((c) => c.props('label') === label || c.props('ariaLabel') === label)
  const set = async (type, label, value) => {
    named(type, label).vm.$emit('update:modelValue', value)
    await settle()
  }
  const button = (text) => wrapper.findAll('button').find((b) => b.text().includes(text))
  const click = async (text) => {
    await button(text).trigger('click')
    await settle()
  }
  const listed = () => wrapper.findAll('.results__name b').map((b) => b.text())
  const strip = () => wrapper.findAll('.squad-strip button').map((b) => b.find('b').text())
  const summary = () => wrapper.find('.target')

  beforeEach(() => {
    vi.clearAllMocks()
    vi.useFakeTimers()
    answerWith()
    setActivePinia(createPinia())
    store = usePlayerStore()
    store.currentDatasetId = 'save'
    datasets.save = [...SQUAD, ...MARKET]
    managed = json({ club: 'Roma', division: 'Serie A' })
    scoutAnswer = json({ error: 'no API key provided — add one in Settings' }, 401)
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url) => (url.includes('who-to-sign') ? scoutAnswer : managed))
    )
  })
  afterEach(() => {
    wrapper.unmount()
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('opens on the weakest position of the managed club, against its weakest starter', async () => {
    await open({})
    expect(strip()[0]).toBe('GK')
    expect(wrapper.text()).toContain('1 goalkeeper better than Own Keeper (80)')
    expect(asked()).toMatchObject({
      ...{ view: 'upgrades', baseRating: 80, squad: { club: 'Roma', division: 'Serie A' } },
      need: { position: 'GK', fee: null },
    })

    await wrapper
      .findAll('.squad-strip button')
      .find((b) => b.text().startsWith('ST'))
      .trigger('click')
    await settle()
    expect(wrapper.text()).toContain('3 strikers better than Own Second (88)')
    expect(listed()).toEqual(['Top Striker', 'Fair Striker', 'Hidden Price'])
    expect(summary().text()).toContain('Against Own Second')
  })

  it('compares with any player of the squad, in any role', async () => {
    await open()
    const options = named('QSelect', 'Better than').props('options')
    expect(options.map(({ label }) => label)).toEqual([
      'Own Star, 89 (starter)',
      'Own Second, 88 (starter)',
      'Own Spare, 60 (cover)',
    ])
    await set('QSelect', 'Better than', options[0])
    expect(asked()).toMatchObject({ baseRating: 89, coverRating: 60 })
    await set('QSelect', 'Role', 'ST - Target Man - Support')
    expect(asked()).toMatchObject({ baseRating: 79, need: { role: 'ST - Target Man - Support' } })
    expect(wrapper.text()).toContain('better than Own Star (79)')
  })

  it('takes a typed fee, and says whom it hides', async () => {
    answerWith({ hiddenWithoutFee: 1 })
    await open()
    const fee = wrapper.find('input[aria-label^="Fee up to"]')
    const type = async (text) => {
      await fee.setValue(text)
      await settle()
      return asked().need.fee
    }
    expect(await type('12.5m')).toBe(12_500_000)
    expect(fee.element.value).toBe('£12.5M')
    expect(wrapper.text()).toContain('1 more has no fee in the save and is hidden')
    expect(await type('nonsense')).toBe(12_500_000)
    expect(fee.element.value).toBe('£12.5M')
    expect(await type('any')).toBeNull()
  })

  it('offers what would find someone when nobody fits', async () => {
    answerWith({ ...nobody, relaxations: [{ key: 'fee', count: 3 }], coverCount: 2 })
    await open()
    await wrapper.find('input[aria-label^="Fee up to"]').setValue('0')
    await settle()
    expect(wrapper.text()).toContain('Nobody fits all of that')
    expect(button('Compare with your cover, Own Spare 60 (2)')).toBeDefined()
    answerWith()
    await click('Allow any fee (3)')
    expect(asked().need.fee).toBeNull()
    expect(listed()).toHaveLength(3)
  })

  it('keeps the need while the view changes', async () => {
    await open({ position: 'ST', fee: '6000000' })
    await click('Wonderkids')
    expect(asked()).toMatchObject({ view: 'wonderkids', sort: { key: 'peer', descending: true } })
    await click('Free agents')
    expect(wrapper.findComponent(ResultsChart).props('byAge')).toBe(true)
    await click('Bargains')
    expect(wrapper.text()).toContain('best value first')
    expect(asked()).toMatchObject({ view: 'bargains', sort: { key: 'value', descending: true } })
    await click('Upgrades')
    expect(asked().need).toMatchObject({ position: 'ST', fee: 6000000 })
  })

  it('sorts by a column, and the other way when asked again', async () => {
    await open()
    await click('Fee')
    expect(asked().sort).toEqual({ key: 'fee', descending: false })
    await click('Fee')
    expect(asked().sort).toEqual({ key: 'fee', descending: true })
  })

  it('loads more results as they are needed', async () => {
    const crowd = Array.from({ length: 200 }, (_, i) => player(`P${i}`, 'ST', 95))
    fetchScouting.mockImplementation(async (_id, request) => ({
      ...answerOf(request),
      total: 1500,
      results: crowd.slice(0, request.limit).map((p) => ({ player: p, rating: 95, value: 1 })),
      selected:
        request.selected === 'Last' ? { player: player('Last', 'ST', 90), rating: 90 } : null,
    }))
    await open()
    expect([listed().length, asked().limit]).toEqual([12, 48])
    for (let i = 0; i < 4; i++) await click('Show 12 more')
    expect(listed()).toHaveLength(60)
    const chart = () => wrapper.findComponent(ResultsChart).vm
    chart().$emit('select', 'P150', 150)
    await settle()
    expect(summary().find('h2').text()).toBe('P150')
    expect(wrapper.find('.results tr.selected').text()).toContain('P150')
    // Too far down for the table.
    chart().$emit('select', 'Last', 1400)
    await settle()
    expect(summary().find('h2').text()).toBe('Last')
  })

  it('offers another try when the players cannot be loaded', async () => {
    fetchScouting.mockRejectedValue(new Error('HTTP 503'))
    await open()
    expect(wrapper.text()).toContain('HTTP 503')
    answerWith()
    await click('Try again')
    expect(listed()).toHaveLength(3)
  })

  it('selects from the table and the chart, and opens, shortlists and compares', async () => {
    await open()
    await wrapper.findAll('.results tbody tr')[1].trigger('click')
    expect(summary().find('h2').text()).toBe('Fair Striker')
    expect(summary().text()).toContain('Against Own Second')
    wrapper.findComponent(ResultsChart).vm.$emit('select', MARKET[0].uid, 0)
    await settle()
    expect(summary().find('h2').text()).toBe('Top Striker')
    expect(wrapper.find('.results tr.selected').text()).toContain('Top Striker')

    await click('Open player')
    expect(wrapper.vm.openedPlayer.name).toBe('Top Striker')

    const add = vi.spyOn(useShortlistStore(), 'addPlayer').mockResolvedValue(true)
    await click('Shortlist')
    expect(add).toHaveBeenCalledWith('save', expect.objectContaining({ name: 'Top Striker' }), '£')

    await click('Compare')
    expect(wrapper.vm.compared.map(({ name }) => name)).toEqual(['Top Striker', 'Own Second'])
  })

  it('filters by the stats of the position and counts the extra filters', async () => {
    await open()
    await click('More filters')
    await set('QSlider', 'Improve by at least', 10)
    await set('QSlider', 'Minimum pace', 80)
    expect(asked().need).toMatchObject({ gain: 10, stats: { pac: 80 } })
    expect(wrapper.text()).toContain('More filters (2)')
    await click('Reset')
    expect(asked().need).toMatchObject({ gain: 1, stats: {} })
  })

  it('works without a club or a position', async () => {
    managed = json({}, 404)
    await open({})
    expect(wrapper.find('.squad-strip').exists()).toBe(false)
    expect(wrapper.text()).toContain('Set your club to compare')
    expect(wrapper.text()).toContain('Pick a position to improve')
    await click('Free agents')
    expect(asked()).toMatchObject({ squad: null, baseRating: null })
    await set('QSelect', 'Position', 'ST')
    await click('Upgrades')
    // Everyone is on the market when no club is mine.
    expect(wrapper.text()).toContain('8 strikers')
    expect(wrapper.text()).toContain('You have nobody in this position')
  })

  it('uses the club set from here', async () => {
    managed = json({}, 404)
    await open({})
    wrapper
      .findComponent({ name: 'ManagedTeamDialog' })
      .vm.$emit('saved', { club: 'Roma', division: 'Serie A' })
    await settle()
    expect(strip()).toHaveLength(8)
  })

  it('opens within the budgets of the managed club, and follows a change of club', async () => {
    managed = json({
      ...{ club: 'Roma', division: 'Serie A' },
      ...{ transferBudget: 9360, spareWages: 486 },
    })
    const changeClub = async () => {
      const dialog = wrapper.findComponent({ name: 'ManagedTeamDialog' })
      dialog.vm.$emit('saved', { club: 'Lazio', division: 'Serie A' })
      await settle()
    }
    await open({})
    expect(asked().need).toMatchObject({ fee: 9360, wage: 486 })
    await changeClub()
    expect(asked().need).toMatchObject({ fee: null, wage: null })
    wrapper.unmount()

    // A limit of the user stays.
    await open({})
    await wrapper.find('input[aria-label^="Fee up to"]').setValue('5m')
    await changeClub()
    expect(asked().need).toMatchObject({ fee: 5_000_000, wage: 486 })
    wrapper.unmount()

    // So does having removed them.
    await open({ position: 'ST' })
    expect(asked().need).toMatchObject({ fee: null, wage: null })
  })

  it('starts from the address and keeps it in step', async () => {
    vi.useFakeTimers()
    try {
      await open({ position: 'GK', view: 'bargains', team: 'Lazio', fee: '6000000' })
      expect(wrapper.findComponent(TeamMenu).text()).toContain('Lazio')
      expect(wrapper.text()).toContain('1 goalkeeper, best value first')
      await click('Upgrades')
      await vi.advanceTimersByTimeAsync(300)
      expect(router.currentRoute.value.query).toEqual({
        position: 'GK',
        team: 'Lazio',
        fee: '6000000',
      })
    } finally {
      vi.useRealTimers()
    }
  })

  it('compares a squad from another file with the market of this save', async () => {
    await open()
    uploadPlayerFile.mockResolvedValue({ datasetId: 'mine' })
    datasets.mine = SQUAD.map((p) => ({ ...p, club: 'My Team', uid: `x${p.uid}` }))
    const input = wrapper.find('input[type=file]')
    Object.defineProperty(input.element, 'files', { value: [new File(['x'], 'team.html')] })
    await input.trigger('change')
    await settle()
    expect(named('QSelect', 'Team').props('options')).toEqual(['My Team'])
    expect(uploadPlayerFile.mock.lastCall[0].get('echo')).toBe('none')
    expect(store.currentDatasetId).toBe('save')
    await set('QSelect', 'Team', 'My Team')
    expect(wrapper.text()).toContain('better than Own Second (88)')
    expect(asked().squad).toMatchObject({ datasetId: 'mine', club: 'My Team' })
    // Roma is an ordinary club now.
    expect(listed()).toContain('Own Star')
    await click('Ask the scout')
    expect(wrapper.text()).toContain("can only see this save's teams")
  })

  describe('Ask the scout', () => {
    const ask = async () => {
      await wrapper.find('.scout form').trigger('submit')
      await settle()
    }
    const request = () => JSON.parse(fetch.mock.calls.at(-1)[1].body)

    it('sends the need, with no limit as the highest amount in the save', async () => {
      await open()
      await click('Ask the scout')
      await ask()
      expect(request()).toEqual({
        team: 'Roma',
        maxTransferBudget: 9e7,
        maxWageBudget: 20000,
        squadStatus: 'regular_starter',
        positions: [{ position: 'ST', attributes: [] }],
        playerProfile: '',
        freeText: '',
      })
      expect(wrapper.find('[role=alert]').text()).toContain('no API key provided')
    })

    it('shows the report, and keeps it while looking elsewhere', async () => {
      scoutAnswer = sse('done', {
        recommendations: [
          {
            position: 'ST',
            positionRationale: 'Thin up front.',
            mainPick: {
              uid: 'Top Striker',
              name: 'Top Striker',
              grade: 'A*',
              signingScore: 92,
              transferValueAmount: 9e7,
              wageAmount: 20000,
              strengths: ['Finishing'],
              watchOuts: ['Dear'],
            },
            closestSquadPlayer: { uid: 'Own Second' },
            runnersUp: [
              { uid: 'Fair Striker', name: 'Fair Striker', grade: 'B', signingScore: 70 },
            ],
            playersConsidered: [{ uid: 'Top Striker' }, { uid: 'gone' }],
          },
        ],
      })
      await open()
      await click('Ask the scout')
      await ask()
      const report = wrapper.findComponent(ScoutReport)
      expect(report.text()).toContain('Sign Top Striker')
      expect(report.text()).toContain('92 out of 100')
      expect(report.text()).toContain('Against Own Second')
      expect(report.text()).toContain('Everyone the scout looked at (1)')
      await click('Bargains')
      await click('Ask the scout')
      expect(wrapper.findComponent(ScoutReport).exists()).toBe(true)
      await click('New search')
      expect(wrapper.find('.scout form').exists()).toBe(true)
    })

    it('says so when the answer never comes', async () => {
      scoutAnswer = sse('status', {})
      await open()
      await click('Ask the scout')
      await ask()
      expect(wrapper.find('[role=alert]').text()).toContain('stopped before answering')
    })

    it('asks without transfer money, but not without wages', async () => {
      await open()
      await wrapper.find('input[aria-label^="Fee up to"]').setValue('0')
      await click('Ask the scout')
      await ask()
      expect(JSON.parse(fetch.mock.calls.at(-1)[1].body).maxTransferBudget).toBe(0)
      await wrapper.find('input[aria-label^="Wage up to"]').setValue('0')
      await click('Ask the scout')
      const before = fetch.mock.calls.length
      await ask()
      expect(fetch.mock.calls).toHaveLength(before)
      expect(wrapper.text()).toContain('needs a wage above zero')
    })
  })
})
