import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive, ref } from 'vue'
import { usePlayerImage } from '../composables/usePlayerImage'
import DynamicImageDialog from './DynamicImageDialog.vue'

const slot = { template: '<div><slot /></div>' }
const stubs = {
  QDialog: slot,
  QCard: slot,
  QSpinner: true,
  QSkeleton: true,
  QToggle: {
    props: ['modelValue', 'label', 'disable'],
    emits: ['update:modelValue'],
    template:
      '<input type="checkbox" :checked="modelValue" :disabled="disable" @change="$emit(`update:modelValue`, $event.target.checked)" />',
  },
  PlayerCards: { props: ['playerFaceUrl'], template: '<i class="card">{{ playerFaceUrl }}</i>' },
  QBtn: {
    props: ['label', 'disable'],
    template: '<button :disabled="disable">{{ label }}</button>',
  },
}
const poses = [
  { id: 'arms-folded', label: 'Arms folded' },
  { id: 'side-on', label: 'Side on' },
]
const answer = (image = null, appearance = { ethnicity: 'Mixed Race', hairColour: 'Black' }) => ({
  image,
  nationality: 'Brazil',
  appearance,
  poses,
})
const stored = (generatedAt, pose = 'side-on') => ({
  datasetId: 'ds',
  playerUid: '7',
  pose,
  generatedAt,
})
const ok = (body) => ({ ok: true, status: 200, json: async () => body })
const posts = () => fetch.mock.calls.filter(([, options]) => options.method === 'POST')
const bodies = () => posts().map(([, options]) => JSON.parse(options.body))

let uid
let state
async function open(first) {
  fetch.mockResolvedValueOnce(ok(first))
  uid = ref(7)
  const wrapper = mount(
    {
      components: { DynamicImageDialog },
      setup() {
        state = reactive(
          usePlayerImage(
            () => 'ds',
            () => uid.value
          )
        )
        return { state, uid }
      },
      template:
        '<DynamicImageDialog show :player="{ uid, name: `Seven`, age: `20`, nationality_fifa_code: `BRA` }" :card-props="{}" :state="state" />',
    },
    { global: { stubs, directives: { closePopup: {} } } }
  )
  await flushPromises()
  const press = async (label) => {
    await wrapper
      .findAll('button')
      .find((button) => button.text() === label)
      .trigger('click')
    await flushPromises()
  }
  return { wrapper, press }
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.stubGlobal('fetch', vi.fn())
})
afterEach(() => vi.unstubAllGlobals())

describe('DynamicImageDialog', () => {
  it('shows what the save says and generates only when asked', async () => {
    const { wrapper, press } = await open(answer())
    expect(wrapper.text()).toContain('Mixed Race')
    expect(wrapper.text()).toContain('Brazil')
    expect(posts()).toHaveLength(0)
    fetch.mockResolvedValueOnce(ok(answer(stored('t1', 'arms-folded'))))
    await press('Generate Dynamic Image')
    expect(bodies()).toEqual([{ pose: 'arms-folded', mode: 'new', replace: false }])
    expect(wrapper.find('.card').text()).toContain('/api/player-images/ds/7/image?v=t1')
  })

  it('asks before replacing an image', async () => {
    const { wrapper, press } = await open(answer(stored('t1')))
    await press('Generate again')
    expect(wrapper.text()).toContain('already has a dynamic image')
    expect(posts()).toHaveLength(0)
    await press('Keep current image')
    expect(posts()).toHaveLength(0)

    await press('Generate again')
    fetch.mockResolvedValueOnce(ok(answer(stored('t2'))))
    await press('Replace image')
    expect(bodies()).toEqual([{ pose: 'side-on', mode: 'edit', replace: true }])
    expect(wrapper.find('.card').text()).toContain('v=t2')
  })

  it('says that a carried-over image is older, and that replacing it keeps the earlier one', async () => {
    const image = { ...stored('t1'), datasetId: 'earlier', age: 17 }
    const { wrapper, press } = await open({ ...answer(image), carriedOver: true })
    expect(wrapper.find('.card').text()).toContain('/api/player-images/earlier/7/image')
    expect(wrapper.text()).toContain('shows Seven at 17. The new one ages the face to 20.')
    await press('Generate again')
    expect(wrapper.text()).toContain('earlier version of this save')
    expect(wrapper.text()).not.toContain("can't be brought back")
  })

  it('draws from the player face only when that is turned on', async () => {
    const { wrapper, press } = await open(answer(stored('t1')))
    const toggle = wrapper.find('input[type=checkbox]')
    expect(toggle.element.checked).toBe(false)
    expect(wrapper.find('img').attributes('src')).toContain('/api/faces?uid=7&nationality=BRA')
    await toggle.setValue(true)
    expect(wrapper.text()).not.toContain('Mixed Race')
    expect(wrapper.text()).not.toContain('Keep this face')
    await press('Generate again')
    fetch.mockResolvedValueOnce(ok(answer(stored('t2'))))
    await press('Replace image')
    expect(bodies()).toEqual([{ pose: 'side-on', mode: 'face', replace: true }])

    // Another player starts with it off again.
    fetch.mockResolvedValueOnce(ok(answer()))
    uid.value = 8
    await flushPromises()
    expect(wrapper.find('input[type=checkbox]').element.checked).toBe(false)
  })

  it('does not offer the face of a player without a picture', async () => {
    const { wrapper } = await open(answer())
    await wrapper.find('img').trigger('error')
    expect(wrapper.find('input[type=checkbox]').element.disabled).toBe(true)
    expect(wrapper.text()).toContain('no face picture')
  })

  it('starts from a pose on offer when the image has one that no longer is', async () => {
    const { press } = await open(answer(stored('t1', 'throw-in')))
    await press('Generate again')
    fetch.mockResolvedValueOnce(ok(answer(stored('t2', 'arms-folded'))))
    await press('Replace image')
    expect(bodies()[0].pose).toBe('arms-folded')
  })

  it('says when the dataset has no looks, and shows why a request failed', async () => {
    const { wrapper, press } = await open(answer(null, {}))
    expect(wrapper.text()).toContain('Import the save again')
    fetch.mockResolvedValueOnce({
      ok: false,
      status: 400,
      json: async () => ({ error_code: 'no_api_key', message: 'Add an OpenAI API key' }),
    })
    await press('Generate Dynamic Image')
    expect(wrapper.find('[role=alert]').text()).toBe('Add an OpenAI API key')
  })

  it("does not show one player's new image on another player", async () => {
    await open(answer())
    let finish
    fetch.mockReturnValueOnce(
      new Promise((resolve) => {
        finish = resolve
      })
    )
    const generating = state.generate({ pose: 'side-on', mode: 'new', replace: false })
    fetch.mockResolvedValueOnce(ok(answer()))
    uid.value = 8
    await flushPromises()
    finish(ok(answer(stored('late'))))
    await generating
    expect(state.image).toBeNull()
  })
})
