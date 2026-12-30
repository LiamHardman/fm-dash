// The players of a Dataset, a part at a time. A save import has hundreds of thousands, so no
// page asks for all of them: the server filters, sorts and picks (docs/API.md, "Players").

import { useErrorHandling } from '../composables/useErrorHandling.js'
import { apiUrl } from '../utils/apiEndpoint'
import { playersFromList } from '../utils/playerList.js'
import { fetchFullPlayerStats } from './playerService.js'

const listOf = (response) => ({
  ...response,
  players: playersFromList(response.players, response.attributeFormats),
})

// A Dataset can be a moment late after a large import, so one that is not found is asked again.
async function fetchFrom(endpoint, datasetId, { params = {}, ...options } = {}) {
  const query = new URLSearchParams()
  for (const [name, value] of Object.entries(params)) {
    for (const item of [value].flat()) {
      if (item !== null && item !== undefined && item !== '') query.append(name, item)
    }
  }
  const { withRetry } = useErrorHandling()
  const url = apiUrl(`/api/${endpoint}/${encodeURIComponent(datasetId)}`)
  return withRetry(
    async () => {
      const response = await fetch(query.size ? `${url}?${query}` : url, options)
      if (response.ok) return response.json()
      const error = new Error(
        response.status === 404
          ? 'The dataset was not found. It may have expired'
          : `HTTP ${response.status}: ${response.statusText}`
      )
      error.status = response.status
      throw error
    },
    { retries: 3, initialDelay: 200, shouldRetry: ({ status }) => status === 404 }
  )
}

/** What a Dataset has: counts, names, ranges and stats. See datasetSummary in dataset_summary.go. */
export const fetchDatasetSummary = (datasetId) => fetchFrom('dataset-summary', datasetId)

/**
 * The first players of a Dataset that pass the filters, in order.
 * @param {string} datasetId
 * @param {Object} query { filters, sort: { field, direction }, role, statSummary,
 *   without: { club, division }, uids, limit }
 * @returns {Promise<{players: Object[], total: number, browsable: number,
 *   goalkeeperView: boolean, maxTotalStats: number}>} `total` pass the filters, of the
 *   `browsable` that are not left out
 */
export async function queryPlayers(datasetId, query, { signal } = {}) {
  const body = JSON.stringify(query)
  return listOf(await fetchFrom('player-query', datasetId, { method: 'POST', body, signal }))
}

/** Players by uid, as a Map by the uid's text. Those the Dataset does not have are left out. */
export async function fetchPlayersByUid(datasetId, uids) {
  const wanted = [...new Set(uids.map(Number))].filter(Number.isSafeInteger)
  if (wanted.length === 0) return new Map()
  const { players } = await queryPlayers(datasetId, { uids: wanted })
  return new Map(players.map((player) => [String(player.uid), player]))
}

/** One player, or null when they cannot be loaded. */
export async function fetchPlayer(datasetId, uid) {
  try {
    const { data } = await fetchFullPlayerStats(datasetId, uid)
    return data?.player ?? null
  } catch {
    return null
  }
}

/** The divisions that a club's players are in, most common first. */
export async function fetchClubDivisions(datasetId, club) {
  const players = await fetchClubPlayers(datasetId, club)
  const counts = new Map()
  for (const { division } of players) {
    if (division?.trim()) counts.set(division, (counts.get(division) || 0) + 1)
  }
  return [...counts].sort((a, b) => b[1] - a[1]).map(([division]) => division)
}

/** All the players of a club, in every division it is in. */
export async function fetchClubPlayers(datasetId, club) {
  return (await queryPlayers(datasetId, { filters: { club: [club] } })).players
}

/**
 * Who on the market fits a need. See scoutingRequest in src/api/scouting.go.
 * @returns {Promise<{results: Object[], selected: Object?, points: Object[], total: number}>}
 *   `results` are the first as { player, rating, value, peer }, and `selected` is the asked for
 *   player when they come later; `points` are the chart's
 */
export async function fetchScouting(datasetId, request, { signal } = {}) {
  const body = JSON.stringify(request)
  const { players, rows, chart, selectedAt, ...answer } = listOf(
    await fetchFrom('scouting', datasetId, { method: 'POST', body, signal })
  )
  const results = rows.map((row, i) => ({ ...row, player: players[i] }))
  const free = new Set(chart.free)
  return {
    ...answer,
    selected: selectedAt >= 0 ? results.pop() : null,
    results,
    points: chart.uids.map((uid, i) => ({
      uid,
      name: chart.names[i],
      rating: chart.ratings[i],
      age: chart.ages[i],
      fee: chart.fees[i],
      isFree: free.has(i),
      at: chart.at[i],
    })),
  }
}

/** The charts of the Save Analysis page, or a page of its table (saveAnalysisHandler). */
export const fetchSaveAnalysis = (datasetId, part, params, { signal } = {}) =>
  fetchFrom('save-analysis', datasetId, { params: { part, ...params }, signal })

/**
 * The players of the Performance page and the ends of its filters. Without minimums the server
 * chooses them, and says which.
 */
export async function fetchPerformancePlayers(datasetId, { signal, ...params }) {
  return listOf(await fetchFrom('performance-players', datasetId, { params, signal }))
}

/** The cheapest players rated at least minScore in a role. */
export async function fetchSimilarPlayers(datasetId, params) {
  return listOf(await fetchFrom('similar-players', datasetId, { params })).players
}

/**
 * Everyone who can be in the World XI, whatever the formation, with the averages of their leagues.
 * @param {'overall' | 'performance'} by
 */
export async function fetchWorldXiCandidates(datasetId, by) {
  return listOf(await fetchFrom('world-xi', datasetId, { params: { by } }))
}
