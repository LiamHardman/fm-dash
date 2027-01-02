import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { FAMILY_PRESENTATIONS, resolveEdition } from './editions.mjs'
import { cardBlob } from './export-card.mjs'
import { prepareCardImages } from './images.mjs'
import PlayerCard from './PlayerCard.vue'

vi.mock('./export-card.mjs', () => ({ cardBlob: vi.fn(async () => 'image') }))
vi.mock('./images.mjs', () => ({ prepareCardImages: vi.fn(async (images) => images) }))

const show = async (props) => {
  const card = mount(PlayerCard, {
    props: { player: { name: 'Saka' }, idPrefix: 'test', ...props },
  })
  await flushPromises()
  return card
}
const artworkOf = (root) => root.querySelector('[data-layer="artwork"]').getAttribute('href')

beforeEach(() => cardBlob.mockClear())

it.each(FAMILY_PRESENTATIONS)(
  'shows the light $edition artwork (rare: $rare) and downloads the master',
  async (props) => {
    const { artwork, master } = resolveEdition(props)
    expect(artwork).toMatch(/\.webp$/)
    expect(master).toMatch(/\.png$/)
    const card = await show(props)
    expect(artworkOf(card.element)).toBe(artwork)
    await card.vm.exportCard()
    expect(artworkOf(cardBlob.mock.calls[0][0])).toBe(master)
  }
)

it('uses the master when the card is only exported, and custom artwork as it is', async () => {
  const hidden = await show({ edition: 'icon', exportOnly: true })
  await hidden.vm.exportCard()
  expect(artworkOf(cardBlob.mock.calls[0][0])).toBe(resolveEdition({ edition: 'icon' }).master)
  const custom = await show({ edition: 'icon', artwork: '/mine.png' })
  await custom.vm.exportCard()
  expect(artworkOf(cardBlob.mock.calls[1][0])).toBe('/mine.png')
})

it('places a portrait by its size, on the page and in the export', async () => {
  prepareCardImages.mockImplementationOnce(async (images) => ({
    ...images,
    portraitSize: { width: 220, height: 276 },
  }))
  const widthOf = (root) =>
    root.querySelector('[data-layer="portrait"] image').getAttribute('width')
  const card = await show({ portrait: '/face.png' })
  await card.vm.exportCard()
  expect(widthOf(card.element)).toBe('720')
  expect(widthOf(cardBlob.mock.calls[0][0])).toBe('720')
})
