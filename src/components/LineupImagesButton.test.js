import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import LineupImagesButton from './LineupImagesButton.vue'

const api = vi.hoisted(() => ({
  fetchPlayerImage: vi.fn(),
  fetchPlayerImageList: vi.fn(),
  generatePlayerImage: vi.fn(),
}))
vi.mock('../services/playerImageService', async (importOriginal) => ({
  ...(await importOriginal()),
  ...api,
}))

const slot = { template: '<div><slot /></div>' }
const stubs = {
  QDialog: { props: ['modelValue'], template: '<div v-if="modelValue"><slot /></div>' },
  QCard: slot,
  QSpinner: true,
  QBtn: {
    props: ['label', 'disable'],
    template: '<button :disabled="disable">{{ label }}</button>',
  },
}
const imageOf = (uid) => ({
  datasetId: 'ds',
  playerUid: String(uid),
  generatedAt: '2026-12-29T00:00:00Z',
})
const lineup = (count) =>
  Array.from({ length: count }, (_, i) => ({ uid: i + 1, name: `Player ${i + 1}` }))
const generated = () => api.generatePlayerImage.mock.calls.map(([, uid]) => uid)

async function open(players) {
  const wrapper = mount(LineupImagesButton, {
    props: { players, datasetId: 'ds', title: 'the World XI' },
    global: { stubs, directives: { closePopup: {} } },
  })
  const press = async (label) => {
    await wrapper
      .findAll('button')
      .find((button) => button.text() === label)
      .trigger('click')
    await flushPromises()
  }
  await press('Generate all images')
  return { wrapper, press }
}

describe('LineupImagesButton', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    setActivePinia(createPinia())
    api.fetchPlayerImageList.mockResolvedValue([])
    api.fetchPlayerImage.mockResolvedValue({ image: null, poses: [{ id: 'a' }, { id: 'b' }] })
    api.generatePlayerImage.mockImplementation(async (_, uid) => ({ image: imageOf(uid) }))
  })

  it('generates only when confirmed, and only for players without an image', async () => {
    api.fetchPlayerImageList.mockResolvedValue([imageOf(2)])
    const { wrapper, press } = await open(lineup(3))
    expect(wrapper.text()).toContain('2 of 3 players have no dynamic image yet')
    expect(generated()).toEqual([])

    await press('Generate 2 images')
    expect(generated()).toEqual([1, 3])
    const options = api.generatePlayerImage.mock.calls.map((call) => call[2])
    expect(options.every(({ replace, mode }) => !replace && mode === 'new')).toBe(true)
    // Two poses for two players: one each.
    expect(options.map(({ pose }) => pose).sort()).toEqual(['a', 'b'])
    expect(wrapper.text()).toContain('2 images ready.')
  })

  it('does not pay for an image made since the list was read', async () => {
    api.fetchPlayerImage.mockResolvedValue({ image: imageOf(1), poses: [{ id: 'a' }] })
    const { wrapper, press } = await open(lineup(1))
    await press('Generate 1 image')
    expect(generated()).toEqual([])
    expect(wrapper.text()).toContain('1 image ready.')
  })

  it('carries on after a failure and retries only what failed', async () => {
    api.generatePlayerImage.mockRejectedValueOnce(new Error('Took too long'))
    const { wrapper, press } = await open(lineup(5))
    await press('Generate 5 images')
    expect(wrapper.text()).toContain('4 images ready. 1 failed.')
    expect(wrapper.text()).toContain('Took too long')

    api.generatePlayerImage.mockClear()
    await press('Generate 1 image')
    expect(generated()).toEqual([1])
  })

  it('draws three at a time and starts no more once stopped', async () => {
    const pending = []
    api.generatePlayerImage.mockImplementation(
      (_, uid) => new Promise((resolve) => pending.push(() => resolve({ image: imageOf(uid) })))
    )
    const { wrapper, press } = await open(lineup(11))
    await press('Generate 11 images')
    expect(generated()).toEqual([1, 2, 3])

    await press('Stop')
    for (const finish of pending) finish()
    await flushPromises()
    expect(generated()).toHaveLength(3)
    expect(wrapper.text()).toContain('3 images ready. 8 not started.')
  })

  it('starts no more once its page is left', async () => {
    const pending = []
    api.generatePlayerImage.mockImplementation(
      (_, uid) => new Promise((resolve) => pending.push(() => resolve({ image: imageOf(uid) })))
    )
    const { wrapper, press } = await open(lineup(11))
    await press('Generate 11 images')
    wrapper.unmount()
    for (const finish of pending) finish()
    await flushPromises()
    expect(generated()).toHaveLength(3)
  })

  it('stops at once without an API key', async () => {
    api.generatePlayerImage.mockRejectedValue(
      Object.assign(new Error('Add an OpenAI API key'), { code: 'no_api_key' })
    )
    const { press } = await open(lineup(11))
    await press('Generate 11 images')
    expect(generated()).toHaveLength(3)
  })
})
