import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import {
  fetchClubDivisions,
  fetchDatasetSummary,
  fetchPerformancePlayers,
  fetchPlayer,
  fetchPlayersByUid,
  fetchScouting,
  queryPlayers,
} from './datasetPlayers'

const status = (code) => new Response('', { status: code, statusText: 'Nope' })

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('fetch', vi.fn())
  vi.spyOn(console, 'error').mockImplementation(() => {})
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

// Runs the timers between the attempts too.
const settle = async (promise) => {
  const result = Promise.allSettled([promise])
  await vi.runAllTimersAsync()
  const [{ value, reason }] = await result
  return { value, message: reason?.message }
}

it('waits for a dataset that is not there yet', async () => {
  fetch.mockResolvedValueOnce(status(404)).mockResolvedValueOnce(Response.json({ playerCount: 3 }))
  expect((await settle(fetchDatasetSummary('a b'))).value).toEqual({ playerCount: 3 })
  expect(fetch.mock.calls[0][0]).toBe('/api/dataset-summary/a%20b')
})

it('gives up on a missing dataset after a few attempts, and on other failures at once', async () => {
  fetch.mockImplementation(async () => status(404))
  expect((await settle(fetchDatasetSummary('x'))).message).toContain('not found')
  expect(fetch).toHaveBeenCalledTimes(4)
  fetch.mockClear().mockImplementation(async () => status(500))
  expect((await settle(fetchDatasetSummary('x'))).message).toBe('HTTP 500: Nope')
  expect(fetch).toHaveBeenCalledTimes(1)
})

it('sends a query, and lists the players as the pages use them', async () => {
  fetch.mockResolvedValue(
    Response.json({ total: 1, players: [{ uid: 1, age: '25', overall: 70 }] })
  )
  const query = { filters: { minOverall: 60 }, sort: { field: 'age', direction: 'asc' } }
  const { total, players } = await queryPlayers('save', query)
  expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual(query)
  expect(total).toBe(1)
  expect(players[0]).toMatchObject({ age: 25, Overall: 70, shortPositions: [], attributes: {} })
})

it('repeats a parameter for each value, and leaves out those without', async () => {
  fetch.mockResolvedValue(Response.json({ players: [] }))
  await fetchPerformancePlayers('save', { division: ['A', 'B'], position: [], minOverall: 0 })
  expect(fetch.mock.calls[0][0]).toBe(
    '/api/performance-players/save?division=A&division=B&minOverall=0'
  )
})

it('finds players by uid, whether a number or a text', async () => {
  fetch.mockResolvedValue(Response.json({ players: [{ uid: 7 }] }))
  const found = await fetchPlayersByUid('save', ['7', 7, 9])
  expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ uids: [7, 9] })
  expect([...found.keys()]).toEqual(['7'])
  expect(await fetchPlayersByUid('save', [])).toEqual(new Map())
  expect(fetch).toHaveBeenCalledTimes(1)
})

it("lists a club's divisions, most common first", async () => {
  const players = ['B', 'A', '', 'A'].map((division) => ({ division }))
  fetch.mockResolvedValue(Response.json({ players }))
  expect(await fetchClubDivisions('save', 'Ajax')).toEqual(['A', 'B'])
})

it('gives null for a player that cannot be loaded', async () => {
  fetch.mockImplementation(async () => status(500))
  expect((await settle(fetchPlayer('save', 1))).value).toBeNull()
})

it('reads the results of a search, its chart, and someone from further down', async () => {
  fetch.mockResolvedValue(
    Response.json({
      total: 90,
      rows: [
        { rating: 80, value: 55 },
        { rating: 60, value: null },
      ],
      selectedAt: 70,
      chart: {
        ...{ uids: [1, 2], names: ['A', 'B'], ratings: [80, 60], ages: [20, 30] },
        ...{ fees: [5, 0], free: [1], at: [0, 70] },
      },
      players: [{ uid: 1 }, { uid: 2 }],
    })
  )
  const { total, results, selected, points } = await fetchScouting('save', { view: 'free' })
  expect(total).toBe(90)
  expect(results).toMatchObject([{ rating: 80, value: 55, player: { uid: 1 } }])
  expect(selected).toMatchObject({ rating: 60, value: null, player: { uid: 2 } })
  expect(points[1]).toEqual({
    ...{ uid: 2, name: 'B', rating: 60, age: 30, fee: 0, isFree: true, at: 70 },
  })
})
