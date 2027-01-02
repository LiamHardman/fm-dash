import playerService from '../services/playerService.js'
import { apiUrl } from './apiEndpoint'

/**
 * Where the demo opens: My Team of the server's demo Dataset (demoDatasetID in
 * src/api/dataset_rewrite.go), or null when this server doesn't have that Dataset.
 * @returns {Promise<string|null>}
 */
export async function findDemoRoute() {
  const { demoDatasetId } = await playerService.getConfig()
  if (!demoDatasetId) return null
  try {
    const response = await fetch(apiUrl(`/api/dataset-status/${encodeURIComponent(demoDatasetId)}`))
    return response.ok ? `/my-team/${demoDatasetId}` : null
  } catch (_e) {
    return null
  }
}
