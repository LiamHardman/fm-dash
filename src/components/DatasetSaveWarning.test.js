import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { Quasar } from 'quasar'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { usePlayerStore } from '../stores/playerStore'
import { useSaveImportStore } from '../stores/saveImportStore'
import DatasetSaveWarning from './DatasetSaveWarning.vue'

const exportPlayersToCSV = vi.hoisted(() => vi.fn())
vi.mock('../utils/csvExport', () => ({ exportPlayersToCSV }))

let statuses
let wrapper
const requested = []

function mountFor(id) {
  usePlayerStore().setCurrentDatasetId(id)
  wrapper = mount(DatasetSaveWarning, {
    global: { plugins: [[Quasar, {}]], stubs: { QBtn: false, QIcon: true } },
  })
}

const alert = () => wrapper.find('[role="alert"]')

beforeEach(() => {
  vi.useFakeTimers()
  setActivePinia(createPinia())
  requested.length = 0
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url) => {
      requested.push(url)
      const next = statuses.length > 1 ? statuses.shift() : statuses[0]
      if (next instanceof Error) throw next
      if (typeof next === 'number') return { ok: false, status: next }
      return { ok: true, status: 200, json: async () => ({ status: next }) }
    })
  )
})

afterEach(() => {
  wrapper?.unmount()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('DatasetSaveWarning', () => {
  it('warns when a pending save fails', async () => {
    statuses = ['pending', new Error('offline'), 503, 'failed']
    mountFor('d1')
    await flushPromises()
    expect(alert().exists()).toBe(false)
    for (let i = 0; i < 3; i++) await vi.advanceTimersByTimeAsync(3000)
    expect(alert().text()).toContain('could not be stored')
    await vi.advanceTimersByTimeAsync(30000)
    expect(requested).toHaveLength(4)
    expect(requested[0]).toContain('/api/dataset-status/d1')
  })

  it.each([['saved'], ['partial'], [404]])(
    'stays quiet and stops asking after %s',
    async (status) => {
      statuses = [status]
      mountFor('d1')
      await vi.advanceTimersByTimeAsync(30000)
      expect(alert().exists()).toBe(false)
      expect(requested).toHaveLength(1)
    }
  )

  it('checks again when a save import completes under the same id', async () => {
    statuses = ['partial', 'failed']
    mountFor('d1')
    await flushPromises()
    useSaveImportStore().completedVersion++
    await flushPromises()
    expect(alert().exists()).toBe(true)
  })

  it('clears the warning when another dataset is opened, and can be dismissed', async () => {
    statuses = ['failed', 'saved', 'failed']
    mountFor('d1')
    await flushPromises()
    expect(alert().exists()).toBe(true)
    usePlayerStore().setCurrentDatasetId('d2')
    await flushPromises()
    expect(alert().exists()).toBe(false)
    usePlayerStore().setCurrentDatasetId('d1')
    await flushPromises()
    await wrapper.find('[aria-label="Dismiss"]').trigger('click')
    expect(alert().exists()).toBe(false)
  })

  it('offers a download of the unsaved dataset', async () => {
    statuses = ['failed']
    mountFor('d1')
    await flushPromises()
    await wrapper.find('.dataset-save-warning__download').trigger('click')
    expect(exportPlayersToCSV).toHaveBeenCalledWith('d1', 'csv')
  })
})
