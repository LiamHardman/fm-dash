import { shallowMount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { CATEGORIES } from '../config/categories'
import ExplorerView from './ExplorerView.vue'
import PerformanceScatter from './PerformanceScatter.vue'
import PlayerSummary from './PlayerSummary.vue'

const defending = CATEGORIES.find(({ id }) => id === 'defending')
const goalkeeping = CATEGORIES.find(({ id }) => id === 'goalkeeping')
const player = (name, stats) => ({
  UID: name,
  name,
  performanceStatsNumeric: { Mins: 900, ...stats },
})
const mountWith = (category, players) =>
  shallowMount(ExplorerView, {
    props: { category, players },
    global: { stubs: { 'q-select': true } },
  })

describe('ExplorerView', () => {
  it('starts on the first chart that the import has the stats for', () => {
    const wrapper = mountWith(defending, [player('a', { 'Tck/90': 2, 'Tck R': 70 })])
    expect(wrapper.findComponent(PerformanceScatter).props('chart').title).toBe(
      'Tackles against tackle rate'
    )
  })

  it('shows the leader until a listed player is selected', async () => {
    const players = [player('a', { 'Sv %': 70 }), player('b', { 'Sv %': 80 })]
    const wrapper = mountWith(goalkeeping, players)
    const shown = () => wrapper.findComponent(PlayerSummary).props('player').name
    expect(shown()).toBe('b')
    await wrapper.setProps({ selected: players[0] })
    expect(shown()).toBe('a')
    await wrapper.setProps({ players: [players[1]] })
    expect(shown()).toBe('b')
  })
})
