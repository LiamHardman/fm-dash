import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clearCareerHistoryCache } from '../../services/careerHistoryService'
import { useSaveImportStore } from '../../stores/saveImportStore'
import CareerTable from './CareerTable.vue'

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

  it('still says when a dataset has no history', async () => {
    fetch.mockResolvedValue({ ok: false, status: 404 })
    await show()
    expect(wrapper.text()).toContain('This import has no career history')
  })
})
