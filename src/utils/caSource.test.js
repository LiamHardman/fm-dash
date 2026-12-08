import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { usePlayerTableColumns } from '../composables/usePlayerTableColumns'
import { useUiStore } from '../stores/uiStore'
import { caLabel, caSourceOf, saveAbilityBadgeFor } from './caSource.js'

it('derives the CA source from any player with a true CA', () => {
  expect(caSourceOf([{ ca: 120 }, { ca: 140, saveCa: 140 }])).toBe('save')
  expect(caSourceOf([{ ca: 120 }, { ca: 90, saveCa: 0 }])).toBe('estimated')
  expect(caSourceOf([])).toBe('estimated')
  expect(caSourceOf(undefined)).toBe('estimated')
})

it('labels true CA "CA" and the estimate "Est. CA"', () => {
  expect(caLabel('save')).toBe('CA')
  expect(caLabel('estimated')).toBe('Est. CA')
})

describe('CA and PA columns', () => {
  const setup = () => {
    const showCA = ref(true)
    const showPA = ref(true)
    const source = ref('save')
    const { currentColumns } = usePlayerTableColumns(
      false,
      false,
      showCA,
      source,
      false,
      false,
      showPA
    )
    const column = (name) => currentColumns.value.find((c) => c.name === name)
    const indexOf = (name) => currentColumns.value.findIndex((c) => c.name === name)
    return { showCA, showPA, source, column, indexOf }
  }

  it('puts PA right after CA for save Datasets with both shown', () => {
    const { column, indexOf } = setup()
    expect(column('CA').label).toBe('CA')
    expect(indexOf('PA')).toBe(indexOf('CA') + 1)
  })

  it('shows PA and CA independently', () => {
    const { showCA, showPA, column, indexOf } = setup()
    showCA.value = false
    expect(column('CA')).toBeUndefined()
    expect(column('PA')).toBeDefined()
    expect(indexOf('PA')).toBe(indexOf('Overall') + 1)

    showCA.value = true
    showPA.value = false
    expect(column('CA')).toBeDefined()
    expect(column('PA')).toBeUndefined()
  })

  it('never shows PA for an estimated Dataset', () => {
    const { source, column } = setup()
    source.value = 'estimated'
    expect(column('CA').label).toBe('Est. CA')
    expect(column('PA')).toBeUndefined()
  })

  it('leaves PA off when no PA flag is passed', () => {
    const { currentColumns } = usePlayerTableColumns(false, false, true, 'save')
    expect(currentColumns.value.find((c) => c.name === 'PA')).toBeUndefined()
  })
})

describe('saveAbilityBadgeFor', () => {
  const player = { saveCa: 152, pa: 171 }

  it('holds whichever of CA and PA are shown', () => {
    expect(saveAbilityBadgeFor(player, { showCA: true, showPA: true })).toEqual({
      label: 'CA 152 / PA 171',
      tooltip: 'True Current / Potential Ability from the save',
    })
    expect(saveAbilityBadgeFor(player, { showCA: true, showPA: false }).label).toBe('CA 152')
    expect(saveAbilityBadgeFor(player, { showCA: false, showPA: true })).toEqual({
      label: 'PA 171',
      tooltip: 'True Potential Ability from the save',
    })
    expect(saveAbilityBadgeFor(player, { showCA: false, showPA: false })).toBeUndefined()
  })

  it('shows an absent (range) PA as a dash', () => {
    const badge = saveAbilityBadgeFor({ saveCa: 152 }, { showCA: false, showPA: true })
    expect(badge.label).toBe('PA –')
  })

  it('is absent for players not from a save', () => {
    expect(saveAbilityBadgeFor({ ca: 120, pa: 150 }, { showCA: true, showPA: true })).toBe(
      undefined
    )
    expect(saveAbilityBadgeFor(null, { showCA: true, showPA: true })).toBeUndefined()
  })
})

describe('uiStore.showPA', () => {
  // test-setup.js replaces localStorage with vi.fn() stubs.
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(localStorage.getItem).mockReset()
    vi.mocked(localStorage.setItem).mockReset()
  })

  const restoredWith = (stored) => {
    setActivePinia(createPinia())
    vi.mocked(localStorage.getItem).mockImplementation((key) => stored[key] ?? null)
    const store = useUiStore()
    store.initPADisplay()
    return store.showPA
  }

  it('defaults off, persists, and restores', () => {
    const store = useUiStore()
    expect(store.showPA).toBe(false)
    store.togglePA()
    expect(store.showPA).toBe(true)
    expect(localStorage.setItem).toHaveBeenCalledWith('showPA', 'true')
    expect(restoredWith({ showPA: 'true' })).toBe(true)
  })

  it('follows the stored CA preference until PA has its own', () => {
    expect(restoredWith({ showCA: 'true' })).toBe(true)
    expect(restoredWith({ showCA: 'false' })).toBe(false)
    expect(restoredWith({ showCA: 'true', showPA: 'false' })).toBe(false)
    expect(restoredWith({})).toBe(false)
  })

  it('survives a throwing localStorage', () => {
    vi.mocked(localStorage.setItem).mockImplementation(() => {
      throw new Error('blocked')
    })
    vi.mocked(localStorage.getItem).mockImplementation(() => {
      throw new Error('blocked')
    })
    const store = useUiStore()
    expect(() => store.setPADisplay(true)).not.toThrow()
    expect(store.showPA).toBe(true)
    expect(() => store.initPADisplay()).not.toThrow()
  })
})
