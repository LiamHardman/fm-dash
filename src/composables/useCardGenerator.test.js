import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref } from 'vue'
import { mapPlayerCard } from '../utils/playerCardMapper'
import { useCardGenerator } from './useCardGenerator'

function studio() {
  let state
  const player = ref({
    name: 'Test Player',
    Overall: 70,
    position: 'ST',
    pac: 80,
    sho: 72,
    pas: 61,
    dri: 75,
    def: 21,
    phy: 65,
  })
  const wrapper = mount(
    defineComponent({
      setup() {
        state = useCardGenerator(player)
        return () => null
      },
    })
  )
  return { state, player, wrapper }
}

afterEach(() => vi.restoreAllMocks())

describe('Card Generator integration', () => {
  it('starts with FM eligibility, preserves manual choices through edits, and resets for a new player', async () => {
    const { state, player, wrapper } = studio()
    state.playstylePlus.value = 'technical'
    state.selectedTierKey.value = 'icon'
    state.setStat('pac', 99)
    await nextTick()
    expect(state.playstylePlus.value).toBe('technical')
    player.value = { ...player.value, numericAttributes: { Fre: 17 } }
    await nextTick()
    expect(state.playstylePlus.value).toBe('dead-ball')
    state.playstylePlus.value = ''
    expect(
      mapPlayerCard(state.previewPlayer.value, { playstylePlus: state.playstylePlus.value })
        .playstylePlus
    ).toBeUndefined()
    player.value = { position: 'GK', playstyle_plus: 'footwork' }
    await nextTick()
    expect(state.playstylePlus.value).toBe('footwork')
    wrapper.unmount()
  })

  it('resets edits on tier or player changes while keeping overall independent', async () => {
    const { state, player, wrapper } = studio()
    state.setStat('sho', 99)
    expect(state.editableOverall.value).toBe(70)
    state.selectedTierKey.value = 'icon'
    await nextTick()
    expect(state.editableOverall.value).toBe(85)
    expect(state.editableStats.sho).toBeLessThan(99)
    player.value = {
      Overall: 60,
      shortPositions: ['GK'],
      div: 70,
      han: 65,
      kic: 55,
      ref: 71,
      spd: 30,
      pos: 66,
    }
    await nextTick()
    expect(state.statKeys.value).toContain('div')
    expect(state.editableStats.sho).toBeUndefined()
    expect(state.previewPlayer.value.div).toBeGreaterThanOrEqual(70)
    wrapper.unmount()
  })

  it('clears rare when moving to a special edition', async () => {
    const { state, wrapper } = studio()
    state.rare.value = true
    state.selectedTierKey.value = 'wonderkid'
    await nextTick()
    expect(state.rare.value).toBe(false)
    wrapper.unmount()
  })

  it('releases uploaded image URLs on replacement and unmount', () => {
    const create = vi
      .fn()
      .mockReturnValueOnce('blob:face1')
      .mockReturnValueOnce('blob:face2')
      .mockReturnValueOnce('blob:logo')
    const revoke = vi.fn()
    vi.stubGlobal('URL', { createObjectURL: create, revokeObjectURL: revoke })
    const { state, wrapper } = studio()
    const file = new Blob(['image'])
    state.onFaceFileSelected(file)
    state.onFaceFileSelected(file)
    state.onLogoFileSelected(file)
    expect(revoke).toHaveBeenCalledWith('blob:face1')
    wrapper.unmount()
    expect(revoke).toHaveBeenCalledWith('blob:face2')
    expect(revoke).toHaveBeenCalledWith('blob:logo')
    vi.unstubAllGlobals()
  })

  it('surfaces exporter errors and always clears the loading state', async () => {
    const { state, wrapper } = studio()
    const exporter = vi.fn().mockRejectedValue(new Error('Image server denied export'))
    await state.downloadCard({ exportCard: exporter }, 'Test Player')
    expect(exporter).toHaveBeenCalledWith()
    expect(state.exportError.value).toBe('Image server denied export')
    expect(state.exporting.value).toBe(false)
    wrapper.unmount()
  })
})
