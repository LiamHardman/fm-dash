import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { Notify } from 'quasar'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'
import { useCardExportStore } from '../stores/cardExportStore'
import { lazyCardExportBar } from './lazyCardExportBar'

vi.mock('quasar', () => ({ Notify: { create: vi.fn() } }))

const Bar = { render: () => h('div', 'the bar') }
const job = { players: [{ uid: 1, name: 'Ann' }], zipName: 'x.zip' }

describe('lazyCardExportBar', () => {
  let store

  beforeEach(() => {
    vi.useFakeTimers()
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.spyOn(console, 'warn').mockImplementation(() => {})
    Notify.create.mockClear()
    setActivePinia(createPinia())
    store = useCardExportStore()
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  const mountApp = (loader) => {
    const CardExportBar = lazyCardExportBar(loader)
    return mount({ render: () => (store.active ? h(CardExportBar) : null) })
  }
  const settle = async () => {
    await flushPromises()
    await vi.advanceTimersByTimeAsync(1000)
    await flushPromises()
  }

  it('retries a failed download without ending the export', async () => {
    const loader = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValue(Bar)
    const wrapper = mountApp(loader)
    store.start(job)
    await settle()
    expect(wrapper.text()).toBe('the bar')
    expect(store.active).toBe(true)
    expect(Notify.create).not.toHaveBeenCalled()
  })

  it('ends the export and says so when the bar cannot be downloaded, and can start again', async () => {
    const loader = vi.fn().mockRejectedValue(new Error('404'))
    const wrapper = mountApp(loader)
    store.start(job)
    await settle()
    expect(loader).toHaveBeenCalledTimes(2)
    expect(store.active).toBe(false)
    expect(Notify.create).toHaveBeenCalledOnce()

    loader.mockResolvedValue(Bar)
    expect(store.start(job)).toBe(true)
    await settle()
    expect(wrapper.text()).toBe('the bar')
  })
})
