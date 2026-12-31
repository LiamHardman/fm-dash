import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useComparisonStore } from '../stores/comparisonStore'
import { usePlayerStore } from '../stores/playerStore'
import { useShortlistStore } from '../stores/shortlistStore'
import { useUiStore } from '../stores/uiStore'
import { getRatingColour } from '../utils/colourSets'
import PlayerDetailDialog from './PlayerDetailDialog.vue'

const $q = vi.hoisted(() => ({
  dark: { isActive: false },
  screen: { width: 1440, height: 900 },
  notify: vi.fn(),
}))
vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => $q,
}))

const api = vi.hoisted(() => ({
  fetchFullPlayerStats: vi.fn(),
  fetchPlayerStanding: vi.fn(),
  fetchManagedSquad: vi.fn(),
  fetchScoutStars: vi.fn(),
}))
vi.mock('../services/playerService', async (importOriginal) => ({
  ...(await importOriginal()),
  ...api,
}))
const datasetPlayers = vi.hoisted(() => ({ fetchSimilarPlayers: vi.fn() }))
vi.mock('../services/datasetPlayers', async (importOriginal) => ({
  ...(await importOriginal()),
  ...datasetPlayers,
}))
const career = vi.hoisted(() => ({
  fetchCareerHistory: vi.fn(),
  fetchPlayerProgress: vi.fn(),
  fetchPlayerMonth: vi.fn(),
}))
vi.mock('../services/careerHistoryService', () => ({
  ...career,
  fetchCareer: async (...args) => {
    const seasons = await career.fetchCareerHistory(...args)
    return seasons && { seasons, teamOnly: false }
  },
}))

const slot = { template: '<div><slot /></div>' }
const stubs = {
  QDialog: slot,
  QCard: slot,
  QMenu: slot,
  QTabs: slot,
  QTab: { props: ['label'], template: '<i class="snapshot">{{ label }}</i>' },
  QBtn: { template: '<button><slot /></button>' },
  QSkeleton: { template: '<span class="skeleton" />' },
  // A tooltip shows on hover; here its text is an attribute.
  QTooltip: { template: '<span hidden class="tip"><slot /></span>' },
  QToggle: {
    props: ['modelValue', 'label'],
    template:
      '<button class="toggle" @click="$emit(`update:modelValue`, !modelValue)">{{ label }}</button>',
  },
  StarRating: { props: ['stars'], template: '<i class="stars">{{ stars }}</i>' },
  QIcon: true,
  TeamLogo: true,
  PlayerCards: true,
  ClubLogoCheck: true,
  ScoutReportTab: true,
  AttributeTrendChart: {
    props: ['name', 'months', 'values'],
    template: '<i class="trend-chart">{{ name }} {{ months.length }}</i>',
  },
}

const POACHER = 'ST - Poacher - Attack'
const MEZZALA = 'MC - Mezzala - Support'
const ANCHOR = 'DM - Anchor - Defend'
const listed = (uid, extra = {}) => ({
  uid,
  name: `Player ${uid}`,
  age: '21',
  club: 'Roma',
  nationality: 'Italy',
  nationalityIso: 'it',
  personality: 'Driven',
  media_handling: 'Reserved',
  position: 'M (C)',
  division: 'Serie A',
  overall: 80,
  transferValueAmount: 5_000_000,
  wageAmount: 20_000,
  attributes: { Pas: '10-14', Tec: '-', Agg: '9', Pac: '15' },
  numericAttributes: { Pas: 12, Agg: 9, Pac: 15 },
  performanceStatsNumeric: { Mins: 1800, 'Gls/90': 0.41, 'Av Rat': 7.1, 'Poss Lost/90': 9 },
  roleSpecificOveralls: [
    { roleName: ANCHOR, score: 70 },
    { roleName: MEZZALA, score: 81 },
  ],
  ...extra,
})
const standing = (extra = {}) => ({
  divisions: 'top5',
  topLeagues: ['Premier League', 'Serie A'],
  leagues: ['Eredivisie', 'Premier League', 'Serie A', 'Serie B'],
  minMinutes: 400,
  performance: {
    Global: { 'Gls/90': 10, 'Av Rat': 20 },
    'Central Midfielders': { 'Gls/90': 88, 'Av Rat': -1, 'Poss Lost/90': 75 },
    'Defensive Midfielders': { 'Gls/90': 95 },
  },
  ranges: {
    'Central Midfielders': { 'Gls/90': { min: 0, low: 0.05, high: 0.2, max: 0.4 } },
  },
  attributes: {
    'Central Midfielders': { Agg: { low: 8, high: 12, percentile: 40 } },
    'Defensive Midfielders': { Agg: { low: 11, high: 15, percentile: 12 } },
  },
  roleWeights: { [MEZZALA]: { Pas: 80, Agg: 30 }, [ANCHOR]: { Agg: 85, Pas: 40 } },
  ...extra,
})
const teammate = listed(50, {
  name: 'Bruno Costa',
  attributes: undefined,
  numericAttributes: { Pas: 12, Agg: 16, Pac: 11 },
  performanceStatsNumeric: { Mins: 900, 'Gls/90': 0.1 },
  roleSpecificOveralls: [{ roleName: MEZZALA, score: 84 }],
})
const forward = listed(51, {
  name: 'Not a midfielder',
  roleSpecificOveralls: [{ roleName: POACHER, score: 90 }],
})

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
    wrapper.findAllComponents({ name: 'LabelledSelect' }).find((s) => s.props('label') === label)
  const optionsOf = (label) =>
    select(label)
      .findAll('option')
      .map((option) => option.text())
  async function choose(label, value) {
    await select(label).find('select').setValue(value)
    await flushPromises()
  }
  const row = (name) => wrapper.find(`[data-attribute="${name}"]`)
  const stat = (key) => wrapper.find(`[data-stat="${key}"]`)
  const clickButton = async (label) => {
    await wrapper
      .findAll('button')
      .find((b) => b.text() === label)
      .trigger('click')
    await flushPromises()
  }

  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    Object.assign($q.screen, { width: 1440, height: 900 })
    setActivePinia(createPinia())
    api.fetchFullPlayerStats.mockResolvedValue({ data: { player: { uid: 1 } } })
    api.fetchPlayerStanding.mockResolvedValue(standing())
    api.fetchManagedSquad.mockResolvedValue({
      club: 'Lazio',
      division: 'Serie B',
      players: [forward, teammate],
    })
    api.fetchScoutStars.mockResolvedValue({ squadStars: 4.5, divisionStars: 3 })
    career.fetchCareerHistory.mockResolvedValue(null)
    career.fetchPlayerProgress.mockResolvedValue(null)
  })
  afterEach(() => wrapper.unmount())

  const monthly = {
    attributes: ['passing', 'pace'],
    end: '2048-06',
    // 21 months: passing up from 10 to 14, pace down a little.
    snapshots: Array.from({ length: 21 }, (_, i) => [50 + i, i < 20 ? 61 : 58]),
  }

  it('shows the progress of the players who have it', async () => {
    career.fetchPlayerProgress.mockResolvedValue(monthly)
    await open()
    expect(career.fetchPlayerProgress).toHaveBeenCalledWith('ds', 1)
    await clickButton('Progress')
    const trend = (key) => wrapper.find(`[data-progress="${key}"]`)
    expect(trend('Pas').text()).toMatch(/Passing\s*10 → 14\s*\+4\.0/)
    expect(trend('Pac').text()).toMatch(/Pace\s*12 → 12\s*−0\.6/)
    expect(wrapper.text()).toContain('Oct 2046 to Jun 2048: 1 attribute up, 1 down')
    expect(row('Passing').exists()).toBe(false)

    await trend('Pac').trigger('click')
    expect(trend('Pac').attributes('aria-pressed')).toBe('true')
    await clickButton('1 year')
    expect(trend('Pas').text()).toMatch(/12 → 14\s*\+2\.4/)
    await clickButton('Back to overview')
    expect(row('Passing').exists()).toBe(true)
  })

  it('offers no progress for other players, and leaves it when they open', async () => {
    career.fetchPlayerProgress.mockResolvedValueOnce(monthly)
    $q.screen.width = 900
    await open()
    await clickButton('Progress')
    expect(wrapper.find('[data-progress]').exists()).toBe(true)
    // The same player in another snapshot, without progress.
    await wrapper.setProps({ datasetId: 'other' })
    await flushPromises()
    expect(wrapper.find('[data-progress]').exists()).toBe(false)
    expect(row('Passing').exists()).toBe(true)
    expect(wrapper.findAll('button').map((b) => b.text())).not.toContain('Progress')
  })

  const in2047 = {
    month: '2047-06',
    numericAttributes: { Pas: 8, Agg: 7, Pac: 11 },
    overall: 61,
    bestRoleOverall: MEZZALA,
    roleSpecificOveralls: [
      { roleName: MEZZALA, score: 62 },
      { roleName: ANCHOR, score: 55 },
    ],
    pac: 58,
  }

  it.each([1440, 900])('shows the player in an earlier year, %i wide', async (width) => {
    $q.screen.width = width
    career.fetchPlayerProgress.mockResolvedValue(monthly)
    career.fetchPlayerMonth.mockResolvedValue(in2047)
    career.fetchCareerHistory.mockResolvedValue([
      { year: 2046, apps: 20, subs: 0, goals: 5, assists: 2, minutes: 900, ratingSum: 0, rated: 0 },
    ])
    await open()
    const bar = () => wrapper.find('.player-bar').text()
    expect(optionsOf('Year')).toEqual(['2048 (now)', '2047', '2046'])
    expect(bar()).toContain('80')

    await choose('Year', '2047')
    expect(career.fetchPlayerMonth).toHaveBeenCalledWith('ds', 1, '2047-06')
    expect(row('Passing').find('.rating-chip').text()).toBe('8')
    expect(row('Aggression').text()).not.toContain('Better than')
    expect(wrapper.find(`[data-role="${MEZZALA}"]`).text()).toContain('62')
    expect(bar()).toContain('61')
    expect(bar()).toContain('20 years')
    // What the save only has of today stays, faded.
    const faded = wrapper.findAll('.player-bar .as-of-now').map((part) => part.text())
    for (const text of ['€5M', '€20K', 'Driven', 'Serie A'])
      expect(faded.some((part) => part.includes(text))).toBe(true)
    expect(faded.some((part) => part.includes('20 years'))).toBe(false)
    expect(wrapper.find('.ratings').text()).toContain('As in Jun 2047, with the 2046/47 stats.')
    expect(wrapper.find('.ratings .as-of-now .stars').exists()).toBe(true)
    if (width === 1440) {
      const card = wrapper.findComponent({ name: 'PlayerCards' }).props('player')
      expect(card).toMatchObject({ overall: 61, pac: 58 })
      expect(stat('Gls/90').find('.stat__value').text()).toBe('0.50')
      expect(stat('Gls/90').find('.stat__track').exists()).toBe(true)
      expect(stat('Gls/90').find('.stat__bar').exists()).toBe(false)
      // Not known of then, but it keeps its row.
      expect(stat('Poss Lost/90').find('.stat__value').text()).toBe('–')
    }

    await choose('Year', '')
    expect(row('Passing').find('.rating-chip').text()).toBe('10-14')
    expect(bar()).toContain('€5M')
    expect(wrapper.find('.stars').exists()).toBe(true)
    expect(wrapper.find('.as-of-now').exists()).toBe(false)
  })

  it('has the same parts in every year', async () => {
    career.fetchPlayerProgress.mockResolvedValue(monthly)
    career.fetchPlayerMonth.mockResolvedValue({ ...in2047, saveCaEstimate: 120 })
    career.fetchCareerHistory.mockResolvedValue([])
    Object.assign(useUiStore(), { showHiddenAttributes: true, showCA: true, showPA: true })
    await open({
      player: listed(1, {
        saveCa: 150,
        pa: 160,
        condition: 90,
        contractEnd: '2050-06-30',
        hiddenAttributes: { Loyalty: 9 },
      }),
    })
    const ability = () => wrapper.find('.badge--ability').element.firstChild.textContent.trim()
    const parts = () =>
      ['.badge', '.player-bar__facts dt', '.stat', '.attribute', '.hidden-attribute', '.role'].map(
        (part) => wrapper.findAll(part).length
      )
    const now = parts()
    expect(Math.min(...now)).toBeGreaterThan(0)
    expect(ability()).toBe('CA 150 / PA 160')

    await choose('Year', '2047')
    expect(parts()).toEqual(now)
    expect(ability()).toBe('CA ~120 / PA 160')
    // Room for the ages of all years: 21, 20 and that of the first month.
    expect(wrapper.find('.badge--age').attributes('data-room').split('\n')).toHaveLength(3)
  })

  it('goes back to now for the scout report, another player, and after an error', async () => {
    career.fetchPlayerProgress.mockResolvedValue(monthly)
    career.fetchPlayerMonth.mockResolvedValue(in2047)
    await open()
    await choose('Year', '2047')
    await clickButton('AI scout report')
    expect(select('Year')).toBeUndefined()
    expect(wrapper.find('.player-bar').text()).toContain('€5M')
    await clickButton('Back to overview')
    expect(select('Year').props('modelValue')).toBe('')

    await choose('Year', '2047')
    await wrapper.setProps({ player: listed(2) })
    await flushPromises()
    expect(select('Year').props('modelValue')).toBe('')
    expect(wrapper.find('.player-bar').text()).toContain('€5M')

    vi.spyOn(console, 'error').mockImplementationOnce(() => {})
    career.fetchPlayerMonth.mockRejectedValue(new Error('offline'))
    await choose('Year', '2047')
    expect(select('Year').props('modelValue')).toBe('')
    expect($q.notify).toHaveBeenCalledWith(expect.objectContaining({ type: 'negative' }))
  })

  it('offers no years to a player who joined this year', async () => {
    career.fetchPlayerProgress.mockResolvedValue({ ...monthly, snapshots: [[50, 61]] })
    await open()
    expect(select('Year')).toBeUndefined()
  })

  it('shows attributes, with the range of those not fully scouted', async () => {
    useUiStore().showComparisonBars = true
    await open()
    expect(row('Passing').find('.rating-chip').text()).toBe('10-14')
    expect(row('Technique').find('.rating-chip').text()).toBe('?')
    expect(row('Technique').find('.range-track__dot').exists()).toBe(false)
    expect(row('Aggression').find('.rating-chip').text()).toBe('9')
    // The player has no value for it.
    expect(row('Dribbling').exists()).toBe(false)
  })

  it('lists set pieces under a heading of their own, below the technical attributes', async () => {
    const attributes = { Cor: '14', Cro: '13', Fre: '12', 'L Th': '8', Pen: '11', Tec: '13' }
    await open({ player: listed(1, { attributes, numericAttributes: {} }) })
    const groups = wrapper.findAll('.attribute-columns__group')
    const group = (name) => groups.find((g) => g.find('h3').text() === name)
    const names = (name) =>
      group(name)
        .findAllComponents({ name: 'AttributeRow' })
        .map((r) => r.props('name'))
    expect(names('Technical')).toEqual(['Crossing', 'Technique'])
    expect(names('Set Pieces')).toEqual([
      'Corners',
      'Free Kick Taking',
      'Long Throws',
      'Penalty Taking',
    ])
  })

  it('shows goalkeeping instead of technical attributes for a goalkeeper', async () => {
    await open({
      player: listed(1, {
        position: 'GK',
        roleSpecificOveralls: [],
        attributes: { Ref: '15', Dri: '3' },
        numericAttributes: { Ref: 15, Dri: 3 },
      }),
    })
    expect(row('Reflexes').find('.rating-chip').text()).toBe('15')
    expect(row('Dribbling').exists()).toBe(false)
    expect(select('Compared with').props('modelValue')).toBe('Goalkeepers')
  })

  it('shows who the player is at the top', async () => {
    await open()
    const bar = wrapper.find('.player-bar').text()
    for (const text of ['Player 1', 'Roma', 'Serie A', 'Italy']) expect(bar).toContain(text)
    const badges = wrapper
      .findAll('.badge')
      .map((badge) => badge.element.firstChild.textContent.trim())
    expect(badges).toEqual(expect.arrayContaining(['MC', 'DM', '21 years', 'Driven', 'Reserved']))
    expect(bar).toContain('€5M')
    expect(bar).toContain('€20K')
    expect(wrapper.find('.player-bar__flag').attributes('src')).toContain('/it.png')
    expect(wrapper.findComponent({ name: 'TeamLogo' }).props('teamName')).toBe('Roma')
  })

  it('compares with nobody until a player is chosen', async () => {
    await open()
    expect(select('Compare with').props('modelValue')).toBe('')
    expect(optionsOf('Compare with')).toEqual(['Nobody', 'Bruno Costa (84)'])
    expect(wrapper.find('.attribute__versus').exists()).toBe(false)
    expect(api.fetchPlayerStanding).toHaveBeenCalledTimes(1)

    await choose('Compare with', '50')
    expect(row('Aggression').find('.attribute__versus--better').text()).toBe('16')
    expect(row('Pace').find('.attribute__versus').text()).toBe('11')
    expect(row('Pace').find('.attribute__versus--better').exists()).toBe(false)
    expect(api.fetchPlayerStanding).toHaveBeenLastCalledWith('ds', '50', 'top5')
    expect(stat('Gls/90').find('.stat__versus').text()).toBe('0.10')

    // The next player starts with nobody again.
    await wrapper.setProps({ player: listed(2) })
    await flushPromises()
    expect(select('Compare with').props('modelValue')).toBe('')
    expect(wrapper.find('.attribute__versus').exists()).toBe(false)
  })

  it('offers players of the comparison too, but never the player on show', async () => {
    const comparison = useComparisonStore()
    comparison.addToComparison('ds', listed(1))
    comparison.addToComparison('ds', { ...forward, uid: 60, name: 'Compared' })
    await open()
    expect(optionsOf('Compare with')).toEqual(['Nobody', 'Bruno Costa (84)', 'Compared (–)'])
  })

  it('compares with the top five leagues of the save, or others', async () => {
    await open()
    expect(api.fetchPlayerStanding).toHaveBeenCalledWith('ds', 1, 'top5')
    expect(optionsOf('League')).toEqual([
      'Top five leagues',
      'All leagues',
      'Serie B',
      'Serie A',
      'Premier League',
      'Eredivisie',
    ])
    expect(
      select('League')
        .findAll('optgroup')
        .map((group) => group.attributes('label'))
    ).toEqual(['In the top five', 'Other leagues'])
    expect(select('League').find('select').attributes('title')).toContain('Premier League')
    expect(row('Aggression').text()).toContain(
      'Better than 40% of central midfielders in the top five leagues'
    )

    api.fetchPlayerStanding.mockResolvedValue(standing({ divisions: 'Serie B' }))
    await choose('League', 'Serie B')
    expect(api.fetchPlayerStanding).toHaveBeenLastCalledWith('ds', 1, 'Serie B')
    expect(row('Aggression').text()).toContain('central midfielders in Serie B')

    // The choice stays for the next player.
    await wrapper.setProps({ player: listed(2) })
    await flushPromises()
    expect(api.fetchPlayerStanding).toHaveBeenLastCalledWith('ds', 2, 'Serie B')
  })

  it('compares with everyone in a dataset without leagues', async () => {
    api.fetchPlayerStanding.mockResolvedValue(
      standing({ divisions: 'all', topLeagues: [], leagues: [] })
    )
    api.fetchManagedSquad.mockResolvedValue(null)
    await open({ player: listed(1, { division: '' }) })
    expect(optionsOf('League')).toEqual(['All leagues'])
    expect(select('League').props('modelValue')).toBe('all')
    expect(wrapper.find('.ratings').text()).toContain('Set your managed team')
    expect(api.fetchScoutStars).not.toHaveBeenCalled()
  })

  it('judges by the best role, or the one the user picks', async () => {
    await open()
    expect(wrapper.find(`[data-role="${MEZZALA}"]`).attributes('aria-pressed')).toBe('true')
    expect(row('Passing').classes()).toContain('attribute--key')
    expect(row('Aggression').classes()).not.toContain('attribute--key')
    const stars = () => wrapper.findAll('.stars').map((rating) => rating.text())
    expect(stars()).toEqual(['4.5', '3'])
    expect(api.fetchScoutStars).toHaveBeenLastCalledWith('ds', 1, 'MC')
    expect(optionsOf('Compared with')).toEqual([
      'Defensive midfielders',
      'Central midfielders',
      'Everyone',
    ])

    api.fetchScoutStars.mockResolvedValue({ squadStars: 2, divisionStars: 1 })
    await wrapper.find(`[data-role="${ANCHOR}"]`).trigger('click')
    await flushPromises()
    expect(row('Aggression').classes()).toContain('attribute--key')
    expect(select('Compared with').props('modelValue')).toBe('Defensive Midfielders')
    expect(stars()).toEqual(['2', '1'])
    expect(wrapper.find('.ratings').text()).toContain('as DM')
  })

  it('lists FM27 roles without the ball apart from those that count', async () => {
    const WITH = 'MC - Midfield Playmaker - In Possession'
    const WITHOUT = 'MC - Pressing Central Midfielder - Out of Possession'
    const inPossession = (score) => [{ roleName: WITH, score }]
    const outOfPossession = (score) => [{ roleName: WITHOUT, score }]
    const player = listed(1, { roleSpecificOveralls: inPossession(81) })
    const compared = listed(60, { name: 'Compared', roleSpecificOveralls: inPossession(77) })
    api.fetchFullPlayerStats.mockImplementation(async (_dataset, uid) => ({
      data: {
        player:
          String(uid) === '1'
            ? { ...player, outOfPossessionRoles: outOfPossession(92) }
            : { ...compared, outOfPossessionRoles: outOfPossession(66) },
      },
    }))
    api.fetchPlayerStanding.mockResolvedValue(
      standing({ roleWeights: { [WITH]: { Pas: 85, Agg: 20 }, [WITHOUT]: { Agg: 85, Pas: 20 } } })
    )
    useComparisonStore().addToComparison('ds', compared)
    await open({ player })
    const role = (name) => wrapper.find(`[data-role="${name}"]`)
    const headings = wrapper.findAll('h3').map((h) => h.text())
    expect(headings.some((text) => text.startsWith('In possession'))).toBe(true)
    expect(headings).toContain('Out of possession')
    // The better score without the ball is not the role the player is judged by.
    expect(role(WITH).attributes('aria-pressed')).toBe('true')
    expect(role(WITHOUT).text()).toContain('92')
    expect(row('Aggression').classes()).not.toContain('attribute--key')

    await role(WITHOUT).trigger('click')
    await flushPromises()
    expect(role(WITHOUT).attributes('aria-pressed')).toBe('true')
    expect(row('Aggression').classes()).toContain('attribute--key')

    // The player list lacks the other player's roles without the ball, so they are loaded.
    await choose('Compare with', '60')
    expect(role(WITHOUT).find('.role__versus').text()).toBe('66')
    expect(role(WITH).find('.role__versus').text()).toBe('77')
  })

  it('shows how stats rank in the group', async () => {
    await open()
    const width = (key) => stat(key).find('.stat__bar').attributes('style')
    expect(stat('Gls/90').find('.stat__value').text()).toBe('0.41')
    expect(width('Gls/90')).toBe('width: 88%;')
    expect(stat('Av Rat').find('.stat__bar').exists()).toBe(false)
    expect(stat('Poss Lost/90').text()).toContain('Fewer is better')

    // All groups came with one request.
    await choose('Compared with', 'Global')
    expect(width('Gls/90')).toBe('width: 10%;')
    expect(api.fetchPlayerStanding).toHaveBeenCalledTimes(1)
  })

  it('shows one stat on a scale when it is pointed at, without the bars', async () => {
    await open()
    expect(useUiStore().showComparisonBars).toBe(false)
    const attribute = row('Aggression').find('.tip')
    expect(attribute.find('.range-track__typical').exists()).toBe(true)
    expect(attribute.text()).toContain('Typical range 8 to 12')
    expect(row('Aggression').findAll('.range-track')).toHaveLength(1)
    expect(row('Pace').find('.range-track').exists()).toBe(false)

    // The scale reaches as far as the player does.
    const goals = stat('Gls/90').find('.tip')
    expect(goals.text()).toMatch(/0\.00\s*0\.41/)
    expect(goals.text()).toContain('Typical range 0.05 to 0.20')
    expect(goals.find('.range-track__dot').attributes('style')).toBe('left: 98%;')
    expect(goals.find('.range-track__versus').exists()).toBe(false)
    expect(stat('Av Rat').find('.range-track').exists()).toBe(false)

    await choose('Compare with', '50')
    expect(goals.find('.range-track__versus').attributes('style')).toBe('left: 25.4%;')
  })

  it('says when a player has played too little to compare', async () => {
    await open({
      initialTab: 'performance',
      player: listed(1, { performanceStatsNumeric: { Mins: 90, 'Gls/90': 1 } }),
    })
    expect(wrapper.text()).toContain('Only 90 minutes: bars need 400')
    await wrapper.setProps({
      player: listed(2, { performanceStatsNumeric: { Mins: 0, 'Gls/90': 0 } }),
    })
    expect(wrapper.text()).toContain('No minutes this season')
    expect(stat('Gls/90').exists()).toBe(false)
  })

  it('shows the career, contract and hidden attributes as background on a small screen', async () => {
    $q.screen.width = 800
    const season = { club: 'Roma', teamSlot: 1, assists: 1, rated: 2, ratingSum: 140 }
    career.fetchCareerHistory.mockResolvedValue([
      { ...season, year: 2045, apps: 30, subs: 2, goals: 12, minutes: 2800 },
      {
        ...season,
        year: 0,
        current: true,
        club: 'Lazio',
        apps: 14,
        subs: 0,
        goals: 5,
        minutes: 1260,
      },
    ])
    const player = listed(1, {
      contractEnd: '2058-06-30',
      hiddenAttributes: { Consistency: 17, 'Injury Proneness': 3, Ambition: 12 },
    })
    await open({ initialTab: 'background', player })
    const rows = wrapper.findAll('[data-row="season"]').map((r) => r.text())
    expect(rows[0]).toMatch(/^Current\s*Lazio\s*14\s*5/)
    expect(rows[1]).toMatch(/^2045\/46\s*Roma\s*30 \(2\)/)
    expect(wrapper.find('[data-row="total"]').text()).toMatch(/2 clubs\s*44 \(2\)\s*17/)
    expect(wrapper.find('.facts').text()).toMatch(/Contract ends\s*Jun 2058/)

    // Off in the settings by default.
    expect(row('Consistency').exists()).toBe(false)
    expect(wrapper.text()).toContain('switched off in Settings')
    useUiStore().showHiddenAttributes = true
    await flushPromises()
    expect(row('Consistency').text()).toContain('17')
    expect(row('Injury Proneness').text()).toContain('Lower is better')
    // Low injury proneness is good: coloured like a high value.
    const colour = (name) => row(name).find('.rating-chip').attributes('style')
    expect(colour('Injury Proneness')).toContain(getRatingColour(18, 20))
    expect(colour('Consistency')).toContain(getRatingColour(17, 20))
    expect(row('Loyalty').find('.rating-chip').text()).toBe('–')
  })

  it.each([1440, 800])('shows the traits, %i wide', async (width) => {
    $q.screen.width = width
    career.fetchPlayerProgress.mockResolvedValue(monthly)
    career.fetchPlayerMonth.mockResolvedValue(in2047)
    // Lists leave them out.
    api.fetchFullPlayerStats.mockImplementation(async (_, uid) => ({
      data: { player: { uid, traits: String(uid) === '50' ? ['Dictates tempo'] : ['Curls ball'] } },
    }))
    await open()
    const lists = () => wrapper.findAll('.player-traits__list').map((list) => list.text())
    expect(lists()).toEqual(['Curls ball'])
    await choose('Compare with', '50')
    expect(lists()).toEqual(['Curls ball', 'Dictates tempo'])
    // The save has no others for an earlier year.
    await choose('Year', '2047')
    expect(wrapper.find('.player-traits').classes()).toContain('as-of-now')
  })

  it('has no place for traits when nobody has any', async () => {
    await open()
    expect(wrapper.find('.player-traits').exists()).toBe(false)
  })

  it('offers cheaper players for the role, and opens them on top', async () => {
    datasetPlayers.fetchSimilarPlayers.mockResolvedValue([listed(11), listed(12)])
    await open({ initialTab: 'scoutReport' })
    expect(datasetPlayers.fetchSimilarPlayers.mock.lastCall[1]).toMatchObject({
      ...{ role: MEZZALA, minScore: 78, maxAge: 23, uid: 1 },
    })
    expect(wrapper.text()).toContain('Others rated 78+ as Mezzala, support')
    const names = wrapper.findAll('.detail-table .detail-link').map((b) => b.text())
    expect(names).toEqual(['Player 11', 'Player 12'])
    await clickButton('Player 11')
    await vi.waitFor(() =>
      expect(
        wrapper.findAll('h2').map((name) => name.element.firstChild.textContent.trim())
      ).toEqual(['Player 1', 'Player 11'])
    )
  })

  it('never shows the details of the previous player', async () => {
    let answerFirst
    api.fetchFullPlayerStats.mockReturnValueOnce(
      new Promise((resolve) => {
        answerFirst = resolve
      })
    )
    const bare = (uid) => listed(uid, { attributes: undefined, numericAttributes: undefined })
    await open({ player: bare(1) })
    expect(wrapper.findAll('.skeleton').length).toBeGreaterThan(0)
    api.fetchFullPlayerStats.mockResolvedValue({ data: { player: { uid: 2, personality: 'B' } } })
    await wrapper.setProps({ player: bare(2) })
    await flushPromises()
    answerFirst({ data: { player: { uid: 1, name: 'Player 1' } } })
    await flushPromises()
    expect(wrapper.find('h2').text()).toContain('Player 2')
    expect(wrapper.findAll('.skeleton')).toHaveLength(0)
  })

  it('opens each player on the first tab, but keeps the tab between snapshots', async () => {
    $q.screen.width = 800
    const snapshotTabs = [{ label: '2053' }, { label: '2054' }]
    await open({ snapshotTabs })
    expect(wrapper.findAll('.snapshot').map((tab) => tab.text())).toEqual(['2053', '2054'])
    await clickButton('Background')
    await wrapper.setProps({ player: listed(1), datasetId: 'later' })
    expect(wrapper.find('.facts').exists()).toBe(true)
    await wrapper.setProps({ player: listed(2) })
    expect(wrapper.find('.facts').exists()).toBe(false)
  })

  it('offers to try again when a request fails', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    api.fetchFullPlayerStats.mockRejectedValueOnce(new Error('HTTP 500'))
    api.fetchPlayerStanding.mockRejectedValueOnce(new Error('HTTP 500'))
    api.fetchManagedSquad.mockRejectedValueOnce(new Error('HTTP 500'))
    await open()
    expect(wrapper.find('.player-detail__error').text()).toContain('HTTP 500')
    await wrapper.find('.player-detail__error button').trigger('click')
    await flushPromises()
    expect(wrapper.find('.player-detail__error').exists()).toBe(false)

    expect(wrapper.text()).toContain('Could not load how players compare')
    await wrapper.find('.detail-footer button').trigger('click')
    await flushPromises()
    expect(wrapper.text()).not.toContain('Could not load how players compare')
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
    await clickButton('Add to comparison')
    expect($q.notify).toHaveBeenLastCalledWith(
      expect.objectContaining({ message: 'Player 1 added to comparison' })
    )
    await clickButton('In comparison')
    expect(wrapper.text()).toContain('Add to comparison')
  })

  it('shows everything at once, with the card until the bars take its place', async () => {
    useUiStore().showHiddenAttributes = true
    await open({ player: listed(1, { hiddenAttributes: { Consistency: 17, Loyalty: 4 } }) })
    const careerShown = () => wrapper.findAll('h3').some((h) => h.text() === 'Career')
    const hasEverything = () => {
      expect(row('Passing').exists()).toBe(true)
      expect(stat('Gls/90').exists()).toBe(true)
      expect(row('Consistency').exists()).toBe(true)
      expect(row('Loyalty').exists()).toBe(true)
      expect(wrapper.find(`[data-role="${MEZZALA}"]`).exists()).toBe(true)
    }
    hasEverything()
    expect(wrapper.find('.overview .card-panel').exists()).toBe(true)
    expect(wrapper.find('.card-thumbnail').exists()).toBe(false)
    expect(careerShown()).toBe(true)
    expect(wrapper.find('.attribute > .range-track').exists()).toBe(false)

    await wrapper.find('.toggle').trigger('click')
    hasEverything()
    expect(wrapper.find('.overview .card-panel').exists()).toBe(false)
    expect(wrapper.find('.card-thumbnail').exists()).toBe(true)
    expect(careerShown()).toBe(false)
    expect(wrapper.find('.attribute > .range-track').exists()).toBe(true)
    expect(localStorage.setItem).toHaveBeenCalledWith('showComparisonBars', 'true')
  })

  it('has tabs only on a small screen', async () => {
    await open()
    expect(wrapper.find('.view-tabs').exists()).toBe(false)
    wrapper.unmount()
    $q.screen.height = 600
    await open()
    expect(wrapper.find('.view-tabs').exists()).toBe(true)
    expect(stat('Gls/90').exists()).toBe(false)
    await clickButton('Performance')
    expect(stat('Gls/90').exists()).toBe(true)
  })

  it('opens the scout report in place of the overview, for the position asked for', async () => {
    await open({ initialTab: 'scoutReport', initialScoutPosition: 'DM' })
    const report = () => wrapper.find('scout-report-tab-stub')
    await vi.waitFor(() => expect(report().exists()).toBe(true))
    expect(report().attributes('position')).toBe('DM')
    expect(api.fetchScoutStars).toHaveBeenLastCalledWith('ds', 1, 'DM')
    await clickButton('Back to overview')
    expect(report().exists()).toBe(false)
    expect(row('Passing').exists()).toBe(true)
  })

  const press = async (key, { on = document.body, ...init } = {}) => {
    const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init })
    on.dispatchEvent(event)
    await flushPromises()
    return event
  }

  it('goes to the players beside with left and right, staying on the same tab', async () => {
    $q.screen.width = 900
    const openBeside = vi.fn((step) => wrapper.setProps({ player: listed(1 + step) }))
    await open({ openBeside })
    await clickButton('Performance')
    const event = await press('ArrowRight')
    expect(event.defaultPrevented).toBe(true)
    expect(wrapper.text()).toContain('Player 2')
    expect(stat('Gls/90').exists()).toBe(true)
    await press('ArrowLeft')
    expect(openBeside.mock.calls).toEqual([[1], [-1]])

    // Opened in another way, a player starts on the first tab.
    await wrapper.setProps({ player: listed(7) })
    await flushPromises()
    expect(stat('Gls/90').exists()).toBe(false)
  })

  it('goes through the years of the player with up and down', async () => {
    career.fetchPlayerProgress.mockResolvedValue(monthly)
    career.fetchPlayerMonth.mockResolvedValue(in2047)
    const openBeside = vi.fn()
    await open({ openBeside })
    const shown = () => select('Year').props('modelValue')
    const yearAfter = async (key) => {
      expect((await press(key)).defaultPrevented).toBe(true)
      return shown()
    }
    // Now, 2047 and 2046, stopping at both ends.
    expect(await yearAfter('ArrowUp')).toBe('')
    expect(await yearAfter('ArrowDown')).toBe('2047')
    expect(row('Passing').find('.rating-chip').text()).toBe('8')
    expect(await yearAfter('ArrowDown')).toBe('2046')
    expect(await yearAfter('ArrowDown')).toBe('2046')
    expect(await yearAfter('ArrowUp')).toBe('2047')
    expect(await yearAfter('ArrowUp')).toBe('')
    expect(openBeside).not.toHaveBeenCalled()
  })

  it('leaves the keys alone when they are for something else', async () => {
    const openBeside = vi.fn()
    await open({ openBeside })
    const addPlayer = vi.spyOn(useShortlistStore(), 'addPlayer').mockResolvedValue(true)
    const input = document.body.appendChild(document.createElement('input'))
    for (const key of ['ArrowRight', 's']) {
      await press(key, { on: input })
      await press(key, { ctrlKey: true })
      await press(key, { repeat: true })
    }
    input.remove()
    await wrapper.setProps({ show: false })
    for (const key of ['ArrowRight', 's']) await press(key)
    expect(openBeside).not.toHaveBeenCalled()
    expect(addPlayer).not.toHaveBeenCalled()

    // Without players or years to go through, the arrows scroll.
    await wrapper.setProps({ show: true, openBeside: null })
    for (const key of ['ArrowRight', 'ArrowDown'])
      expect((await press(key)).defaultPrevented).toBe(false)
  })

  it('adds the player to the shortlist with S', async () => {
    await open()
    const addPlayer = vi.spyOn(useShortlistStore(), 'addPlayer')
    addPlayer.mockResolvedValueOnce(true).mockResolvedValueOnce(false)
    await press('s')
    expect(addPlayer).toHaveBeenCalledWith('ds', expect.objectContaining({ uid: 1 }), '€')
    expect($q.notify).toHaveBeenLastCalledWith(
      expect.objectContaining({ type: 'positive', message: 'Player 1 added to Shortlist' })
    )
    await press('S')
    expect($q.notify).toHaveBeenLastCalledWith(
      expect.objectContaining({ message: 'Player 1 is already in this Shortlist' })
    )
  })
})
