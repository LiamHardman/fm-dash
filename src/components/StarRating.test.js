import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import StarRating from './StarRating.vue'

/** Each star as its base tier, then what covers it: "silver+gold/2" is half gold over silver. */
function starsOf(props) {
  const wrapper = mount(StarRating, {
    props,
    global: { stubs: { QIcon: { props: ['name'], template: '<i />' } } },
  })
  const tierOf = (icon) =>
    icon
      .classes()
      .find((c) => /^star-(gold|silver|empty)$/.test(c))
      .slice(5)
  const stars = wrapper.findAll('.star').map((star) => {
    const [base, fill] = star.findAll('i')
    if (!fill) return tierOf(base)
    return `${tierOf(base)}+${tierOf(fill)}${fill.classes('star-fill--half') ? '/2' : ''}`
  })
  return { stars, title: wrapper.attributes('title') }
}

describe('StarRating', () => {
  it('shows plain ratings in gold, out of five', () => {
    expect(starsOf({ stars: 2.5 })).toEqual({
      stars: ['empty+gold', 'empty+gold', 'empty+gold/2', 'empty', 'empty'],
      title: '2.5 / 5',
    })
  })

  it('shows the lower half of a tiered rating in silver', () => {
    expect(starsOf({ stars: 1.5, tiered: true })).toEqual({
      stars: ['empty+silver', 'empty+silver/2', 'empty', 'empty', 'empty'],
      title: '1.5 / 5 silver stars',
    })
    expect(starsOf({ stars: 5, tiered: true }).stars).toEqual(Array(5).fill('empty+silver'))
  })

  it('covers the silver stars with gold ones above five', () => {
    expect(starsOf({ stars: 6.5, tiered: true })).toEqual({
      stars: ['silver+gold', 'silver+gold/2', 'silver', 'silver', 'silver'],
      title: '1.5 / 5 gold stars',
    })
    expect(starsOf({ stars: 10, tiered: true }).stars).toEqual(Array(5).fill('silver+gold'))
  })

  it('shows no stars where there is no rating', () => {
    expect(starsOf({ stars: 0, tiered: true })).toEqual({
      stars: Array(5).fill('empty'),
      title: 'Not rated',
    })
  })
})
