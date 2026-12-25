import { Blob as NodeBlob } from 'node:buffer'
import { inflateSync } from 'node:zlib'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { encodePng } from './png-encode.mjs'

/** Undoes PNG's scanline filters, as a decoder would. */
function decode(bytes) {
  const view = new DataView(bytes.buffer, bytes.byteOffset)
  const width = view.getUint32(16)
  const height = view.getUint32(20)
  const bpp = bytes[25] === 2 ? 3 : 4
  const raw = inflateSync(bytes.subarray(41, 41 + view.getUint32(33)))
  const stride = width * bpp
  const out = new Uint8Array(stride * height)
  const used = new Set()
  for (let y = 0; y < height; y++) {
    const filter = raw[y * (stride + 1)]
    used.add(filter)
    for (let i = 0; i < stride; i++) {
      const at = y * stride + i
      const a = i >= bpp ? out[at - bpp] : 0
      const b = y ? out[at - stride] : 0
      const c = y && i >= bpp ? out[at - stride - bpp] : 0
      const p = a + b - c
      const [pa, pb, pc] = [a, b, c].map((value) => Math.abs(p - value))
      const paeth = pa <= pb && pa <= pc ? a : pb <= pc ? b : c
      out[at] = raw[y * (stride + 1) + 1 + i] + [0, a, b, (a + b) >> 1, paeth][filter]
    }
  }
  return { width, height, bpp, pixels: out, used }
}

function image(alpha) {
  const width = 64
  const height = 48
  const data = new Uint8ClampedArray(width * height * 4)
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const noise = (x * 7919 + y * 104729) % 23
      const texture = y < 12 ? x * 4 : y < 24 ? y * 9 : x * 3 + y * 2 + noise
      data.set([texture, 255 - texture, noise * 11, alpha(x, y)], (y * width + x) * 4)
    }
  }
  return { width, height, data }
}

describe('encodePng', () => {
  // jsdom's Blob can be neither read nor streamed.
  beforeEach(() => vi.stubGlobal('Blob', NodeBlob))
  afterEach(() => vi.unstubAllGlobals())

  it.each([
    ['native zlib', true],
    ['the JavaScript fallback', false],
  ])('keeps every pixel with %s', async (_, native) => {
    if (!native) vi.stubGlobal('CompressionStream', undefined)
    const source = image((x) => (x * 5) % 256)
    const png = decode(new Uint8Array(await (await encodePng(source)).arrayBuffer()))
    expect(png).toMatchObject({ width: 64, height: 48, bpp: 4 })
    expect(png.used.size).toBeGreaterThan(1)
    expect(Buffer.from(png.pixels).equals(Buffer.from(source.data))).toBe(true)
  })

  it('stores opaque images as RGB', async () => {
    const source = image(() => 255)
    const png = decode(new Uint8Array(await (await encodePng(source)).arrayBuffer()))
    expect(png.bpp).toBe(3)
    const rgb = source.data.filter((_, i) => i % 4 !== 3)
    expect(Buffer.from(png.pixels).equals(Buffer.from(rgb))).toBe(true)
  })
})
