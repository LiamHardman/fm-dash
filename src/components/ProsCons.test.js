import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ProsCons from './ProsCons.vue'

function show(percentiles) {
  const wrapper = mount(ProsCons, {
    props: { player: { performancePercentiles: { Global: percentiles } } },
    global: { stubs: { QIcon: true } },
  })
  const texts = (selector) =>
    wrapper
      .findAll(selector)
      .map((item) => item.findAll('.category-name, .percentile-value, .attribute-value'))
      .map((parts) => parts.map((part) => part.text()).join(' '))
  return { pros: texts('.pro-item'), cons: texts('.con-item') }
}

// The server's percentiles: 100 is always best.
describe('ProsCons', () => {
  it('counts fouling and conceding little as pros', () => {
    expect(show({ Fls: 95, 'Con/90': 92 })).toEqual({
      pros: ['Fouls 5 Very Low', 'GK Team Impact 8 Very Low'],
      cons: [],
    })
  })

  it('counts fouling and conceding a lot as cons', () => {
    expect(show({ Fls: 5, 'Con/90': 8 })).toEqual({
      pros: [],
      cons: ['Fouls 95 Very High', 'GK Team Impact 92 Very High'],
    })
  })

  it('counts clean sheets and goals as pros, and leaves out missing stats', () => {
    expect(show({ 'Cln/90': 90, 'Gls/90': 80, 'Sv %': -1 })).toEqual({
      pros: ['GK Team Impact 90 Very Strong', 'Goal Scoring 80 Strong'],
      cons: [],
    })
  })
})
