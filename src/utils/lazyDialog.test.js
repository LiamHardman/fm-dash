import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { lazyDialog } from './lazyDialog'

const Dialog = defineComponent({
  props: { show: Boolean, datasetId: String },
  emits: ['close'],
  setup(props, { emit, slots }) {
    return () =>
      h('button', { 'data-open': props.show, onClick: () => emit('close') }, [
        props.datasetId,
        slots.default?.(),
      ])
  },
})

describe('lazyDialog', () => {
  it('loads the dialog on first open, then keeps it mounted', async () => {
    const loader = vi.fn(async () => Dialog)
    const close = vi.fn()
    const Lazy = lazyDialog('Dialog', loader)
    const wrapper = mount(Lazy, {
      attrs: { show: false, 'dataset-id': 'd1', onClose: close },
      slots: { default: () => ' slot' },
    })
    await flushPromises()
    expect(loader).not.toHaveBeenCalled()
    expect(wrapper.find('button').exists()).toBe(false)

    await wrapper.setProps({ show: true })
    await flushPromises()
    expect(wrapper.find('button').text()).toBe('d1 slot')
    expect(wrapper.find('button').attributes('data-open')).toBe('true')
    await wrapper.find('button').trigger('click')
    expect(close).toHaveBeenCalledOnce()

    await wrapper.setProps({ show: false })
    expect(wrapper.find('button').attributes('data-open')).toBe('false')
    expect(loader).toHaveBeenCalledOnce()
  })
})
