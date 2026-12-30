// Career history and monthly attributes of one player in a save-import Dataset
// (src/api/career_history.go).

import { apiUrl } from '../utils/apiEndpoint.js'

// Promises, so that two parts of a dialog that ask at once share a request.
const cache = new Map()
// Datasets known to have no career history (CSV imports, or saves imported before it), so
// opening other players doesn't ask again. Forgotten after a minute: a fresh save import's
// history arrives a few seconds after its dataset.
const withoutHistory = new Map()
const WITHOUT_HISTORY_MS = 60_000

async function requestPlayer(datasetId, playerUid) {
  const response = await fetch(
    apiUrl(`/api/career-history/${encodeURIComponent(datasetId)}/${encodeURIComponent(playerUid)}`),
    { headers: { Accept: 'application/json' } }
  )
  if (response.status === 404) {
    withoutHistory.set(datasetId, Date.now())
    return null
  }
  if (!response.ok) throw new Error(`Career history request failed (${response.status})`)
  return response.json()
}

/** The response for the player, or null when the Dataset has no career history. */
async function fetchPlayer(datasetId, playerUid) {
  if (!datasetId || playerUid === undefined || playerUid === null || playerUid === '') return null
  const knownWithout = withoutHistory.get(datasetId)
  if (knownWithout !== undefined && Date.now() - knownWithout < WITHOUT_HISTORY_MS) return null
  const key = `${datasetId}/${playerUid}`
  if (!cache.has(key)) cache.set(key, requestPlayer(datasetId, playerUid))
  const request = cache.get(key)
  const forget = () => cache.get(key) === request && cache.delete(key)
  try {
    const body = await request
    // Everyone's careers may land after the managed club's: ask again next time.
    if (!body || body.teamOnly) forget()
    return body
  } catch (error) {
    forget()
    throw error
  }
}

/**
 * @returns {Promise<{seasons: object[], teamOnly: boolean}|null>} the player's seasons, or null
 *   when the Dataset has no career history. teamOnly: it has only those of the managed club's
 *   players, and this is not one
 */
export async function fetchCareer(datasetId, playerUid) {
  const body = await fetchPlayer(datasetId, playerUid)
  if (!body) return null
  return {
    seasons: Array.isArray(body.seasons) ? body.seasons : [],
    teamOnly: body.teamOnly === true,
  }
}

/**
 * @returns {Promise<object[]|null>} the player's seasons, or null when the Dataset has no
 *   career history
 */
export async function fetchCareerHistory(datasetId, playerUid) {
  return (await fetchCareer(datasetId, playerUid))?.seasons ?? null
}

/**
 * @returns {Promise<{attributes: string[], end: string, snapshots: number[][]}|null>} the
 *   player's attributes each month (see utils/playerProgress.js), or null when the save has
 *   none: the game keeps them for the user's own players only
 */
export async function fetchPlayerProgress(datasetId, playerUid) {
  const body = await fetchPlayer(datasetId, playerUid)
  return body?.progress?.snapshots?.length > 0 ? body.progress : null
}

/**
 * A player's attributes, role ratings and card stats in an earlier month, under the names that
 * players have them by.
 * @param {string} month YYYY-MM, one that fetchPlayerProgress has a snapshot of
 */
export async function fetchPlayerMonth(datasetId, playerUid, month) {
  const path = [datasetId, playerUid, month].map(encodeURIComponent).join('/')
  const response = await fetch(apiUrl(`/api/career-history/${path}`), {
    headers: { Accept: 'application/json' },
  })
  if (!response.ok) throw new Error(`Player month request failed (${response.status})`)
  return response.json()
}

/**
 * How the Overall of the managed club's players moved over the last months
 * (src/api/career_trends.go). The browser keeps the answer and asks whether it still holds.
 * @returns {Promise<{end: string, players: Record<string, number[]>}|null>} by player UID, oldest
 *   first, one value a month up to `end` (YYYY-MM); null when the Dataset has no career history
 */
export async function fetchOverallTrends(datasetId) {
  const response = await fetch(
    apiUrl(`/api/career-history/${encodeURIComponent(datasetId)}/overall-trends`),
    { headers: { Accept: 'application/json' } }
  )
  if (response.status === 404) return null
  if (!response.ok) throw new Error(`Overall trends request failed (${response.status})`)
  return response.json()
}

/** Test hook. */
export function clearCareerHistoryCache() {
  cache.clear()
  withoutHistory.clear()
}
