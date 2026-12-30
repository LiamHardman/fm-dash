import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { usePlayerStore } from '@/stores/playerStore'
import { formations } from '@/utils/formations'
import WorldXiWidget from './WorldXiWidget.vue'

const api = vi.hoisted(() => ({ fetchTopLeagues: vi.fn() }))
vi.mock('@/services/playerService', async (importOriginal) => ({
  ...(await importOriginal()),
  ...api,
}))

const striker = (uid, name, overall, division, rating) => ({
  uid,
  name,
  division,
  Overall: overall,
  shortPositions: ['ST'],
  roleSpecificOveralls: [{ roleName: 'ST - Role', score: overall }],
  sho: overall,
  performanceStatsNumeric: { 'Av Rat': rating, Mins: 2000 },
})
const PLAYERS = [
  striker(1, 'Best', 95, 'Serie A', 6.9),
  striker(2, 'In form', 80, 'Serie A', 7.9),
  striker(3, 'Small league', 70, 'Liga I', 8.5),
]

const mountWidget = () =>
  mount(WorldXiWidget, {
    global: {
      stubs: {
        SectionCard: { template: '<section><slot name="actions" /><slot /></section>' },
        EmptyState: {
          props: ['description'],
          template: '<p class="empty">{{ description }}<slot name="actions" /></p>',
        },
        PitchDisplay: true,
        PlayerDetailDialog: true,
        QSelect: true,
        QBtn: { template: '<button class="retry" />' },
        QSpinnerDots: true,
        QToggle: true,
      },
    },
  })
const pitch = (wrapper) => wrapper.findComponent({ name: 'PitchDisplay' })
const starters = (wrapper) => Object.values(pitch(wrapper).props('players')).map((p) => p.name)
const choosePerformers = async (wrapper) => {
  await wrapper.findAll('.segmented__option')[1].trigger('click')
  await flushPromises()
}

describe('WorldXiWidget', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setActivePinia(createPinia())
    const store = usePlayerStore()
    store.currentDatasetId = 'save'
    store.allPlayers = PLAYERS
    api.fetchTopLeagues.mockResolvedValue([{ name: 'Serie A' }])
  })

  it('starts with the best by overall in a 4-3-3, out of all formations', () => {
    const wrapper = mountWidget()
    expect(starters(wrapper)).toEqual(['Best'])
    expect(pitch(wrapper).props('formation')).toEqual(formations['433_wide'].layout)
    const select = wrapper.findComponent({ name: 'QSelect' })
    expect(select.props('options').map(({ value }) => value)).toEqual(Object.keys(formations))
    expect(api.fetchTopLeagues).not.toHaveBeenCalled()
  })

  it('follows the chosen formation', async () => {
    const wrapper = mountWidget()
    wrapper.findComponent({ name: 'QSelect' }).vm.$emit('update:modelValue', '442_classic')
    await flushPromises()
    expect(starters(wrapper)).toHaveLength(2)
  })

  it('turns the cards into Team of the Year cards and back', async () => {
    const wrapper = mountWidget()
    const starter = () => Object.values(pitch(wrapper).props('players'))[0]
    const toggle = wrapper.findComponent({ name: 'QToggle' })
    expect(starter()).toMatchObject({ Overall: 95, sho: 95 })
    expect(starter().cardEdition).toBeUndefined()

    await toggle.vm.$emit('update:modelValue', true)
    expect(starter()).toMatchObject({ name: 'Best', cardEdition: 'toty', Overall: 99 })
    expect(starter().sho).toBeGreaterThan(95)

    // The dialog is about the player, not the special card.
    pitch(wrapper).vm.$emit('player-click', starter())
    await flushPromises()
    expect(wrapper.vm.openedPlayer).toEqual(PLAYERS[0])

    await toggle.vm.$emit('update:modelValue', false)
    expect(starter()).toMatchObject({ Overall: 95, sho: 95 })
  })

  it('switches to the best performers of the top five leagues', async () => {
    const wrapper = mountWidget()
    await choosePerformers(wrapper)
    expect(api.fetchTopLeagues).toHaveBeenCalledWith('save')
    expect(starters(wrapper)).toEqual(['In form'])
    expect(wrapper.text()).toContain('Serie A')
  })

  it('offers another try when the leagues cannot be loaded', async () => {
    api.fetchTopLeagues.mockRejectedValueOnce(new Error('HTTP 503'))
    const wrapper = mountWidget()
    await choosePerformers(wrapper)
    expect(wrapper.find('.empty').text()).toContain('could not be loaded')
    await wrapper.find('.retry').trigger('click')
    await flushPromises()
    expect(starters(wrapper)).toEqual(['In form'])
  })

  it('says so when there are no ratings', async () => {
    usePlayerStore().allPlayers = PLAYERS.map((p) => ({ ...p, performanceStatsNumeric: {} }))
    const wrapper = mountWidget()
    await choosePerformers(wrapper)
    expect(wrapper.find('.empty').text()).toContain('average rating')
  })
})
