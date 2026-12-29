import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useUiStore } from '../stores/uiStore'
import {
  cardExtension,
  cardFormat,
  clampCardQuality,
  DEFAULT_CARD_QUALITY,
} from './image-format.mjs'

describe('card image formats', () => {
  it('falls back to high-quality WebP', () => {
    expect(cardFormat('png')).toBe('png')
    expect(cardFormat('jpeg')).toBe('webp')
    expect(cardFormat(null)).toBe('webp')
    expect(clampCardQuality('75')).toBe(75)
    expect(clampCardQuality(5)).toBe(50)
    expect(clampCardQuality(500)).toBe(100)
    expect(clampCardQuality(null)).toBe(DEFAULT_CARD_QUALITY)
  })

  it('names files by what the browser actually wrote', () => {
    expect(cardExtension({ type: 'image/webp' })).toBe('webp')
    expect(cardExtension({ type: 'image/png' })).toBe('png')
  })
})

describe('uiStore card downloads', () => {
  beforeEach(() => {
    // test-setup.js replaces localStorage with vi.fn() stubs.
    const stored = {}
    vi.mocked(localStorage.setItem).mockImplementation((key, value) => {
      stored[key] = value
    })
    vi.mocked(localStorage.getItem).mockImplementation((key) => stored[key] ?? null)
    setActivePinia(createPinia())
  })

  it('remembers the format and quality', () => {
    useUiStore().setCardFormat('png')
    useUiStore().setCardQuality(70)
    setActivePinia(createPinia())
    const store = useUiStore()
    expect([store.cardFormat, store.cardQuality]).toEqual(['webp', DEFAULT_CARD_QUALITY])
    store.initCardDownloads()
    expect([store.cardFormat, store.cardQuality]).toEqual(['png', 70])
  })
})
