import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { usePlayerStore } from '../stores/playerStore'
import PlayerDetailDialog from './PlayerDetailDialog.vue'

const $q = vi.hoisted(() => ({ dark: { isActive: false }, notify: vi.fn() }))
vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => $q,
}))

const api = vi.hoisted(() => ({ fetchFullPlayerStats: vi.fn(), fetchPlayerPercentiles: vi.fn() }))
vi.mock('../services/playerService', async (importOriginal) => ({
  ...(await importOriginal()),
  ...api,
}))

const slot = { template: '<div><slot /></div>' }
const button = { props: ['label'], template: '<button>{{ label }}<slot /></button>' }
const stubs = {
  ...Object.fromEntries(
    ['QDialog', 'QCard', 'QCardSection', 'QTabs', 'QList', 'QItem', 'QItemSection'].map((name) => [
      name,
      slot,
    ])
  ),
  QItemLabel: slot,
  QBanner: { template: '<div class="banner"><slot /><slot name="action" /></div>' },
  QBtn: button,
  QBadge: { props: ['label'], template: '<i>{{ label }}</i>' },
  QSelect: { name: 'QSelect', props: ['modelValue', 'options', 'label'], template: '<select />' },
  QSkeleton: { template: '<span class="skeleton" />' },
  QTooltip: true,
  QTab: true,
  QIcon: true,
  QSpace: true,
  QAvatar: true,
  QSeparator: true,
  QSpinnerDots: true,
  TeamLogo: true,
  PlayerCards: true,
  ProsCons: true,
  ClubLogoCheck: true,
  CareerSummaryCard: true,
  HiddenAttributesCard: true,
}

const listed = (uid, extra = {}) => ({
  uid,
  name: `Player ${uid}`,
  age: 21,
  club: 'Roma',
  position: 'M (C)',
  division: 'Serie A',
  basedIn: 'Italy',
  pac: 71,
  sho: 72,
  pas: 73,
  dri: 74,
  def: 75,
  phy: 76,
  attributes: { Pas: '10-14', Tec: '-', Agg: '9', 'Gls/90': '0.41', 'Av Rat': '7.10' },
  numericAttributes: { Pas: 12, Agg: 9 },
  roleSpecificOveralls: [
    { roleName: 'DM - Anchor - Defend', score: 70 },
    { roleName: 'MC - Mezzala - Support', score: 81 },
  ],
  ...extra,
})
const percentiles = {
  Global: { 'Gls/90': 10, 'Av Rat': 20 },
  'Central Midfielders': { 'Gls/90': 88, 'Av Rat': -1 },
}

describe('PlayerDetailDialog', () => {
  let wrapper

  async function open(props) {
    wrapper = mount(PlayerDetailDialog, {
      props: { show: true, player: listed(1), datasetId: 'ds', currencySymbol: '€', ...props },
      global: { mocks: { $q }, stubs, directives: { closePopup: {} } },
    })
    await flushPromises()
  }
  const select = (label) =>
    wrapper.findAllComponents({ name: 'QSelect' }).find((s) => s.props('label') === label)
  const attribute = (name) => wrapper.find(`[data-attribute="${name}"]`)
  const clickButton = async (label) => {
    await wrapper
      .findAll('button')
      .find((b) => b.text() === label)
      .trigger('click')
    await flushPromises()
  }

  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    api.fetchFullPlayerStats.mockResolvedValue({ data: { player: { uid: 1 } } })
    api.fetchPlayerPercentiles.mockResolvedValue(percentiles)
  })
  afterEach(() => wrapper.unmount())

  it('shows attributes, with the range of those not fully scouted', async () => {
    await open()
    expect(attribute('Passing').text()).toBe('10-14')
    expect(attribute('Technique').text()).toBe('?')
    expect(attribute('Aggression').text()).toBe('9')
    // The player has no value for it.
    expect(attribute('Dribbling').exists()).toBe(false)
  })

  it('shows goalkeeping instead of technical attributes for a goalkeeper', async () => {
    await open({ player: listed(1, { position: 'GK', attributes: { Ref: '15', Dri: '3' } }) })
    expect(attribute('Reflexes').text()).toBe('15')
    expect(attribute('Dribbling').exists()).toBe(false)
  })

  it('shows the stats of the player card', async () => {
    await open({ initialTab: 'advanced' })
    const stats = wrapper.findAll('[data-stat]').map((stat) => stat.text())
    expect(stats).toEqual(['PAC71', 'SHO72', 'PAS73', 'DRI74', 'DEF75', 'PHY76'])
  })

  it('compares the player with those of their best role', async () => {
    await open({ initialTab: 'advanced' })
    expect(select('Compare Position').props('modelValue')).toBe('Central Midfielders')
    expect(
      select('Compare Position')
        .props('options')
        .map((option) => option.value)
    ).toEqual(['Global', 'Midfielders', 'Defensive Midfielders', 'Central Midfielders'])
    expect(wrapper.text()).toMatch(/Goals per 90\s*88\s*0\.41/)
    expect(wrapper.text()).toMatch(/Average Rating\s*N\/A\s*7\.10/)

    // All groups came with one request.
    select('Compare Position').vm.$emit('update:modelValue', 'Global')
    await flushPromises()
    expect(wrapper.text()).toMatch(/Goals per 90\s*10\s*0\.41/)
    expect(api.fetchPlayerPercentiles).toHaveBeenCalledTimes(1)
  })

  it('compares a player of a top division with the top five at first', async () => {
    await open({ initialTab: 'advanced' })
    expect(api.fetchPlayerPercentiles).toHaveBeenLastCalledWith('ds', 1, 'top5')
    select('Compare Division').vm.$emit('update:modelValue', 'same')
    await flushPromises()
    expect(api.fetchPlayerPercentiles).toHaveBeenLastCalledWith('ds', 1, 'same')

    await wrapper.setProps({ player: listed(2, { basedIn: 'Uruguay', division: 'Liga' }) })
    expect(api.fetchPlayerPercentiles).toHaveBeenLastCalledWith('ds', 2, 'all')
  })

  it('never shows the details of the previous player', async () => {
    let answerFirst
    api.fetchFullPlayerStats.mockReturnValueOnce(
      new Promise((resolve) => {
        answerFirst = resolve
      })
    )
    await open()
    expect(wrapper.findAll('.skeleton').length).toBeGreaterThan(0)
    api.fetchFullPlayerStats.mockResolvedValue({ data: { player: { uid: 2, personality: 'B' } } })
    await wrapper.setProps({ player: listed(2) })
    await flushPromises()
    answerFirst({ data: { player: { uid: 1, name: 'Player 1' } } })
    await flushPromises()
    expect(wrapper.find('h2').text()).toBe('Player 2')
    expect(wrapper.findAll('.skeleton')).toHaveLength(0)
  })

  it('offers to try again when a request fails', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    api.fetchFullPlayerStats.mockRejectedValueOnce(new Error('HTTP 500'))
    api.fetchPlayerPercentiles.mockRejectedValueOnce(new Error('HTTP 500'))
    await open({ initialTab: 'advanced' })
    expect(wrapper.find('.banner').text()).toContain('HTTP 500')
    await clickButton('Retry')
    expect(wrapper.find('.banner').exists()).toBe(false)

    expect(wrapper.text()).toContain('Performance data unavailable')
    await clickButton('Try Again')
    expect(wrapper.text()).toContain('Goals per 90')
  })

  it('loads only while open, and not again for the same player', async () => {
    const player = listed(1)
    await open({ show: false, player })
    expect(api.fetchFullPlayerStats).not.toHaveBeenCalled()
    await wrapper.setProps({ show: true })
    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    expect(api.fetchFullPlayerStats).toHaveBeenCalledTimes(1)
  })

  it('keeps the special card of a team of the season', async () => {
    api.fetchFullPlayerStats.mockResolvedValue({ data: { player: { uid: 1, overall: 80 } } })
    await open({ player: listed(1, { overall: 95, totsDisplayPosition: 'ST' }) })
    const card = wrapper.findComponent({ name: 'PlayerCards' })
    expect(card.props('player').overall).toBe(95)
    expect(card.props('positionOverride')).toBe('ST')
  })

  it('adds the player to the comparison and removes them', async () => {
    usePlayerStore().currentDatasetId = 'ds'
    await open()
    const toggle = wrapper.find('button[aria-label="Add to Comparison"]')
    await toggle.trigger('click')
    expect($q.notify).toHaveBeenLastCalledWith(
      expect.objectContaining({ message: 'Player 1 added to comparison' })
    )
    await wrapper.find('button[aria-label="Remove from Comparison"]').trigger('click')
    expect(wrapper.find('button[aria-label="Add to Comparison"]').exists()).toBe(true)
  })
})
