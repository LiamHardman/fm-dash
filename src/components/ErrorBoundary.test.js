import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import ErrorBoundary from './ErrorBoundary.vue'

vi.mock('vue-router', () => ({
  useRoute: () => ({ name: 'my-team', fullPath: '/my-team/1' }),
  useRouter: () => ({ push: vi.fn() }),
}))

const QBtn = { props: ['label'], template: '<button>{{ label }}</button>' }

const mountFailing = async (message) => {
  const Failing = defineComponent({
    setup() {
      throw new Error(message)
    },
    render: () => null,
  })
  const wrapper = mount(ErrorBoundary, {
    slots: { default: () => h(Failing) },
    global: { stubs: { QBtn, QIcon: true, QExpansionItem: true } },
  })
  await nextTick()
  const button = (label) => wrapper.findAll('button').find((b) => b.text() === label)
  return { wrapper, button }
}

describe('ErrorBoundary', () => {
  afterEach(() => vi.unstubAllGlobals())

  it.each([
    'error loading dynamically imported module: https://fm-dash.com/js/ScoutReportTab-old.js',
    'Failed to fetch dynamically imported module: https://fm-dash.com/js/ScoutReportTab-old.js',
    'Importing a module script failed.',
    'Unable to preload CSS for /css/ScoutReportTab-old.css',
  ])('offers a reload when code cannot be downloaded: %s', async (message) => {
    const reload = vi.fn()
    vi.stubGlobal('location', { reload })
    const { wrapper, button } = await mountFailing(message)
    expect(wrapper.text()).toContain('may have been updated')
    expect(wrapper.text()).not.toContain(message)
    expect(button('Try Again')).toBeUndefined()
    await button('Reload').trigger('click')
    expect(reload).toHaveBeenCalledOnce()
  })

  it('offers to try again after any other error', async () => {
    const { wrapper, button } = await mountFailing('No such player')
    expect(wrapper.text()).toContain('No such player')
    expect(button('Try Again')).toBeDefined()
    expect(button('Reload')).toBeUndefined()
  })
})
