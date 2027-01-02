import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cardBlob, takeLayers } from './export-card.mjs'
import { runExportJob } from './export-pool.mjs'
import { renderPlayerCard } from './forged-crest.mjs'

vi.mock('./export-pool.mjs', () => ({ runExportJob: vi.fn() }))

const player = { name: 'Bukayo Saka', rating: 88, primaryPosition: 'RW' }
const draw = (options) => {
  const holder = document.createElement('div')
  holder.innerHTML = renderPlayerCard({ player, ...options })
  return holder.querySelector('svg')
}

describe('takeLayers', () => {
  it('leaves only the text and badges, in the order the worker draws the rest', () => {
    const svg = draw({ edition: 'icon', artwork: '/art.png', portrait: '/face.png' })
    // Whatever the worker draws goes under the overlay, so it has to be at the bottom of the card.
    const drawn = [...svg.children].filter((node) => !['title', 'defs'].includes(node.tagName))
    const layerNames = drawn.map((node) => node.dataset.layer)
    expect(layerNames.slice(0, 2)).toEqual(['artwork', 'portrait'])
    expect(layerNames.slice(2).some(Boolean)).toBe(false)
    const layers = takeLayers(svg)
    expect(svg.querySelector('image')).toBeNull()
    expect(svg.textContent).toContain('SAKA')
    expect(layers.artwork).toMatchObject({ x: 0, y: 0, width: 1024, height: 1536, radius: 8 })
    expect(layers.artwork.href).toMatch(/^http.*\/art\.png$/)
    expect(layers.portrait).toMatchObject({
      x: 270,
      y: 250,
      width: 680,
      height: 725,
      left: 270,
      right: 950,
    })
  })

  it('keeps the silhouette of a player without a portrait', () => {
    const svg = draw({ edition: 'gold', artwork: '/art.png' })
    expect(takeLayers(svg)).toMatchObject({ backdrop: null, portrait: null })
    expect(svg.querySelector('circle')).not.toBeNull()
  })
})

describe('cardBlob', () => {
  const overlay = { close: vi.fn() }
  let svg

  beforeEach(() => {
    svg = draw({ edition: 'gold', artwork: 'data:image/png;base64,AA==' })
    Object.defineProperty(svg, 'viewBox', { value: { baseVal: { width: 1100, height: 1536 } } })
    Object.defineProperty(document, 'fonts', {
      value: { ready: Promise.resolve() },
      configurable: true,
    })
    vi.stubGlobal('createImageBitmap', async () => overlay)
    URL.createObjectURL = vi.fn(() => 'blob:svg')
    URL.revokeObjectURL = vi.fn()
    HTMLImageElement.prototype.decode = async () => {}
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage: vi.fn() })
    vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation((done) => done('native'))
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    delete HTMLImageElement.prototype.decode
  })

  it('sends the worker the scene at the requested scale', async () => {
    runExportJob.mockResolvedValueOnce('worker')
    expect(await cardBlob(svg, { scale: 2, format: 'png' })).toBe('worker')
    const [job, transfer] = runExportJob.mock.calls.at(-1)
    expect(job).toMatchObject({
      type: 'card',
      format: 'png',
      scene: { width: 2200, height: 3072, scale: 2 },
    })
    expect(transfer).toEqual([overlay])
    expect(svg.querySelector('[data-layer="artwork"]')).not.toBeNull()
  })

  it('draws the whole card here when the worker fails', async () => {
    runExportJob.mockRejectedValueOnce(new Error('no workers'))
    expect(await cardBlob(svg, { quality: 80 })).toBe('native')
    expect(HTMLCanvasElement.prototype.toBlob).toHaveBeenCalledWith(
      expect.any(Function),
      'image/webp',
      0.8
    )
  })
})
