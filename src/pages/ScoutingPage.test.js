import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { usePlayerStore } from '../stores/playerStore'
import { useWishlistStore } from '../stores/wishlistStore'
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
    await flushPromises()
  }

  const all = (type) => wrapper.findAllComponents({ name: type })
  const named = (type, label) =>
    all(type).find((c) => c.props('label') === label || c.props('ariaLabel') === label)
  const set = async (type, label, value) => {
    named(type, label).vm.$emit('update:modelValue', value)
    await flushPromises()
  }
  const button = (text) => wrapper.findAll('button').find((b) => b.text().includes(text))
  const click = async (text) => {
    await button(text).trigger('click')
    await flushPromises()
  }
  const listed = () => wrapper.findAll('.results__name b').map((b) => b.text())
  const strip = () => wrapper.findAll('.squad-strip button').map((b) => b.find('b').text())
  const summary = () => wrapper.find('.target')

  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    store = usePlayerStore()
    store.currentDatasetId = 'save'
    store.allPlayers = [...SQUAD, ...MARKET]
    store.uniqueClubs = ['Lazio', 'Roma']
    store.detectedCurrencySymbol = '£'
    vi.spyOn(useWishlistStore(), 'initializeWishlistForDataset').mockResolvedValue()
    managed = json({ club: 'Roma', division: 'Serie A' })
    scoutAnswer = json({ error: 'no API key provided — add one in Settings' }, 401)
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url) => (url.includes('who-to-sign') ? scoutAnswer : managed))
    )
  })
  afterEach(() => {
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  it('opens on the weakest position of the managed club, against its weakest starter', async () => {
    await open({})
    expect(strip()[0]).toBe('GK')
    expect(wrapper.text()).toContain('1 goalkeeper better than Own Keeper (80)')

    await wrapper
      .findAll('.squad-strip button')
      .find((b) => b.text().startsWith('ST'))
      .trigger('click')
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
    expect(listed()).toEqual(['Top Striker', 'Fair Striker', 'Hidden Price'])
    await set('QSelect', 'Role', 'ST - Target Man - Support')
    expect(wrapper.text()).toContain('better than Own Star (79)')
  })

  it('takes a typed fee, and says whom it hides', async () => {
    await open()
    const fee = wrapper.find('input[aria-label^="Fee up to"]')
    await fee.setValue('12.5m')
    expect(listed()).toEqual(['Fair Striker'])
    expect(fee.element.value).toBe('£12.5M')
    expect(wrapper.text()).toContain('1 more has no fee in the save and is hidden')
    await fee.setValue('nonsense')
    expect(fee.element.value).toBe('£12.5M')
    await fee.setValue('any')
    expect(listed()).toHaveLength(3)
  })

  it('offers what would find someone when nobody fits', async () => {
    await open()
    await wrapper.find('input[aria-label^="Fee up to"]').setValue('0')
    expect(wrapper.text()).toContain('Nobody fits all of that')
    expect(button('Compare with your cover')).toBeUndefined()
    await click('Allow any fee (3)')
    expect(listed()).toHaveLength(3)
  })

  it('keeps the need while the view changes', async () => {
    await open()
    await click('Wonderkids')
    expect(listed()).toEqual(['Fair Striker'])
    await click('Free agents')
    expect(listed()).toEqual(['Free Striker'])
    expect(wrapper.findComponent(ResultsChart).props('byAge')).toBe(true)
    await click('Bargains')
    expect(wrapper.text()).toContain('best value first')
    expect(listed()).not.toContain('Own Star')
    await click('Upgrades')
    expect(listed()).toHaveLength(3)
  })

  it('sorts by a column, and the other way when asked again', async () => {
    await open()
    await click('Fee')
    expect(listed()).toEqual(['Fair Striker', 'Top Striker', 'Hidden Price'])
    await click('Fee')
    expect(listed()).toEqual(['Top Striker', 'Fair Striker', 'Hidden Price'])
  })

  it('selects from the table and the chart, and opens, shortlists and compares', async () => {
    await open()
    await wrapper.findAll('.results tbody tr')[1].trigger('click')
    expect(summary().find('h2').text()).toBe('Fair Striker')
    expect(summary().text()).toContain('Against Own Second')
    wrapper.findComponent(ResultsChart).vm.$emit('select', MARKET[0])
    await flushPromises()
    expect(summary().find('h2').text()).toBe('Top Striker')
    expect(wrapper.find('.results tr.selected').text()).toContain('Top Striker')

    await click('Open player')
    expect(wrapper.vm.openedPlayer.name).toBe('Top Striker')

    const wishlist = useWishlistStore()
    const add = vi.spyOn(wishlist, 'addToWishlist').mockResolvedValue(true)
    await click('Shortlist')
    expect(add).toHaveBeenCalledWith('save', expect.objectContaining({ name: 'Top Striker' }))

    await click('Compare')
    expect(wrapper.vm.compared.map(({ name }) => name)).toEqual(['Top Striker', 'Own Second'])
  })

  it('filters by the stats of the position and counts the extra filters', async () => {
    await open()
    await click('More filters')
    await set('QSlider', 'Improve by at least', 10)
    expect(listed()).toEqual(['Top Striker'])
    await set('QSlider', 'Minimum pace', 80)
    expect(wrapper.text()).toContain('More filters (2)')
    expect(wrapper.text()).toContain('Allow any stats (1)')
    await click('Reset')
    expect(listed()).toHaveLength(3)
  })

  it('works without a club or a position', async () => {
    managed = json({}, 404)
    await open({})
    expect(wrapper.find('.squad-strip').exists()).toBe(false)
    expect(wrapper.text()).toContain('Set your club to compare')
    expect(wrapper.text()).toContain('Pick a position to improve')
    await click('Free agents')
    expect(listed()).toEqual(['Free Striker'])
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
    await flushPromises()
    expect(strip()).toHaveLength(8)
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
    uploadPlayerFile.mockResolvedValue({
      datasetId: 'mine',
      players: SQUAD.map((p) => ({ ...p, club: 'My Team', uid: `x${p.uid}` })),
    })
    const input = wrapper.find('input[type=file]')
    Object.defineProperty(input.element, 'files', { value: [new File(['x'], 'team.html')] })
    await input.trigger('change')
    await flushPromises()
    expect(named('QSelect', 'Team').props('options')).toEqual(['My Team'])
    expect(store.allPlayers).toHaveLength(SQUAD.length + MARKET.length)
    await set('QSelect', 'Team', 'My Team')
    expect(wrapper.text()).toContain('better than Own Second (88)')
    // Roma is an ordinary club now.
    expect(listed()).toContain('Own Star')
    await click('Ask the scout')
    expect(wrapper.text()).toContain("can only see this save's teams")
  })

  describe('Ask the scout', () => {
    const ask = async () => {
      await wrapper.find('.scout form').trigger('submit')
      await flushPromises()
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

    it('does not ask with a budget of nothing', async () => {
      await open()
      await wrapper.find('input[aria-label^="Fee up to"]').setValue('0')
      await click('Ask the scout')
      const before = fetch.mock.calls.length
      await ask()
      expect(fetch.mock.calls).toHaveLength(before)
      expect(wrapper.text()).toContain('needs a fee and a wage above zero')
    })
  })
})
