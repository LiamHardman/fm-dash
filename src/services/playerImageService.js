// A player's dynamic (AI-generated) card image (src/api/player_images.go).

import { apiUrl } from '../utils/apiEndpoint.js'

const imagePath = (datasetId, uid) =>
  `/api/player-images/${encodeURIComponent(datasetId)}/${encodeURIComponent(uid)}`

async function readResponse(response) {
  const body = await response.json().catch(() => null)
  if (response.ok) return body
  const error = new Error(body?.message || body?.error || `Request failed (${response.status})`)
  error.code = body?.error_code
  throw error
}

/** The stored image's metadata (`image`, null without one), the player's looks and the poses. */
export async function fetchPlayerImage(datasetId, uid) {
  return readResponse(
    await fetch(apiUrl(imagePath(datasetId, uid)), { headers: { Accept: 'application/json' } })
  )
}

/** Which players of the Dataset have an image: `[{datasetId, playerUid, generatedAt}]`. */
export async function fetchPlayerImageList(datasetId) {
  const body = await readResponse(
    await fetch(apiUrl(`/api/player-images/${encodeURIComponent(datasetId)}`), {
      headers: { Accept: 'application/json' },
    })
  )
  return body?.images ?? []
}

/**
 * Generate an image. This is billed to the user's API key, so call it only on their request.
 * @param {{pose: string, mode: 'new'|'edit', replace: boolean}} options
 * @param {object} headers llmRequestHeaders()
 */
export async function generatePlayerImage(datasetId, uid, options, headers) {
  return readResponse(
    await fetch(apiUrl(imagePath(datasetId, uid)), {
      method: 'POST',
      headers,
      body: JSON.stringify(options),
    })
  )
}

/** The picture's URL, which changes with every new image so that no old one stays cached. */
export function playerImageUrl(image) {
  if (!image) return ''
  const version = encodeURIComponent(image.generatedAt)
  return apiUrl(`${imagePath(image.datasetId, image.playerUid)}/image?v=${version}`)
}
