import { mount } from '@vue/test-utils'
import { Quasar } from 'quasar'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { summaryOf } from '../../testing/datasetSummary'
import { statGroupsOf } from '../../utils/statCatalogue'
import RangeFields from './RangeFields.vue'
import StatFilterPanel from './StatFilterPanel.vue'

const groups = statGroupsOf(
  summaryOf([
    {
      Overall: 70,
      attributes: { Fin: '12', Pac: '9' },
      hiddenAttributes: { Dirtiness: 10 },
      performanceStatsNumeric: { 'xG/90': 0.4 },
    },
  ]),
  { showHidden: true }
)
const mountPanel = (filters = {}) =>
  mount(StatFilterPanel, {
    props: { groups, filters },
    global: { plugins: [[Quasar, {}]], stubs: { QSlider: true, QBtn: true } },
  })
const listed = (wrapper) =>
  wrapper.findAll('.stat-row__name').map((name) => name.attributes('title'))

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

describe('StatFilterPanel', () => {
  it.each([
    ['fini', ['Finishing']],
    ['xg', ['Expected goals per 90']],
    ['dirt', ['Dirtiness']],
    ['technical', ['Finishing']],
    ['nothing', []],
  ])('finds %j', async (text, expected) => {
    const wrapper = mountPanel()
    expect(listed(wrapper)).toEqual(['Overall'])
    await wrapper.find('input[type=search]').setValue(text)
    expect(listed(wrapper)).toEqual(expected)
  })

  it('opens the groups that are in use', () => {
    expect(listed(mountPanel({ minFin: 12 }))).toEqual(['Overall', 'Finishing'])
  })

  it('sets a bound once typing pauses, and removes it when emptied', async () => {
    const wrapper = mountPanel()
    const input = wrapper.find('.stat-row__value')
    // Not setValue(), which also triggers the change event of leaving the field.
    const type = (value) => {
      input.element.value = value
      return input.trigger('input')
    }
    await type('8')
    await type('80')
    vi.runAllTimers()
    expect(wrapper.emitted('set')).toEqual([['minOverall', 80]])
    await wrapper.setProps({ filters: { minOverall: 80 } })
    await type('')
    vi.runAllTimers()
    expect(wrapper.emitted('set')[1]).toEqual(['minOverall', null])
  })
})

it('keeps both ends of a range typed in quick succession', async () => {
  const wrapper = mount(RangeFields, { props: { label: 'age' } })
  const [min, max] = wrapper.findAll('input')
  await min.setValue('18')
  await max.setValue('23')
  vi.runAllTimers()
  expect(wrapper.emitted('change')).toEqual([[{ min: 18, max: 23 }]])
})
