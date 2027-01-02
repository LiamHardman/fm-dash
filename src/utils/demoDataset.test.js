import { afterEach, describe, expect, it, vi } from 'vitest'
import playerService from '../services/playerService.js'
import { findDemoRoute } from './demoDataset.js'

vi.mock('../services/playerService.js', () => ({ default: { getConfig: vi.fn() } }))

describe('findDemoRoute', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('opens My Team of the demo when the server has it', async () => {
    playerService.getConfig.mockResolvedValue({ demoDatasetId: 'abc' })
    const fetchMock = vi.fn().mockResolvedValue({ ok: true })
    vi.stubGlobal('fetch', fetchMock)
    expect(await findDemoRoute()).toBe('/my-team/abc')
    expect(fetchMock.mock.calls[0][0]).toContain('/api/dataset-status/abc')
  })

  it('has no route when the server lacks the dataset, or names none', async () => {
    playerService.getConfig.mockResolvedValue({ demoDatasetId: 'abc' })
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false, status: 404 }))
    expect(await findDemoRoute()).toBeNull()
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')))
    expect(await findDemoRoute()).toBeNull()
    playerService.getConfig.mockResolvedValue({})
    expect(await findDemoRoute()).toBeNull()
  })
})
