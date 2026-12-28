import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clearCareerHistoryCache } from '../../services/careerHistoryService'
import { useSaveImportStore } from '../../stores/saveImportStore'
import CareerTable from './CareerTable.vue'

const $q = vi.hoisted(() => ({ screen: { width: 1440 } }))
vi.mock('quasar', async (importOriginal) => ({
  ...(await importOriginal()),
  useQuasar: () => $q,
}))

const season = {
  year: 2050,
  club: 'Montana',
  teamSlot: 1,
  apps: 35,
  subs: 0,
  goals: 5,
  assists: 8,
  minutes: 2932,
  ratingSum: 2677,
  rated: 38,
}

describe('CareerTable during a save import', () => {
  let wrapper
  let saveImport
  const show = () => {
    wrapper = mount(CareerTable, {
      props: { datasetId: 'ds', uid: 7 },
      global: { stubs: { QSkeleton: { template: '<i class="skeleton" />' } } },
    })
    return flushPromises()
  }

  beforeEach(() => {
    setActivePinia(createPinia())
    clearCareerHistoryCache()
    saveImport = useSaveImportStore()
    globalThis.fetch = vi.fn(async () => ({
      ok: true,
      status: 200,
      json: async () => ({ seasons: [season] }),
    }))
  })
  afterEach(() => wrapper.unmount())

  it('shows a skeleton until the history lands, then the seasons', async () => {
    saveImport.careerHistory.ds = 'pending'
    await show()
    expect(wrapper.find('.skeleton').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('no career history')
    // Another player opened meanwhile doesn't ask either.
    await wrapper.setProps({ uid: 8 })
    expect(fetch).not.toHaveBeenCalled()

    saveImport.careerHistory.ds = 'ready'
    await flushPromises()
    expect(wrapper.find('.skeleton').exists()).toBe(false)
    expect(wrapper.findAll('[data-row="season"]')).toHaveLength(1)
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('says when the history did not finish importing', async () => {
    fetch.mockResolvedValue({ ok: false, status: 404 })
    saveImport.careerHistory.ds = 'pending'
    await show()
    saveImport.careerHistory.ds = 'failed'
    await flushPromises()
    expect(wrapper.text()).toContain("didn't finish importing")
  })

  it("shows the team's careers at once, and waits for those of other players", async () => {
    const teamOnly = { ok: true, status: 200, json: async () => ({ seasons: [], teamOnly: true }) }
    saveImport.careerHistory.ds = 'team'
    await show()
    expect(wrapper.findAll('[data-row="season"]')).toHaveLength(1)

    fetch.mockResolvedValueOnce(teamOnly)
    await wrapper.setProps({ uid: 8 })
    await flushPromises()
    expect(wrapper.text()).toContain('still importing')
    saveImport.careerHistory.ds = 'ready'
    await flushPromises()
    expect(wrapper.findAll('[data-row="season"]')).toHaveLength(1)
  })

  it("says when only the team's careers were imported", async () => {
    fetch.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ seasons: [], teamOnly: true }),
    })
    await show()
    expect(wrapper.text()).toContain('only imported for your team')
    expect(wrapper.text()).not.toContain('No seasons on record')
  })

  it('still says when a dataset has no history', async () => {
    fetch.mockResolvedValue({ ok: false, status: 404 })
    await show()
    expect(wrapper.text()).toContain('This import has no career history')
  })
})

describe('CareerDetailDialog', () => {
  const slot = { template: '<div><slot /></div>' }
  let wrapper
  const stats = (extra) => ({ shots: 20, advancedMinutes: 900, interceptions: 30, ...extra })
  const played = { ...season, apps: 10, minutes: 900, goals: 3, stats: stats() }
  const open = async (seasons) => {
    setActivePinia(createPinia())
    clearCareerHistoryCache()
    globalThis.fetch = vi.fn(async () => ({
      ok: true,
      status: 200,
      json: async () => ({ seasons }),
    }))
    wrapper = mount(CareerTable, {
      props: { datasetId: 'ds', uid: 7, name: 'Ivan Petrov' },
      global: {
        mocks: { $q },
        stubs: { QDialog: slot, QCard: slot, QBtn: true, QIcon: true, QSkeleton: true },
        directives: { closePopup: {} },
      },
    })
    await flushPromises()
    await wrapper.find('.career-table').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('.career-detail').exists()).toBe(true))
  }
  const press = (label) =>
    wrapper
      .findAll('.career-detail button')
      .find((b) => b.text() === label)
      .trigger('click')
  const table = () =>
    wrapper
      .findAll('[data-row="season-detail"], [data-row="all-time"]')
      .map((row) => row.findAll('th, td').map((cell) => cell.text()))
  const column = (name) => {
    const at = wrapper.findAll('.career-detail thead th').findIndex((th) => th.text() === name)
    return table().map((cells) => cells[at])
  }
  afterEach(() => wrapper.unmount())

  it('opens from the career table with every season and the all-time figures', async () => {
    await open([
      played,
      { ...played, year: 2051, goals: 6, minutes: 1800, stats: stats({ shots: 10 }) },
      { ...played, year: 2051, international: true, club: '', goals: 1 },
    ])
    // Internationals are not in the career table.
    expect(wrapper.findAll('[data-row="season"]')).toHaveLength(2)
    expect(column('Season')).toEqual(['2051/52', '2050/51', 'All time'])
    expect(column('Goals')).toEqual(['6', '3', '9'])

    await press('Attacking')
    expect(column('Shots')).toEqual(['10', '20', '30'])
    expect(column('Conversion')).toEqual(['60%', '15%', '30%'])
    await press('Defending')
    await press('Per 90')
    // Over the 900 minutes that have the advanced stats, not all 1,800.
    expect(column('Interceptions')).toEqual(['3.00', '3.00', '3.00'])

    await press('International')
    await press('General')
    await press('Totals')
    expect(column('Goals')).toEqual(['1', '1'])
  })

  it('shows a dash for what the game did not keep', async () => {
    await open([
      played,
      { ...played, year: 2051, stats: stats({ advancedMinutes: 0, interceptions: 0 }) },
    ])
    await press('Defending')
    expect(column('Interceptions')).toEqual(['–', '30', '30'])
    expect(wrapper.text()).toContain('A dash means')
  })

  it('says what an import of before is missing', async () => {
    await open([{ ...played, stats: undefined, withFriendlies: true }])
    expect(wrapper.find('.career-table').text()).toContain('With friendlies')
    expect(wrapper.find('.career-detail').text()).toContain('Import it again')
    expect(wrapper.find('.career-detail').text()).not.toContain('Defending')
    expect(column('Goals')).toEqual(['3', '3'])
  })
})
