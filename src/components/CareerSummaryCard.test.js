import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import CareerHistoryDialog from './CareerHistoryDialog.vue'
import CareerSummaryCard from './CareerSummaryCard.vue'

vi.mock('../services/careerHistoryService.js', () => ({ fetchCareerHistory: vi.fn() }))
vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => ({ screen: { lt: { sm: false } } }),
}))

import { fetchCareerHistory } from '../services/careerHistoryService.js'

const slot = { template: '<div><slot /></div>' }
const stubs = {
  QCard: { template: '<div v-bind="$attrs"><slot /></div>', inheritAttrs: false },
  QCardSection: slot,
  QList: slot,
  QItem: slot,
  QItemSection: slot,
  QItemLabel: slot,
  QIcon: true,
  QSpace: true,
  QBtn: true,
  QDialog: {
    props: ['modelValue'],
    template: '<div v-if="modelValue" class="dialog"><slot /></div>',
  },
  QMarkupTable: { template: '<table><slot /></table>' },
}

const seasons = [
  {
    year: 2045,
    club: 'Levski Karlovo',
    teamSlot: 1,
    apps: 30,
    subs: 2,
    goals: 12,
    assists: 6,
    minutes: 2800,
    ratingSum: 2240,
    rated: 32,
  },
  {
    year: 2046,
    club: 'Levski Karlovo',
    teamSlot: 1,
    apps: 0,
    subs: 0,
    goals: 0,
    assists: 0,
    minutes: 0,
    ratingSum: 0,
    rated: 0,
  },
  {
    year: 0,
    current: true,
    club: 'CSKA 1948',
    teamSlot: 1,
    apps: 14,
    subs: 0,
    goals: 5,
    assists: 1,
    minutes: 1260,
    ratingSum: 1000,
    rated: 14,
  },
]

const mountCard = (props = { datasetId: 'ds', playerUid: 7, playerName: 'Bruno' }) =>
  mount(CareerSummaryCard, { props, global: { stubs, directives: { closePopup: {} } } })

describe('CareerSummaryCard', () => {
  beforeEach(() => {
    fetchCareerHistory.mockReset()
  })

  it('renders nothing for a Dataset without career history', async () => {
    fetchCareerHistory.mockResolvedValue(null)
    const card = mountCard()
    await flushPromises()
    expect(card.text()).toBe('')
  })

  it('renders nothing when the request fails', async () => {
    fetchCareerHistory.mockImplementation(async () => {
      throw new Error('down')
    })
    const card = mountCard()
    await flushPromises()
    expect(card.text()).toBe('')
  })

  it('shows club career totals and clubs, newest first', async () => {
    fetchCareerHistory.mockResolvedValue(seasons)
    const card = mountCard()
    await flushPromises()
    expect(fetchCareerHistory).toHaveBeenCalledWith('ds', 7)
    expect(card.find('[data-total="appearances"]').text()).toContain('44 (2)')
    expect(card.find('[data-total="goals"]').text()).toContain('17')
    expect(card.find('[data-total="rating"]').text()).toContain('7.04')
    const clubs = card.findAll('.career-club-name').map((c) => c.text())
    expect(clubs).toEqual(['CSKA 1948', 'Levski Karlovo'])
  })

  it('opens the season-by-season breakdown on click and on Enter', async () => {
    fetchCareerHistory.mockResolvedValue(seasons)
    const card = mountCard()
    await flushPromises()
    expect(card.find('.dialog').exists()).toBe(false)
    await card.find('.career-summary-card').trigger('click')
    const rows = card.findAll('[data-row="season"]')
    expect(rows.map((r) => r.find('td').text())).toEqual(['Current', '2046/47', '2045/46'])
    expect(rows[1].classes()).toContain('career-row-empty')
    expect(card.find('[data-row="total"]').text()).toContain('44 (2)')

    card.findComponent(CareerHistoryDialog).vm.$emit('update:modelValue', false)
    await card.vm.$nextTick()
    expect(card.find('.dialog').exists()).toBe(false)
    await card.find('.career-summary-card').trigger('keydown', { key: 'Enter' })
    expect(card.find('.dialog').exists()).toBe(true)
  })

  it('drops a stale response when the player changes', async () => {
    let resolveFirst
    fetchCareerHistory.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveFirst = resolve
        })
    )
    fetchCareerHistory.mockResolvedValueOnce(null)
    const card = mountCard()
    await card.setProps({ playerUid: 8 })
    await flushPromises()
    resolveFirst(seasons)
    await flushPromises()
    expect(card.text()).toBe('')
  })
})
