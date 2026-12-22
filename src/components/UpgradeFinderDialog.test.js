import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { usePlayerStore } from '../stores/playerStore'
import UpgradeFinderDialog from './UpgradeFinderDialog.vue'

const $q = vi.hoisted(() => ({ dark: { isActive: false }, notify: vi.fn() }))
vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => $q,
}))

const api = vi.hoisted(() => ({
  fetchTeamData: vi.fn(),
  fetchFullPlayerStats: vi.fn(),
  findPlayerUpgrades: vi.fn(),
}))
const uploadPlayerFile = vi.hoisted(() => vi.fn())
vi.mock('../services/playerService', async (importOriginal) => ({
  ...(await importOriginal()),
  default: { uploadPlayerFile },
  ...api,
}))

const passthrough = { template: '<div><slot /></div>' }
const control = (name, tag) => ({
  name,
  props: ['modelValue', 'options', 'label', 'disable', 'hint', 'min', 'max', 'labelValue'],
  emits: ['update:modelValue', 'clear', 'click', 'filter'],
  template: `<${tag} />`,
})

const player = (uid, position, score, extra = {}) => ({
  uid,
  name: `P${uid}`,
  club: 'Roma',
  Overall: score - 5,
  shortPositions: [position],
  roleSpecificOveralls: [
    { roleName: `${position} - Poacher`, score },
    { roleName: `${position} - Target Man`, score: score - 3 },
  ],
  transferValueAmount: uid * 1_000_000,
  wageAmount: uid * 1000,
  ...extra,
})
const squad = [
  player(1, 'GK', 70),
  player(2, 'DR', 71),
  player(3, 'DL', 72),
  player(4, 'DC', 73),
  player(5, 'DC', 74),
  player(6, 'DM', 75),
  player(7, 'MC', 76),
  player(8, 'MC', 77),
  player(9, 'AMC', 78),
  player(10, 'ST', 79),
  player(11, 'ST', 80),
]
const others = [player(20, 'ST', 90, { club: 'Lazio' }), player(200, 'ST', 60, { club: 'Lazio' })]

describe('UpgradeFinderDialog', () => {
  let wrapper
  let store

  async function open(players = [...squad, ...others]) {
    wrapper = mount(UpgradeFinderDialog, {
      props: { show: false, players, currencySymbol: '€', datasetId: 'main' },
      global: {
        mocks: { $q },
        directives: { closePopup: {} },
        stubs: {
          QDialog: passthrough,
          QCard: passthrough,
          QCardSection: passthrough,
          SectionCard: { props: ['title'], template: '<div><h4>{{ title }}</h4><slot /></div>' },
          QSelect: control('QSelect', 'select'),
          QSlider: control('QSlider', 'input'),
          QBtn: control('QBtn', 'button'),
          QBanner: passthrough,
          QChip: true,
          QInnerLoading: true,
          QIcon: true,
          QSpace: true,
          QTooltip: true,
          PitchDisplay: true,
          PlayerCards: true,
          PlayerDataTable: true,
          PlayerDetailDialog: true,
          TeamLogo: true,
          EmptyState: { props: ['title'], template: '<p>{{ title }}</p>' },
        },
      },
    })
    await wrapper.setProps({ show: true })
    await flushPromises()
  }

  const find = (type, label) =>
    wrapper.findAllComponents({ name: type }).find((c) => c.props('label') === label)
  const choose = async (label, value) => {
    find('QSelect', label).vm.$emit('update:modelValue', value)
    await flushPromises()
  }
  const search = async () => {
    find('QBtn', 'Find Upgrades').vm.$emit('click')
    await flushPromises()
  }
  const lastRequest = () => api.findPlayerUpgrades.mock.calls.at(-1)[0]

  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    store = usePlayerStore()
    store.allAvailableRoles = ['ST - Poacher', 'ST - Target Man', 'MC - Playmaker']
    api.fetchTeamData.mockResolvedValue({ data: { players: squad } })
    api.findPlayerUpgrades.mockResolvedValue({ data: { players: others } })
  })
  afterEach(() => {
    wrapper.unmount()
  })

  it('offers the clubs of the dataset and the roles of the chosen position', async () => {
    await open()
    expect(find('QSelect', 'Team Name').props('options')).toEqual(['Lazio', 'Roma'])
    await choose('Position / Group', 'ST')
    expect(
      find('QSelect', 'Role')
        .props('options')
        .map((o) => o.label)
    ).toEqual(['Any Role', 'ST - Poacher', 'ST - Target Man'])
  })

  it('shows the XI of the chosen team', async () => {
    await open()
    await choose('Team Name', 'Roma')
    expect(api.fetchTeamData).toHaveBeenCalledWith('main', 'team', 'Roma')
    const starters = Object.values(
      wrapper.findComponent({ name: 'PitchDisplay' }).props('players')
    ).filter(Boolean)
    expect(starters.length).toBeGreaterThanOrEqual(9)
    expect(wrapper.text()).toContain('Best XI & Depth calculated')
  })

  it('lists the players of the team who can play the position, best first', async () => {
    await open()
    await choose('Team Name', 'Roma')
    await choose('Position / Group', 'ST')
    const select = find('QSelect', 'Select Player for Upgrade Base')
    expect(select.props('options').map((p) => p.name)).toEqual(['P11', 'P10'])
  })

  it('shows the rating that the upgrades are compared with', async () => {
    await open()
    await choose('Team Name', 'Roma')
    await choose('Position / Group', 'ST')
    await choose('Role', 'ST - Target Man')
    await choose('Select Player for Upgrade Base', 'P11')
    expect(find('QSelect', 'Select Player for Upgrade Base').props('hint')).toBe(
      'Base Overall (Target Man): 77'
    )
  })

  it('searches for players better than the chosen one', async () => {
    await open()
    await choose('Team Name', 'Roma')
    await choose('Position / Group', 'ST')
    await choose('Role', 'ST - Poacher')
    await choose('Select Player for Upgrade Base', 'P11')
    await search()

    expect(lastRequest()).toMatchObject({
      datasetId: 'main',
      teamDatasetId: 'main',
      team: 'Roma',
      position: 'ST',
      role: 'ST - Poacher',
      minOverall: 81,
      maxAge: 0,
      maxTransferValue: 0,
      maxSalary: 0,
      minPAC: 0,
      minPOS: 0,
    })
    expect(wrapper.text()).toContain('Potential Upgrades (2 players found)')
    const table = wrapper.findComponent({ name: 'PlayerDataTable' })
    expect(table.props('players').map((p) => p.Overall)).toEqual([90, 60])
  })

  it('limits value and salary by the range of the dataset, whatever its currency', async () => {
    await open()
    const sliders = wrapper
      .findAllComponents({ name: 'QSlider' })
      .filter((s) => s.props('labelValue') === 'Any')
    expect(sliders.map((s) => [s.props('min'), s.props('max')])).toEqual([
      [1_000_000, 200_000_000],
      [1000, 200_000],
    ])
    sliders[0].vm.$emit('update:modelValue', 5_000_000)
    sliders[1].vm.$emit('update:modelValue', 2000)
    await choose('Team Name', 'Roma')
    await choose('Position / Group', 'ST')
    await choose('Select Player for Upgrade Base', 'P11')
    await search()
    expect(lastRequest()).toMatchObject({ maxTransferValue: 5_000_000, maxSalary: 2000 })
  })

  it('searches at once for a position clicked on the pitch, in its best role', async () => {
    await open()
    await choose('Team Name', 'Roma')
    const pitch = wrapper.findComponent({ name: 'PitchDisplay' })
    const slot = pitch
      .props('formation')
      .flatMap((row) => row.positions)
      .find((s) => s.role === 'ST (C)' && pitch.props('players')[s.id])
    pitch.vm.$emit('position-click', { slotId: slot.id, slotRole: slot.role })
    await flushPromises()
    const starter = pitch.props('players')[slot.id]
    expect(lastRequest()).toMatchObject({
      position: 'ST',
      role: 'ST - Poacher',
      minOverall: starter.roleSpecificOveralls[0].score + 1,
    })
  })

  it('compares a team from another dataset with the main one', async () => {
    await open()
    uploadPlayerFile.mockResolvedValue({ datasetId: 'mine', players: [player(1, 'ST', 80)] })
    const input = wrapper.find('input[type=file]')
    Object.defineProperty(input.element, 'files', { value: [new File(['x'], 'team.html')] })
    await input.trigger('change')
    await flushPromises()
    expect(find('QSelect', 'Team Name').props('options')).toEqual(['Roma'])
    // The page behind the dialog shows the store's dataset, so that stays as it was.
    expect(store.currentDatasetId).not.toBe('mine')
    await choose('Team Name', 'Roma')
    expect(api.fetchTeamData).toHaveBeenCalledWith('mine', 'team', 'Roma')
    await choose('Position / Group', 'ST')
    await choose('Select Player for Upgrade Base', 'P11')
    await search()
    expect(lastRequest()).toMatchObject({ datasetId: 'main', teamDatasetId: 'mine' })
  })

  it('shows the results of the latest search only', async () => {
    await open()
    await choose('Team Name', 'Roma')
    await choose('Position / Group', 'ST')
    await choose('Select Player for Upgrade Base', 'P11')
    let answerFirst
    api.findPlayerUpgrades.mockReturnValueOnce(
      new Promise((resolve) => {
        answerFirst = resolve
      })
    )
    await search()
    await search()
    answerFirst({ data: { players: [others[0]] } })
    await flushPromises()
    expect(wrapper.text()).toContain('Potential Upgrades (2 players found)')
  })

  it('says when nothing was found, and starts afresh when reopened', async () => {
    api.findPlayerUpgrades.mockResolvedValue({ data: { players: [] } })
    await open()
    await choose('Team Name', 'Roma')
    await choose('Position / Group', 'ST')
    await choose('Select Player for Upgrade Base', 'P11')
    await search()
    expect(wrapper.text()).toContain('No upgrades found')

    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    expect(wrapper.text()).not.toContain('No upgrades found')
    expect(wrapper.text()).toContain('Select a Team')
  })
})
