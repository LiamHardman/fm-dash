import { randomBytes } from 'node:crypto'
import { zstdCompressSync } from 'node:zlib'
import { describe, expect, it } from 'vitest'
import { bufferSource, SaveFile } from './container.js'
import { buildSave } from './testing/buildSave.js'
import { decompressLarge, WASM_MIN_COMPRESSED } from './zstd.js'

const CAP = 64 * 1024 * 1024
// Half noise, so the compressed frame is large; half repeats, so it holds matches.
const noise = randomBytes(500_000)
const data = new Uint8Array(Buffer.concat([noise, noise, Buffer.alloc(300_000, 5)]))
const frame = new Uint8Array(zstdCompressSync(data))

describe('decompressLarge', () => {
  it('decodes a large frame, with and without a declared size', async () => {
    expect(frame.length).toBeGreaterThan(WASM_MIN_COMPRESSED)
    for (const size of [data.length, undefined]) {
      const out = await decompressLarge(frame, size, CAP)
      expect(Buffer.compare(out, data)).toBe(0)
    }
  })

  it('leaves small frames to fzstd', async () => {
    const small = new Uint8Array(zstdCompressSync(new Uint8Array(100)))
    expect(await decompressLarge(small, 100, CAP)).toBeUndefined()
  })

  it('gives up, without hanging, on damaged, truncated and mis-declared frames', async () => {
    const damaged = frame.slice()
    damaged.fill(0xff, 1000, 1100)
    damaged.fill(0xff, 200_000, 200_100)
    const badMagic = frame.slice()
    badMagic[0] ^= 0xff
    expect(await decompressLarge(badMagic, data.length, CAP)).toBeUndefined()
    expect(await decompressLarge(frame.subarray(0, 400_000), data.length, CAP)).toBeUndefined()
    expect(await decompressLarge(frame, data.length - 1, CAP)).toBeUndefined()
    expect(await decompressLarge(frame, data.length + 1, CAP)).toBeUndefined()
    expect(await decompressLarge(frame, undefined, 1000)).toBeUndefined()
    // Noise is stored raw, so damage there may decode; it must only end.
    await decompressLarge(damaged, data.length, CAP)
    // Still usable afterwards.
    expect(Buffer.compare(await decompressLarge(frame, data.length, CAP), data)).toBe(0)
  })

  it('streams a large section in order, and stops on damage or a throwing reader', async () => {
    const file = buildSave([['history', data]])
    const save = await SaveFile.open(bufferSource(file))
    const out = new Uint8Array(data.length)
    expect(await save.streamSection('history', (chunk, at) => out.set(chunk, at))).toBe(data.length)
    expect(Buffer.compare(out, data)).toBe(0)
    let calls = 0
    const stop = () => {
      calls++
      throw new Error('stop here')
    }
    await expect(save.streamSection('history', stop)).rejects.toThrow('stop here')
    expect(calls).toBe(1)
    const entry = save.sectionEntry('history')
    file.fill(0xff, entry.frameOffset + 4, entry.frameOffset + 40)
    await expect(save.streamSection('history', () => {})).rejects.toMatchObject({ kind: 'corrupt' })
  })

  it('reports a damaged large section as corrupt', async () => {
    const file = buildSave([['game_db', data]])
    const save = await SaveFile.open(bufferSource(file))
    expect(Buffer.compare(await save.readSection('game_db'), data)).toBe(0)
    const entry = save.sectionEntry('game_db')
    file.fill(0xff, entry.frameOffset + 4, entry.frameOffset + 40)
    await expect(save.readSection('game_db')).rejects.toMatchObject({ kind: 'corrupt' })
  })
})
