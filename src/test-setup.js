import { config } from '@vue/test-utils'
import { afterAll, vi } from 'vitest'

// Quasar's layout starts a 155 ms animation timer on mount. If a test file finishes first, the
// timer fires after its DOM is gone and fails the whole run, so drop what is still pending.
const nodeSetTimeout = globalThis.setTimeout
const pendingTimers = new Set()
globalThis.setTimeout = Object.assign((...args) => {
  const timer = nodeSetTimeout(...args)
  pendingTimers.add(timer)
  return timer
}, nodeSetTimeout)
afterAll(() => {
  for (const timer of pendingTimers) clearTimeout(timer)
  pendingTimers.clear()
})

// Mock import.meta.env for test environment
Object.defineProperty(globalThis, 'import', {
  value: {
    meta: {
      env: {
        DEV: false,
        MODE: 'test',
        PROD: false,
      },
    },
  },
  writable: true,
})

class ObserverStub {
  constructor(callback, options) {
    this.callback = callback
    this.options = options
  }
  observe = vi.fn()
  unobserve = vi.fn()
  disconnect = vi.fn()
}
global.IntersectionObserver = ObserverStub
global.ResizeObserver = ObserverStub

Object.defineProperty(window, 'matchMedia', {
  writable: true,
  value: vi.fn().mockImplementation((query) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(),
  })),
})

global.scrollTo = vi.fn()

global.console = {
  ...console,
  warn: vi.fn(),
  error: vi.fn(),
}

config.global.stubs = {
  // Stub Quasar components by default
  QBtn: true,
  QInput: true,
  QIcon: true,
  QCard: true,
  QCardSection: true,
  QList: true,
  QItem: true,
  QItemSection: true,
  QItemLabel: true,
  QChip: true,
  QSpinner: true,
  QDialog: true,
  QTable: true,
  QTh: true,
  QTd: true,
  QTr: true,
  QCheckbox: true,
  QSelect: true,
  QSlider: true,
  QRange: true,
  QToggle: true,
  QTab: true,
  QTabs: true,
  QTabPanel: true,
  QTabPanels: true,
}

const sessionStorageMock = {
  getItem: vi.fn(),
  setItem: vi.fn(),
  removeItem: vi.fn(),
  clear: vi.fn(),
}
global.sessionStorage = sessionStorageMock

const localStorageMock = {
  getItem: vi.fn(),
  setItem: vi.fn(),
  removeItem: vi.fn(),
  clear: vi.fn(),
}
global.localStorage = localStorageMock
