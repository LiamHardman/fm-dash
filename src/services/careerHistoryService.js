// Career history of one player in a save-import Dataset (src/api/career_history.go).

import { apiUrl } from '../utils/apiEndpoint.js'

const cache = new Map()
// Datasets known to have no career history (CSV imports, or saves imported before it), so
// opening other players doesn't ask again. Forgotten after a minute: a fresh save import's
// history arrives a few seconds after its dataset.
const withoutHistory = new Map()
const WITHOUT_HISTORY_MS = 60_000

/**
 * @returns {Promise<object[]|null>} the player's seasons, or null when the Dataset has no
 *   career history
 */
export async function fetchCareerHistory(datasetId, playerUid) {
  if (!datasetId || playerUid === undefined || playerUid === null || playerUid === '') return null
  const knownWithout = withoutHistory.get(datasetId)
  if (knownWithout !== undefined && Date.now() - knownWithout < WITHOUT_HISTORY_MS) return null
  const key = `${datasetId}/${playerUid}`
  if (cache.has(key)) return cache.get(key)
  const response = await fetch(
    apiUrl(`/api/career-history/${encodeURIComponent(datasetId)}/${encodeURIComponent(playerUid)}`),
    { headers: { Accept: 'application/json' } }
  )
  if (response.status === 404) {
    withoutHistory.set(datasetId, Date.now())
    return null
  }
  if (!response.ok) throw new Error(`Career history request failed (${response.status})`)
  const body = await response.json()
  const seasons = Array.isArray(body?.seasons) ? body.seasons : []
  cache.set(key, seasons)
  return seasons
}

/** Test hook. */
export function clearCareerHistoryCache() {
  cache.clear()
  withoutHistory.clear()
}
