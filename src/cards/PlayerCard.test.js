import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { FAMILY_PRESENTATIONS, resolveEdition } from './editions.mjs'
import { cardPngBlob } from './export-png.mjs'
import PlayerCard from './PlayerCard.vue'

vi.mock('./export-png.mjs', () => ({ cardPngBlob: vi.fn(async () => 'png') }))
vi.mock('./images.mjs', () => ({ prepareCardImages: vi.fn(async (images) => images) }))

const show = async (props) => {
  const card = mount(PlayerCard, {
    props: { player: { name: 'Saka' }, idPrefix: 'test', ...props },
  })
  await flushPromises()
  return card
}
const artworkOf = (root) => root.querySelector('[data-layer="artwork"]').getAttribute('href')

beforeEach(() => cardPngBlob.mockClear())

it.each(FAMILY_PRESENTATIONS)(
  'shows the light $edition artwork (rare: $rare) and downloads the master',
  async (props) => {
    const { artwork, master } = resolveEdition(props)
    expect(artwork).toMatch(/\.webp$/)
    expect(master).toMatch(/\.png$/)
    const card = await show(props)
    expect(artworkOf(card.element)).toBe(artwork)
    await card.vm.exportPng()
    expect(artworkOf(cardPngBlob.mock.calls[0][0])).toBe(master)
  }
)

it('uses the master when the card is only exported, and custom artwork as it is', async () => {
  const hidden = await show({ edition: 'icon', exportOnly: true })
  await hidden.vm.exportPng()
  expect(artworkOf(cardPngBlob.mock.calls[0][0])).toBe(resolveEdition({ edition: 'icon' }).master)
  const custom = await show({ edition: 'icon', artwork: '/mine.png' })
  await custom.vm.exportPng()
  expect(artworkOf(cardPngBlob.mock.calls[1][0])).toBe('/mine.png')
})
