import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { Quasar, Screen } from 'quasar'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from './App.vue'

vi.mock('./composables/useAnalytics', () => ({ useAnalytics: () => ({}) }))
// These load their saved state from the API on mount
vi.mock('./stores/shortlistStore', () => ({ useShortlistStore: () => ({ load: vi.fn() }) }))
vi.mock('./stores/savedSearchStore', () => ({ useSavedSearchStore: () => ({ load: vi.fn() }) }))

// The shared mock is an arrow function, which QLayout can't call with `new`
vi.stubGlobal(
  'ResizeObserver',
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
)

let wrapper

async function mountAt(width) {
  const page = { template: '<div />' }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: page },
      { path: '/:rest(.*)*', component: page },
    ],
  })
  await router.push('/')

  wrapper = mount(App, {
    global: {
      plugins: [
        [Quasar, {}],
        createPinia(),
        router,
        // Set after Quasar installs, since installing measures the window
        { install: () => Object.assign(Screen, { width }) },
      ],
      stubs: {
        QBtn: false,
        QItem: false,
        QItemSection: false,
        QList: false,
        QIcon: false,
        ChatWidget: true,
        CustomizeListDialog: true,
        DatasetSwitcher: true,
        FirstTimeTutorialModal: true,
        SettingsModal: true,
        UniversalSearch: true,
      },
    },
  })
  await flushPromises()
  return router
}

const drawer = () => wrapper.find('aside.q-drawer')
// QDrawer adds this class whenever the panel is hidden
const isShown = () => !drawer().classes('q-layout--prevent-focus')

async function clickMenu() {
  await wrapper.find('.sidebar-toggle-btn').trigger('click')
  await flushPromises()
}

async function clickUpload(router) {
  const item = wrapper
    .findAll('.sidebar-nav-item')
    .find((i) => i.text().includes('HTML / CSV Import'))
  await item.trigger('click')
  await flushPromises()
  expect(router.currentRoute.value.path).toBe('/upload')
}

describe('App sidebar', () => {
  afterEach(() => wrapper?.unmount())

  it('keeps the desktop panel and its menu button working after navigating', async () => {
    const router = await mountAt(1280)
    expect(isShown()).toBe(true)

    await clickUpload(router)
    expect(isShown()).toBe(true)

    await clickMenu()
    expect(drawer().classes()).toContain('q-drawer--mini')
    await clickMenu()
    expect(drawer().classes()).toContain('q-drawer--standard')
  })

  it.each([400, 768])('toggles the overlay and closes it on navigation at %ipx', async (width) => {
    const router = await mountAt(width)
    expect(isShown()).toBe(false)

    await clickMenu()
    expect(isShown()).toBe(true)

    await clickUpload(router)
    expect(isShown()).toBe(false)
  })
})

describe('App sidebar sections', () => {
  afterEach(() => wrapper?.unmount())

  it('groups items under section labels and prompts for a save when none is loaded', async () => {
    const router = await mountAt(1280)
    const labels = wrapper.findAll('.sidebar-group__label').map((l) => l.text())
    // "Your save" holds only dataset items, so it's absent until a dataset loads.
    expect(labels).toEqual(['Get started', 'Library', 'Help'])
    expect(wrapper.find('.sidebar-empty').exists()).toBe(true)

    await router.push('/save-import')
    await flushPromises()
    // Not needed on the page it links to.
    expect(wrapper.find('.sidebar-empty').exists()).toBe(false)
  })
})
