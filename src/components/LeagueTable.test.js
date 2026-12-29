import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import LeagueTable from './LeagueTable.vue'

const row = (club, home, away, points, extra = {}) => {
  const all = home.map((n, i) => n + away[i])
  if (points !== undefined) all[6] = points
  return { club, all, home, away, ...extra }
}
const A = row('Roma', [1, 1, 0, 0, 3, 0, 3], [1, 0, 0, 1, 0, 1, 0])
const B = row('Lazio', [1, 0, 0, 1, 1, 4, 0], [1, 1, 0, 0, 2, 0, 3], 2, { reserves: true })

const show = (phases) =>
  mount(LeagueTable, {
    props: { league: { name: 'Serie A', phases } },
    global: { stubs: { QBtnToggle: { name: 'QBtnToggle', template: '<i />' } } },
  })
const cells = (wrapper) =>
  wrapper.findAll('tbody tr').map((tr) => tr.findAll('td, th').map((cell) => cell.text()))

describe('LeagueTable', () => {
  it('shows the overall table in the order of the game', () => {
    const wrapper = show([[[A, B]]])
    expect(cells(wrapper)).toEqual([
      ['1', 'Roma', '2', '1', '0', '1', '3', '1', '+2', '3'],
      ['2', 'Lazio (reserves)', '2', '1', '0', '1', '3', '4', '-1', '2'],
    ])
    expect(wrapper.find('h3').exists()).toBe(false)
  })

  it('orders the home and away tables by points', async () => {
    const wrapper = show([[[A, B]]])
    await wrapper.findComponent({ name: 'QBtnToggle' }).vm.$emit('update:modelValue', 'away')
    expect(cells(wrapper).map((r) => r[1])).toEqual(['Lazio (reserves)', 'Roma'])
  })

  it('shows the groups of a split league first', () => {
    const wrapper = show([[[A, B]], [[A], [B]]])
    expect(wrapper.findAll('h3').map((h) => h.text())).toEqual([
      'After the split – Group 1',
      'After the split – Group 2',
      'Before the split',
    ])
  })

  it('opens a first team', async () => {
    const wrapper = show([[[A, B]]])
    await wrapper.find('button').trigger('click')
    expect(wrapper.emitted('select-team')).toEqual([[{ name: 'Roma' }]])
  })
})
