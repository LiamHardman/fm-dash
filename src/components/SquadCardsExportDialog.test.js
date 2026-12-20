import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import SquadCardsExportDialog from './SquadCardsExportDialog.vue'

const exportPng = vi.hoisted(() => vi.fn())
const zipped = vi.hoisted(() => [])
vi.mock('../utils/squadCardExport', async (importOriginal) => {
  const actual = await importOriginal()
  return {
    ...actual,
    zipPngs: (files) => {
      zipped.push(files.map((file) => file.name))
      return actual.zipPngs(files)
    },
  }
})
vi.mock('./PlayerCards.vue', () => ({
  default: defineComponent({
    props: { player: Object },
    setup(props, { expose }) {
      expose({ exportPng: () => exportPng(props.player) })
      return () => h('div')
    },
  }),
}))

// jsdom's Blob has no arrayBuffer(); the dialog only needs the bytes back.
const pngOf = (name) => ({ arrayBuffer: async () => new TextEncoder().encode(name).buffer })
const stubs = {
  QDialog: { props: ['modelValue'], template: '<div v-if="modelValue"><slot /></div>' },
  QCard: { template: '<div><slot /></div>' },
  QCardSection: { template: '<div><slot /></div>' },
  QCardActions: { template: '<div><slot /></div>' },
  QBtn: {
    props: ['label'],
    emits: ['click'],
    template: '<button @click="$emit(\'click\')">{{ label }}</button>',
  },
  QIcon: true,
  QSpinner: true,
  QLinearProgress: true,
}
const players = ['Ann', 'Bo', 'Cy', 'Di', 'Ed'].map((name, uid) => ({ uid, name }))

describe('SquadCardsExportDialog', () => {
  let zips

  beforeEach(() => {
    zips = []
    zipped.length = 0
    exportPng.mockReset()
    URL.createObjectURL = vi.fn((blob) => {
      if (blob.type === 'application/zip') zips.push(blob)
      return 'blob:test'
    })
    URL.revokeObjectURL = vi.fn()
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  })
  afterEach(() => vi.restoreAllMocks())

  const run = async (job) => {
    const wrapper = mount(SquadCardsExportDialog, { props: { job: null }, global: { stubs } })
    await wrapper.setProps({ job })
    for (let i = 0; i < 20; i++) {
      await flushPromises()
      await new Promise((resolve) => setTimeout(resolve))
    }
    return wrapper
  }

  it('exports every player in table order, in parallel, and downloads one ZIP', async () => {
    let active = 0
    let peak = 0
    exportPng.mockImplementation(async (player) => {
      peak = Math.max(peak, ++active)
      await new Promise((resolve) => setTimeout(resolve, (5 - player.uid) * 3))
      active--
      return pngOf(player.name)
    })
    const wrapper = await run({ players, zipName: 'Everton 2026 All.zip' })

    expect(peak).toBeGreaterThan(1)
    expect(zips).toHaveLength(1)
    // Cards finish out of order (later players are quicker) but are zipped in table order.
    expect(zipped).toEqual([players.map((p) => p.name)])
    expect(wrapper.text()).toContain('5 of 5 cards')
    expect(wrapper.text()).toContain('Everton 2026 All.zip has been downloaded.')
  })

  it('reports cards that fail and still downloads the rest', async () => {
    exportPng.mockImplementation(async (player) => {
      if (player.name === 'Cy') throw new Error('no image')
      return pngOf(player.name)
    })
    const wrapper = await run({ players, zipName: 'x.zip' })
    expect(zipped).toEqual([['Ann', 'Bo', 'Di', 'Ed']])
    expect(wrapper.text()).toContain('1 could not be exported: Cy')
  })

  it('stops without downloading when cancelled', async () => {
    exportPng.mockImplementation(async (player) => {
      await new Promise((resolve) => setTimeout(resolve, 5))
      return pngOf(player.name)
    })
    const wrapper = mount(SquadCardsExportDialog, { props: { job: null }, global: { stubs } })
    await wrapper.setProps({ job: { players, zipName: 'x.zip' } })
    await wrapper.find('button').trigger('click')
    for (let i = 0; i < 20; i++) {
      await flushPromises()
      await new Promise((resolve) => setTimeout(resolve, 2))
    }
    expect(zips).toHaveLength(0)
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(exportPng.mock.calls.length).toBeLessThan(players.length)
  })
})
