import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clearCareerHistoryCache, fetchCareerHistory } from './careerHistoryService.js'

const respond = (status, body) => ({ ok: status < 400, status, json: async () => body })

describe('fetchCareerHistory', () => {
  beforeEach(() => {
    clearCareerHistoryCache()
    globalThis.fetch = vi.fn()
  })
  afterEach(() => vi.useRealTimers())

  it('returns and caches a player’s seasons', async () => {
    fetch.mockResolvedValue(respond(200, { playerUid: 7, seasons: [{ year: 2046 }] }))
    expect(await fetchCareerHistory('ds', 7)).toEqual([{ year: 2046 }])
    expect(await fetchCareerHistory('ds', 7)).toEqual([{ year: 2046 }])
    expect(fetch).toHaveBeenCalledTimes(1)
    expect(fetch.mock.calls[0][0]).toContain('/api/career-history/ds/7')
  })

  it('remembers for a minute that a dataset has no history', async () => {
    vi.useFakeTimers()
    fetch.mockResolvedValue(respond(404, { error: 'career_history_not_found' }))
    expect(await fetchCareerHistory('csv', 1)).toBeNull()
    expect(await fetchCareerHistory('csv', 2)).toBeNull()
    expect(fetch).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(61_000)
    fetch.mockResolvedValue(respond(200, { seasons: [] }))
    expect(await fetchCareerHistory('csv', 2)).toEqual([])
    expect(fetch).toHaveBeenCalledTimes(2)
  })

  it('asks nothing without a dataset or player, and throws on server errors', async () => {
    expect(await fetchCareerHistory(null, 1)).toBeNull()
    expect(await fetchCareerHistory('ds', undefined)).toBeNull()
    expect(fetch).not.toHaveBeenCalled()
    fetch.mockResolvedValue(respond(500, {}))
    await expect(fetchCareerHistory('ds', 3)).rejects.toThrow(/500/)
  })
})
