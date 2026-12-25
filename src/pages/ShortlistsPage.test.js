import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useShortlistStore } from '../stores/shortlistStore'
import ShortlistsPage from './ShortlistsPage.vue'

const service = vi.hoisted(() => ({ document: null, save: vi.fn() }))
vi.mock('../services/shortlistService', () => ({
  default: {
    state: { status: 'saved' },
    defaultDocument: () => ({ version: 1, lists: [{ id: 'default', name: 'Mine', items: [] }] }),
    load: async () => service.document,
    save: service.save,
  },
}))

const slot = { template: '<div><slot /></div>' }
const stubs = {
  QPage: slot,
  QCard: slot,
  QChip: slot,
  QDialog: true,
  QIcon: true,
  QTooltip: true,
  QSkeleton: { template: '<i class="skeleton" />' },
  QBtn: { props: ['label'], template: '<button>{{ label }}</button>' },
  QSelect: { props: ['modelValue', 'label'], template: '<i />' },
  QInput: { props: ['modelValue', 'label'], template: '<input :value="modelValue" />' },
  PlayerDetailDialog: { props: ['player', 'show', 'datasetId', 'openBeside'], template: '<i />' },
  ProfileBackupDialog: true,
  RecruitmentScenarios: true,
  EmptyState: true,
}

const item = (playerUid, extra = {}) => ({
  playerRef: { datasetId: 'ds', playerUid },
  status: 'watching',
  priority: 'medium',
  tags: [],
  notes: '',
  targetFee: 0,
  targetWage: 0,
  ...extra,
})
const found = (playerUid) => ({
  playerRef: { datasetId: 'ds', playerUid },
  state: 'available',
  currencySymbol: '£',
  player: {
    uid: playerUid,
    name: `Player ${playerUid}`,
    parsedPositions: ['Striker'],
    transferValueAmount: 26_000_000,
    wageAmount: 90_000,
  },
})

describe('ShortlistsPage', () => {
  let wrapper
  let answer

  async function open(items) {
    service.document = { version: 1, lists: [{ id: 'default', name: 'Mine', items }] }
    wrapper = mount(ShortlistsPage, { global: { stubs, directives: { closePopup: {} } } })
    await flushPromises()
  }
  const answerWith = async (items) => {
    answer({ ok: true, json: async () => ({ items }) })
    await flushPromises()
  }
  const names = () => wrapper.findAll('.target__name b').map((name) => name.text())
  const dialog = () => wrapper.findComponent(stubs.PlayerDetailDialog)

  beforeEach(() => {
    setActivePinia(createPinia())
    service.save.mockReset().mockResolvedValue()
    vi.stubGlobal(
      'fetch',
      vi.fn(
        () =>
          new Promise((resolve) => {
            answer = resolve
          })
      )
    )
  })
  afterEach(() => {
    wrapper.unmount()
    vi.unstubAllGlobals()
  })

  it('does not call players unavailable while they load', async () => {
    await open([item(1), item(2)])
    expect(wrapper.findAll('.skeleton')).not.toHaveLength(0)
    expect(wrapper.text()).not.toContain('could not be found')

    await answerWith([found(1), { playerRef: item(2).playerRef, state: 'expired' }])
    expect(names()).toEqual(['Player 1'])
    expect(wrapper.text()).toContain('1 player could not be found')
    expect(wrapper.text()).toContain('expired or was deleted')
  })

  it('opens a player, and goes through the others in the order on the page', async () => {
    await open([item(1), item(2, { status: 'scouting' }), item(3, { priority: 'high' })])
    await answerWith([found(1), found(2), found(3)])
    expect(names()).toEqual(['Player 3', 'Player 1', 'Player 2'])

    await wrapper.findAll('.target__name')[1].trigger('click')
    expect(dialog().props()).toMatchObject({ show: true, datasetId: 'ds', player: { uid: 1 } })
    dialog().props('openBeside')(1)
    await flushPromises()
    expect(dialog().props('player').uid).toBe(2)
    dialog().props('openBeside')(1)
    await flushPromises()
    expect(dialog().props('player').uid).toBe(2)
  })

  it('fills in current values, and reads amounts as people write them', async () => {
    await open([item(1)])
    await answerWith([found(1)])
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Use current values')
      .trigger('click')
    const [target] = useShortlistStore().activeList.items
    expect(target).toMatchObject({ targetFee: 26_000_000, targetWage: 90_000 })
    expect(wrapper.text()).not.toContain('Use current values')

    const fee = wrapper.find('.target input')
    expect(fee.element.value).toBe('26,000,000')
    for (const [text, amount] of [
      ['22m', 22_000_000],
      ['£1.5M', 1_500_000],
      ['750k', 750_000],
      ['60,000', 60_000],
      ['', 0],
    ]) {
      fee.element.value = text
      await fee.trigger('change')
      expect(target.targetFee).toBe(amount)
    }
  })
})
