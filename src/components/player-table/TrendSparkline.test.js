import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import TrendSparkline from './TrendSparkline.vue'

const mountTrend = (values) =>
  mount(TrendSparkline, {
    props: { values, end: '2048-06' },
    global: { stubs: { 'q-tooltip': { template: '<i><slot /></i>' } } },
  })
const dots = (wrapper) =>
  wrapper.findAll('circle').map((dot) => [dot.attributes('cx'), dot.attributes('cy')].map(Number))

describe('TrendSparkline', () => {
  it('fills the height with the player’s own range, a dot a month', () => {
    const wrapper = mountTrend([71.4, 71.4, 72, 73, 73.4, 74])
    const points = dots(wrapper)
    expect(points).toHaveLength(6)
    expect(points[0]).toEqual([4, 24])
    expect(points[5]).toEqual([91, 4])
    const steps = points.slice(1).map(([x], i) => x - points[i][0])
    for (const step of steps) expect(step).toBeCloseTo(17.4)
    expect(wrapper.find('polyline').attributes('points').split(' ')).toHaveLength(6)
    const text = 'Overall 71.4 to 74 (+2.6), Jan 2048 to Jun 2048'
    expect(wrapper.find('[role="img"]').attributes('aria-label')).toBe(text)
    expect(wrapper.text()).toBe(text)
  })

  it('draws a flat line halfway up for a player without change', () => {
    const wrapper = mountTrend([68, 68, 68])
    expect(dots(wrapper).map(([, y]) => y)).toEqual([14, 14, 14])
    expect(wrapper.text()).toBe('Overall 68, no change, Apr 2048 to Jun 2048')
  })

  it('shows one month as a dot, without a line', () => {
    const wrapper = mountTrend([68])
    expect(dots(wrapper)).toEqual([[91, 14]])
    expect(wrapper.find('polyline').exists()).toBe(false)
    expect(wrapper.text()).toBe('Overall 68 in Jun 2048, with no earlier months to compare')
  })

  it('shows nothing for a player without history', () => {
    expect(mountTrend(undefined).find('svg').exists()).toBe(false)
  })
})
