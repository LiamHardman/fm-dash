import { useErrorHandling } from '../composables/useErrorHandling.js'
import { useProtobufApi } from '../composables/useProtobufApi.js'
import logger from '../utils/logger.js'

const API_ENDPOINT = import.meta.env.VITE_API_ENDPOINT || ''

const getApiEndpoint = () => {
  if (typeof window !== 'undefined' && window.location) {
    // For production, use current protocol and host
    return `${window.location.protocol}//${window.location.host}`
  }
  // Fallback for SSR or testing
  return API_ENDPOINT || 'http://localhost:8080'
}

// If no API_ENDPOINT is set, use the current location
const _resolvedApiEndpoint = API_ENDPOINT || getApiEndpoint()

const parseResponseDataField = (response, contextLabel) => {
  if (response?.data === undefined || response?.data === null) {
    return response
  }

  if (typeof response.data === 'string') {
    try {
      return JSON.parse(response.data)
    } catch (parseError) {
      logger.error(`Error parsing ${contextLabel} data from response:`, parseError)
      throw new Error(`Invalid ${contextLabel} data format`)
    }
  }

  return response.data
}

const fetchJsonResponse = async (url, options = {}) => {
  const response = await fetch(url, {
    ...options,
    headers: {
      ...(options.headers || {}),
      Accept: 'application/json',
    },
  })

  if (!response.ok) {
    throw new Error(`HTTP ${response.status}: ${response.statusText}`)
  }

  const text = await response.text()
  try {
    return JSON.parse(text)
  } catch (parseError) {
    logger.error('Error parsing JSON response:', {
      url,
      contentType: response.headers.get('Content-Type'),
      status: response.status,
      preview: text.slice(0, 80),
      error: parseError.message,
    })
    throw parseError
  }
}

export default {
  async preflightPlayerFile(file) {
    if (!file) {
      throw new Error('Choose a file before checking it')
    }

    const formData = new FormData()
    formData.append('playerFile', file)

    const response = await fetch('/api/upload/preflight', {
      method: 'POST',
      body: formData,
      headers: { Accept: 'application/json' },
    })
    const result = await response.json().catch(() => null)

    if (!response.ok) {
      throw new Error(result?.message || 'We could not check this export.')
    }

    return result
  },

  async uploadPlayerFile(formData, maxSizeBytes = null, onProgress = null) {
    const file = formData.get('playerFile')
    if (!file) {
      throw new Error('No file found in form data')
    }

    try {
      // Use protobuf-aware API for uploads (though uploads always use JSON)
      const { uploadPlayerFile } = useProtobufApi('')
      const response = await uploadPlayerFile(formData, maxSizeBytes, onProgress)
      return response
    } catch (error) {
      logger.error('Upload error in playerService:', error)

      if (error.status === 413) {
        const maxSizeMB = Math.round(maxSizeBytes / (1024 * 1024))
        const newError = new Error(
          maxSizeBytes
            ? `File too large. Maximum size allowed is ${maxSizeMB}MB.`
            : 'File too large.'
        )
        newError.status = 413
        throw newError
      }

      throw error
    }
  },

  async getPlayersByDatasetId(
    datasetId,
    position = null,
    role = null,
    ageRange = null,
    transferValueRange = null,
    maxSalary = null,
    divisionFilter = 'all',
    targetDivision = null,
    positionCompare = 'all',
    _retryCount = 0,
    maxRetries = 3,
    options = {}
  ) {
    if (!datasetId) {
      return Promise.reject(new Error('Dataset ID is required.'))
    }

    const _delay = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

    try {
      // Build query parameters
      const params = {}
      if (position) {
        params.position = position
      }
      if (role) {
        params.role = role
      }
      if (ageRange) {
        if (ageRange.min !== null && ageRange.min !== undefined) {
          params.minAge = ageRange.min.toString()
        }
        if (ageRange.max !== null && ageRange.max !== undefined) {
          params.maxAge = ageRange.max.toString()
        }
      }
      if (transferValueRange) {
        if (transferValueRange.min !== null && transferValueRange.min !== undefined) {
          params.minTransferValue = transferValueRange.min.toString()
        }
        if (transferValueRange.max !== null && transferValueRange.max !== undefined) {
          params.maxTransferValue = transferValueRange.max.toString()
        }
      }
      if (maxSalary !== null && maxSalary !== undefined) {
        params.maxSalary = maxSalary.toString()
      }
      if (divisionFilter && divisionFilter !== 'all') {
        params.divisionFilter = divisionFilter
      }
      if (targetDivision) {
        params.targetDivision = targetDivision
      }
      if (positionCompare && positionCompare !== 'all') {
        params.positionCompare = positionCompare
      }

      // The player list is JSON (streamed by the server; a protobuf Accept would get JSON too).
      const query = new URLSearchParams(params).toString()
      const url = `/api/players/${encodeURIComponent(datasetId)}${query ? `?${query}` : ''}`
      const { withRetry } = useErrorHandling()

      // Use withRetry to handle potential race conditions with exponential backoff
      return await withRetry(() => fetchJsonResponse(url, { signal: options.signal }), {
        retries: maxRetries,
        initialDelay: 200,
        onRetry: (attempt) => {
          logger.warn(`Dataset not found (attempt ${attempt + 1}/${maxRetries + 1}), retrying...`)
        },
        shouldRetry: (error) => error.message?.includes('404'),
      })
    } catch (error) {
      logger.error('Error fetching players by dataset ID in playerService:', error)

      // Provide more specific error messages
      if (error.message?.includes('404')) {
        throw new Error(`Player data not found for ID: ${datasetId}.`)
      }

      throw error
    }
  },

  async getAvailableRoles() {
    try {
      return await fetchJsonResponse('/api/roles')
    } catch (error) {
      logger.error('Error fetching available roles in playerService:', error)
      throw error
    }
  },

  async getConfig(clearCache = false) {
    try {
      return await fetchJsonResponse(`/api/config${clearCache ? '?clear_cache=true' : ''}`)
    } catch (error) {
      logger.error('Error fetching config in playerService:', error)
      return {
        maxUploadSizeMB: 15,
        maxUploadSizeBytes: 15 * 1024 * 1024,
        useScaledRatings: true, // Default to scaled ratings
        datasetRetentionDays: 30, // Default retention period
      }
    }
  },

  async updateConfig(configUpdate) {
    try {
      return await fetchJsonResponse('/api/config', {
        method: 'POST',
        body: JSON.stringify(configUpdate),
      })
    } catch (error) {
      logger.error('Error updating config in playerService:', error)
      throw error
    }
  },

  /**
   * Get client status information including protobuf capabilities
   */
  getClientStatus() {
    const { getClientStatus } = useProtobufApi('')
    return getClientStatus()
  },

  /**
   * Enable or disable protobuf support
   * @param {boolean} enabled - Whether protobuf should be enabled
   */
  setProtobufEnabled(enabled) {
    const { setProtobufEnabled } = useProtobufApi('')
    setProtobufEnabled(enabled)
  },
}

/**
 * Fetch detailed player stats for a single player
 * @param {string} datasetID - The dataset ID
 * @param {number} playerUID - The player UID (numeric, not UUID)
 * @returns {Promise<Object>} - Detailed player data
 */
export async function fetchFullPlayerStats(datasetID, playerUID) {
  const startTime = performance.now()
  try {
    // Use protobuf-aware API for detailed player stats
    const { get } = useProtobufApi('')
    const url = `/api/fullplayerstats/${datasetID}/${playerUID}`

    logger.info('Starting fetchFullPlayerStats API call', {
      dataset_id: datasetID,
      player_uid: playerUID,
      url: url,
    })

    const response = await get(url, {}, 'api.GenericResponse')

    const apiTime = performance.now() - startTime
    logger.info('fetchFullPlayerStats API call completed', {
      dataset_id: datasetID,
      player_uid: playerUID,
      api_time_ms: Math.round(apiTime),
    })

    // Handle protobuf response structure where data is in the data field
    if (response.data !== undefined && response.data !== null) {
      const parsedData = parseResponseDataField(response, 'detailed player')
      const totalTime = performance.now() - startTime
      logger.info('fetchFullPlayerStats parsing completed', {
        dataset_id: datasetID,
        player_uid: playerUID,
        total_time_ms: Math.round(totalTime),
        parse_time_ms: Math.round(totalTime - apiTime),
      })
      return { data: parsedData, format: 'json' }
    }

    // Fallback for JSON responses or direct data objects
    const totalTime = performance.now() - startTime
    logger.info('fetchFullPlayerStats completed (fallback)', {
      dataset_id: datasetID,
      player_uid: playerUID,
      total_time_ms: Math.round(totalTime),
    })
    return { data: response, format: 'json' }
  } catch (error) {
    const errorTime = performance.now() - startTime
    logger.error('Error fetching full player stats:', {
      error: error.message,
      dataset_id: datasetID,
      player_uid: playerUID,
      time_ms: Math.round(errorTime),
    })
    throw error
  }
}

/**
 * How a player's performance stats rank among other players.
 * @param {string} datasetID
 * @param {number|string} playerUID
 * @param {string} division Who to compare with: "all", "top5" or "same" (the player's division)
 * @returns {Promise<Object>} Percentile per stat, per position group; negative without a value
 */
export async function fetchPlayerPercentiles(datasetID, playerUID, division) {
  const { withRetry } = useErrorHandling()
  return withRetry(
    async () => {
      const response = await fetch(`/api/player-percentiles/${encodeURIComponent(datasetID)}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          playerUID: String(playerUID),
          compareDivision: division,
          // Every position group, rather than one.
          comparePosition: 'Global',
        }),
      })
      if (!response.ok) {
        const error = new Error(`HTTP ${response.status}: ${response.statusText}`)
        error.status = response.status
        throw error
      }
      return response.json()
    },
    { retries: 3, initialDelay: 1000, shouldRetry: ({ status }) => !(status < 500) }
  )
}

/**
 * Fetch detailed team or nation data
 * @param {string} datasetID - The dataset ID
 * @param {string} type - "team" or "nation"
 * @param {string} name - The team or nation name
 * @param {string} [division] - For a team: tells clubs that share a name apart in save imports
 * @returns {Promise<Object>} - Detailed team/nation data with all players; a team also has
 *   its division and ratings ({bestOverall, attRating, midRating, defRating})
 */
export async function fetchTeamData(datasetID, type, name, division = '') {
  try {
    const query = division ? `?division=${encodeURIComponent(division)}` : ''
    const url = `/api/team-data/${datasetID}/${type}/${encodeURIComponent(name)}${query}`

    const responseData = await fetchJsonResponse(url)

    // Handle protobuf response structure where data is in the data field
    if (responseData.data !== undefined && responseData.data !== null) {
      return { data: parseResponseDataField(responseData, 'team'), format: 'json' }
    }

    // Fallback for JSON responses or direct data objects
    return { data: responseData, format: 'json' }
  } catch (error) {
    logger.error('Error fetching team data:', error)
    throw error
  }
}

/**
 * Fetch a capped ranked player pool for a nation.
 * @param {string} datasetID - The dataset ID
 * @param {string} nationName - The nation name
 * @param {number} limit - Maximum number of players to return
 * @returns {Promise<Object>} - Nation data with a capped player list
 */
export async function fetchNationTopPlayers(datasetID, nationName, limit = 35) {
  try {
    const url = `/api/nation-top-players/${datasetID}/${encodeURIComponent(nationName)}?limit=${limit}`

    const responseData = await fetchJsonResponse(url)

    if (responseData.data !== undefined && responseData.data !== null) {
      return { data: parseResponseDataField(responseData, 'nation top players'), format: 'json' }
    }

    return { data: responseData, format: 'json' }
  } catch (error) {
    logger.error('Error fetching nation top players:', error)
    throw error
  }
}

/**
 * Fetch compact summary ratings for all nations in a dataset.
 * @param {string} datasetID - The dataset ID
 * @returns {Promise<Array>} - Nation summaries with aggregate ratings only
 */
export async function fetchNationsSummary(datasetID) {
  try {
    const url = `/api/nations-summary/${datasetID}`
    return await fetchJsonResponse(url)
  } catch (error) {
    logger.error('Error fetching nations summary:', error)
    throw error
  }
}

/**
 * Fetch top teams data across all divisions
 * @param {string} datasetID - The dataset ID
 * @param {number} limit - Maximum number of teams to return (default: 100)
 * @returns {Promise<Array>} - Array of top teams with ratings
 */
export async function fetchTopTeams(datasetID, limit = 100) {
  try {
    // Use protobuf-aware API for top teams data
    const { get } = useProtobufApi('')
    const url = `/api/top-teams/${datasetID}?limit=${limit}`

    const response = await get(url, {}, 'api.GenericResponse')

    // Handle protobuf response structure where data is in the data field
    if (response.data !== undefined && response.data !== null) {
      return parseResponseDataField(response, 'top teams')
    }

    // Fallback for JSON responses or direct data objects
    return response
  } catch (error) {
    logger.error('Error fetching top teams data:', error)
    throw error
  }
}

/**
 * Fetch detailed performance data for the performance page
 * @param {string} datasetID - The dataset ID
 * @param {Object} filters - Optional filters for the performance data
 * @returns {Promise<Object>} - Performance data with all players and their detailed attributes
 */
export async function fetchPerformanceData(datasetID, filters = {}) {
  try {
    // Use protobuf-aware API for performance data
    const { get } = useProtobufApi('')

    // Build query parameters
    const params = new URLSearchParams()
    if (filters.position) params.append('position', filters.position)
    if (filters.role) params.append('role', filters.role)
    if (filters.minAge) params.append('minAge', filters.minAge.toString())
    if (filters.maxAge) params.append('maxAge', filters.maxAge.toString())
    if (filters.minTransferValue)
      params.append('minTransferValue', filters.minTransferValue.toString())
    if (filters.maxTransferValue)
      params.append('maxTransferValue', filters.maxTransferValue.toString())
    if (filters.maxSalary) params.append('maxSalary', filters.maxSalary.toString())
    if (filters.divisionFilter) params.append('divisionFilter', filters.divisionFilter)
    if (filters.targetDivision) params.append('targetDivision', filters.targetDivision)
    if (filters.positionCompare) params.append('positionCompare', filters.positionCompare)

    const url = `/api/performance/${datasetID}?${params.toString()}`

    const response = await get(url, {}, 'api.GenericResponse')

    // Handle protobuf response structure where data is in the data field
    if (response.data !== undefined && response.data !== null) {
      return { data: parseResponseDataField(response, 'performance'), format: 'json' }
    }

    // Fallback for JSON responses or direct data objects
    return { data: response, format: 'json' }
  } catch (error) {
    logger.error('Error fetching performance data:', error)
    throw error
  }
}

export async function findPlayerUpgrades(request) {
  try {
    // Use protobuf-aware API for upgrade finder
    const { post } = useProtobufApi('')

    const response = await post('/api/upgrade-finder', request, {}, 'api.GenericResponse')

    // Handle protobuf response structure where data is in the data field
    if (response.data !== undefined && response.data !== null) {
      return { data: parseResponseDataField(response, 'upgrade finder'), format: 'json' }
    }

    // Fallback for JSON responses or direct data objects
    return { data: response, format: 'json' }
  } catch (error) {
    logger.error('Error finding player upgrades:', error)
    throw error
  }
}
