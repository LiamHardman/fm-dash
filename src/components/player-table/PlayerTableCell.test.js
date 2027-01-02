import { shallowMount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import PlayerTableCell from './PlayerTableCell.vue'
import StatGauge from './StatGauge.vue'

vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => ({ dark: { isActive: false } }),
}))

const mountCell = (player, column, displayValue) =>
  shallowMount(PlayerTableCell, {
    props: {
      player,
      column,
      displayValue,
      getUnifiedRatingClass: () => '',
      getTotalStatsRatingClass: () => '',
      getValueScoreClass: () => '',
      getMoneyClass: () => '',
      formatDisplayCurrency: (amount) => `£${amount}`,
      onFlagError: () => {},
    },
  })

describe('PlayerTableCell', () => {
  const value = {
    name: 'transfer_value',
    field: 'transfer_value',
    sortField: 'transferValueAmount',
  }

  it('shows a dash, not £0, for a value the save does not give', () => {
    expect(mountCell({ transfer_value: '', transferValueAmount: 0 }, value).text()).toBe('–')
    expect(mountCell({ transfer_value: '£0', transferValueAmount: 0 }, value).text()).toBe('£0')
  })

  it('explains the wage a free agent may ask for, and no other', () => {
    const wage = { name: 'wage', field: 'wage', sortField: 'wageAmount' }
    const hint = (text) =>
      mountCell({ wage: text, wageAmount: 950 }, wage).find('.money-value').attributes('title')
    expect(hint('~£950 p/w')).toContain('likely to ask for')
    expect(hint('£950 p/w')).toBeUndefined()
  })

  it('shows the month a loan ends', () => {
    const column = { name: 'loanEnd', field: 'loanEnd' }
    expect(mountCell({ loanEnd: '2049-05-31' }, column).text()).toBe('May 2049')
    expect(mountCell({}, column).text()).toBe('–')
  })

  it('shows the time left on a contract, and when it ends', () => {
    const column = { name: 'contract', field: 'contractEnd' }
    const cell = mountCell({ contractEnd: '2050-06-30', contractDays: 365 }, column)
    expect(cell.text()).toBe('12 mo')
    expect(cell.find('span').attributes('title')).toBe('Ends Jun 2050')
    expect(mountCell({ contractEnd: '2050-06-30' }, column).text()).toBe('0 days')
    expect(mountCell({}, column).text()).toBe('–')
  })

  it('dims the rings of stats but not of Overall', () => {
    const quiet = (column) => mountCell({}, column, 60).findComponent(StatGauge).props('quiet')
    expect(quiet({ name: 'PAC', isFifaStat: true })).toBe(true)
    expect(quiet({ name: 'Overall', isOverallStat: true })).toBe(false)
  })
})
