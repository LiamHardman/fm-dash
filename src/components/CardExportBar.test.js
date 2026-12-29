import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { useCardExportStore } from '../stores/cardExportStore'
import CardExportBar from './CardExportBar.vue'

const exportCard = vi.hoisted(() => vi.fn())
const zipped = vi.hoisted(() => [])
vi.mock('../utils/squadCardExport', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    zipCardImages: (files) => {
      zipped.push(files.map((file) => file.name))
      return actual.zipCardImages(files)
    },
  }
})
vi.mock('./PlayerCards.vue', () => ({
  default: defineComponent({
    props: { player: Object },
    setup(props, { expose }) {
      expose({ exportCard: () => exportCard(props.player) })
      return () => h('div')
    },
  }),
}))

// jsdom's Blob has no arrayBuffer(); the bar only needs the bytes back.
const imageOf = (name) => ({ arrayBuffer: async () => new TextEncoder().encode(name).buffer })
const stubs = {
  QPageSticky: { template: '<div><slot /></div>' },
  QBtn: {
    props: ['label', 'ariaLabel'],
    emits: ['click'],
    template: '<button :aria-label="ariaLabel" @click="$emit(\'click\')">{{ label }}</button>',
  },
  QIcon: true,
  QSpinner: true,
  QLinearProgress: true,
  QTooltip: { template: '<span><slot /></span>' },
}
const players = ['Ann', 'Bo', 'Cy', 'Di', 'Ed'].map((name, uid) => ({ uid, name, age: 20 + uid }))
const settle = async () => {
  for (let i = 0; i < 25; i++) {
    await flushPromises()
    await new Promise((resolve) => setTimeout(resolve, 2))
  }
}

describe('CardExportBar', () => {
  let zips
  let store

  beforeEach(() => {
    setActivePinia(createPinia())
    store = useCardExportStore()
    zips = []
    zipped.length = 0
    exportCard.mockReset()
    URL.createObjectURL = vi.fn((blob) => {
      if (blob.type === 'application/zip') zips.push(blob)
      return 'blob:test'
    })
    URL.revokeObjectURL = vi.fn()
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  })
  afterEach(() => vi.restoreAllMocks())

  const mountBar = () => mount(CardExportBar, { global: { stubs } })

  it('exports every player in parallel and zips them in table order, named with age', async () => {
    let active = 0
    let peak = 0
    exportCard.mockImplementation(async (player) => {
      peak = Math.max(peak, ++active)
      await new Promise((resolve) => setTimeout(resolve, (5 - player.uid) * 3))
      active--
      return imageOf(player.name)
    })
    const wrapper = mountBar()
    store.start({ players, zipName: 'Everton 2026 All.zip', datasetId: 'd1' })
    await settle()

    expect(peak).toBeGreaterThan(1)
    expect(zips).toHaveLength(1)
    // Cards finish out of order (later players are quicker) but are zipped in table order.
    expect(zipped).toEqual([['Ann (20)', 'Bo (21)', 'Cy (22)', 'Di (23)', 'Ed (24)']])
    expect(wrapper.text()).toContain('5 / 5')
    expect(wrapper.text()).toContain('Everton 2026 All.zip has been downloaded.')
    expect(store.active).toBe(true)
    await wrapper.get('[aria-label="Dismiss"]').trigger('click')
    expect(store.active).toBe(false)
  })

  it('refuses a second export while one is running', () => {
    expect(store.start({ players, zipName: 'a.zip' })).toBe(true)
    expect(store.start({ players, zipName: 'b.zip' })).toBe(false)
    expect(store.job.zipName).toBe('a.zip')
  })

  it('reports cards that fail and still downloads the rest', async () => {
    exportCard.mockImplementation(async (player) => {
      if (player.name === 'Cy') throw new Error('no image')
      return imageOf(player.name)
    })
    const wrapper = mountBar()
    store.start({ players, zipName: 'x.zip' })
    await settle()
    expect(zipped).toEqual([['Ann (20)', 'Bo (21)', 'Di (23)', 'Ed (24)']])
    expect(wrapper.text()).toContain('Could not be exported: Cy')
  })

  it('stops without downloading when cancelled, and clears the export', async () => {
    exportCard.mockImplementation(async (player) => {
      await new Promise((resolve) => setTimeout(resolve, 5))
      return imageOf(player.name)
    })
    const wrapper = mountBar()
    store.start({ players, zipName: 'x.zip' })
    await flushPromises()
    await wrapper.get('button').trigger('click')
    await settle()
    expect(zips).toHaveLength(0)
    expect(store.active).toBe(false)
    expect(exportCard.mock.calls.length).toBeLessThan(players.length)
  })
})
