import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { Quasar } from 'quasar'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, onMounted, onUnmounted, onUpdated } from 'vue'

vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))

import { statColumn, statForKey } from '../utils/statCatalogue'
import PlayerDataTable from './PlayerDataTable.vue'

// jsdom does not implement it.
Element.prototype.scrollTo = vi.fn()

const counts = { mounted: 0, unmounted: 0, updated: 0 }
const CountingCell = defineComponent({
  props: ['player', 'column', 'displayValue', 'columnMaxValues'],
  setup(props) {
    onMounted(() => counts.mounted++)
    onUnmounted(() => counts.unmounted++)
    onUpdated(() => counts.updated++)
    return () => h('span', `${props.player[props.column.field] ?? ''}`)
  },
})

const player = (uid, Overall) => ({
  uid,
  Overall,
  name: `Player ${uid}`,
  position: 'ST (C)',
  totalStats: 400,
})

let wrapper
async function mountTable(players) {
  wrapper = mount(PlayerDataTable, {
    props: { players, datasetId: 'd1' },
    global: {
      plugins: [[Quasar, {}], createPinia()],
      stubs: {
        QTable: false,
        QTr: false,
        QTd: false,
        QTh: false,
        PlayerTableCell: CountingCell,
        PlayerTablePagination: true,
        PlayerTableContextMenu: true,
        CustomizeListDialog: true,
      },
    },
  })
  await flushPromises()
  Object.assign(counts, { mounted: 0, unmounted: 0, updated: 0 })
}
const rows = () => wrapper.findAll('tr.modern-table-row')
const names = () => rows().map((row) => row.attributes('aria-label').replace(/\D+/, ''))

afterEach(() => wrapper?.unmount())

describe('filtering the player table', () => {
  const all = [player(1, 90), player(2, 80), player(3, 70), player(4, 60)]

  it('keeps the rows of players that still match and unloads only the rest', async () => {
    await mountTable(all)
    expect(names()).toEqual(['1', '2', '3', '4'])
    const kept = rows()[1].element
    const columns = rows()[0].findAll('td').length

    await wrapper.setProps({ players: [all[1], all[3]] })
    await flushPromises()
    expect(names()).toEqual(['2', '4'])
    expect(rows()[0].element).toBe(kept)
    expect(counts).toEqual({ mounted: 0, unmounted: 2 * columns, updated: 0 })
  })

  it('restores every row in sort order when a filter is relaxed, reusing those on screen', async () => {
    await mountTable([all[1], all[3]])
    const kept = rows()[0].element

    await wrapper.setProps({ players: all })
    // The virtual scroller widens its window over the next animation frames.
    await vi.waitFor(() => expect(names()).toEqual(['1', '2', '3', '4']))
    expect(rows()[1].element).toBe(kept)
    expect(counts.updated).toBe(0)
  })

  it('re-renders a kept row whose player object was replaced', async () => {
    await mountTable(all)
    await wrapper.setProps({ players: [{ ...all[0], Overall: 50 }, all[1]] })
    await flushPromises()
    expect(names()).toEqual(['2', '1'])
    expect(rows()[1].text()).toContain('50')
  })

  it('puts the stats being filtered by after the name', async () => {
    await mountTable(all)
    const headers = () =>
      wrapper.findAll('th').map((th) =>
        th
          .text()
          .replace(/arrow_\w+/, '')
          .trim()
      )
    const before = headers()
    await wrapper.setProps({
      statColumns: ['minFin', 'minPAC'].map((key) => statColumn(statForKey(key))),
    })
    expect(headers().slice(0, 3)).toEqual(['Name', 'Finishing', 'PAC'])
    expect(headers()).toHaveLength(before.length + 1)
  })
})

describe('going through the players from the dialog', () => {
  const selected = () => (wrapper.emitted('player-selected') ?? []).map(([{ uid }]) => uid)

  it('selects the next and previous player in sort order, and nobody past the ends', async () => {
    const all = [player(1, 60), player(2, 90), player(3, 70)]
    await mountTable(all)
    await wrapper.vm.openBeside(all[1], 1)
    await wrapper.vm.openBeside(all[0], -1)
    expect(selected()).toEqual([3, 3])
    await wrapper.vm.openBeside(all[1], -1)
    await wrapper.vm.openBeside(all[0], 1)
    await wrapper.vm.openBeside(player(9, 75), 1)
    expect(selected()).toHaveLength(2)
  })

  it('turns the page with the player', async () => {
    const all = Array.from({ length: 60 }, (_, i) => player(i + 1, 99 - i))
    await mountTable(all)
    await wrapper.vm.openBeside(all[49], 1)
    expect(selected()).toEqual([51])
    expect(wrapper.vm.pagination.page).toBe(2)
    await wrapper.vm.openBeside(all[50], -1)
    expect(wrapper.vm.pagination.page).toBe(1)
  })
})
