/**
 * useProtobufApi - Composable for making API requests with protobuf support
 */

import { computed, ref } from 'vue'
import logger from '../utils/logger.js'
import protobufClient from '../utils/protobufClient.js'

// Performance metrics
const metrics = {
  totalRequests: 0,
  protobufRequests: 0,
  jsonRequests: 0,
  failedRequests: 0,
  averageRequestTime: 0,
  averagePayloadSize: 0,
  lastRequestTime: 0,
  fallbacks: {},
  errorsByType: {},
}

// Get base URL from configuration
const getBaseURL = () => {
  try {
    if (window.APP_CONFIG?.API_BASE_URL) {
      return window.APP_CONFIG.API_BASE_URL
    }
    return '/api'
  } catch (error) {
    logger.warn('Error getting API base URL, using default:', error)
    return '/api'
  }
}

// The server explains what is wrong with a file in its `message`.
const createUploadError = (status, body = '') => {
  let message
  try {
    message = JSON.parse(body).message
  } catch {
    // For example the HTML of a proxy.
  }
  const error = new Error(message || `Upload failed with status ${status}`)
  error.status = status
  return error
}

export function useProtobufApi(initialBaseURL) {
  const baseURL = ref(initialBaseURL || getBaseURL())
  const isLoading = ref(false)

  /**
   * Make a protobuf request with fallback to JSON
   */
  const protobufRequest = async (url, options, messageType) => {
    const requestStartTime = performance.now()

    try {
      isLoading.value = true

      // Use protobufClient to make the request
      const response = await protobufClient.fetchWithProtobuf(url, options, messageType)

      // Update metrics
      const endTime = performance.now()
      updateMetrics(response, endTime - requestStartTime)

      if (response._protobuf) {
        // Track fallbacks for monitoring
        if (response._protobuf.fallbackReason) {
          metrics.fallbacks = metrics.fallbacks || {}
          metrics.fallbacks[response._protobuf.fallbackReason] =
            (metrics.fallbacks[response._protobuf.fallbackReason] || 0) + 1
        }
      }

      return response
    } catch (error) {
      if (error.name === 'AbortError') {
        logger.info('Request aborted by user', { url })
        throw error
      }

      // Update failed request count
      metrics.failedRequests++

      // Collect detailed error information for logging
      const errorDetails = {
        url,
        messageType,
        errorType: error.name,
        errorMessage: error.message,
        requestDuration: performance.now() - requestStartTime,
      }

      // Add specific error details based on error type
      if (error.name === 'ProtobufDecodingError') {
        errorDetails.bufferSize = error.bufferSize
        errorDetails.originalError = error.originalError?.message
      } else if (error.name === 'ProtobufApiError') {
        errorDetails.status = error.status
        errorDetails.errorCode = error.errorCode
        errorDetails.details = error.details
      }

      // Log detailed error information
      logger.error('API request failed', errorDetails)

      // Track error types for monitoring
      metrics.errorsByType = metrics.errorsByType || {}
      metrics.errorsByType[error.name] = (metrics.errorsByType[error.name] || 0) + 1

      // Enhance error with additional context
      error.requestUrl = url
      error.messageType = messageType
      error.requestTime = new Date().toISOString()

      throw error
    } finally {
      isLoading.value = false
    }
  }

  /**
   * Update performance metrics
   * @param {Object} response - API response
   * @param {number} requestTime - Request time in milliseconds
   */
  const updateMetrics = (response, requestTime) => {
    metrics.lastRequestTime = requestTime
    metrics.totalRequests++

    // Update average request time
    metrics.averageRequestTime =
      (metrics.averageRequestTime * (metrics.totalRequests - 1) + requestTime) /
      metrics.totalRequests

    // Update format-specific metrics
    if (response._protobuf) {
      if (response._protobuf.format === 'protobuf') {
        metrics.protobufRequests++
      } else {
        metrics.jsonRequests++
      }

      // Update payload size metrics
      if (response._protobuf.payloadSize) {
        metrics.averagePayloadSize =
          (metrics.averagePayloadSize * (metrics.totalRequests - 1) +
            response._protobuf.payloadSize) /
          metrics.totalRequests
      }
    }
  }

  /**
   * Make a GET request with protobuf support
   * @param {string} url - API endpoint
   * @param {Object} params - Query parameters
   * @param {string} messageType - Protobuf message type
   */
  const get = async (url, params, messageType, options = {}) => {
    const queryString = new URLSearchParams(params).toString()
    const fullUrl = queryString ? `${url}?${queryString}` : url

    return protobufRequest(
      fullUrl,
      {
        ...options,
        method: 'GET',
      },
      messageType
    )
  }

  /**
   * Make a POST request with protobuf support
   * @param {string} url - API endpoint
   * @param {Object} data - Request body
   * @param {Object} options - Additional options
   * @param {string} messageType - Protobuf message type
   */
  const post = async (url, data, options, messageType) => {
    const config = {
      method: 'POST',
      ...options,
    }

    if (data instanceof FormData) {
      // Remove Content-Type header for FormData (let browser set it)
      config.headers = undefined
    } else if (data) {
      config.body = JSON.stringify(data)
    }

    return protobufRequest(url, config, messageType)
  }

  /**
   * Upload player file with progress tracking
   * @param {FormData} formData - The file, as `playerFile`
   * @param {number|null} maxSizeBytes - Refuse larger files; null leaves it to the server
   * @param {Function} onProgress - Called with the percentage sent
   */
  const uploadPlayerFile = async (formData, maxSizeBytes = null, onProgress = null) => {
    if (maxSizeBytes && formData.get('playerFile')?.size > maxSizeBytes) {
      throw createUploadError(413)
    }

    // Use standard fetch for uploads without progress tracking
    if (!onProgress) {
      const response = await fetch('/api/upload', {
        method: 'POST',
        headers: { Accept: 'application/json' },
        body: formData,
      })
      if (!response.ok) throw createUploadError(response.status, await response.text())
      return response.json()
    }

    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest()
      xhr.upload.addEventListener('progress', ({ lengthComputable, loaded, total }) => {
        if (lengthComputable) onProgress((loaded / total) * 100)
      })
      xhr.addEventListener('load', () => {
        if (xhr.status < 200 || xhr.status >= 300) {
          reject(createUploadError(xhr.status, xhr.responseText))
          return
        }
        try {
          resolve(JSON.parse(xhr.responseText))
        } catch {
          reject(new Error('Invalid JSON response from server'))
        }
      })
      xhr.addEventListener('error', () => reject(new Error('Upload failed due to network error')))
      xhr.open('POST', '/api/upload')
      xhr.setRequestHeader('Accept', 'application/json')
      xhr.send(formData)
    })
  }

  /**
   * Get client status and capabilities
   */
  const getClientStatus = () => {
    return {
      ...protobufClient.getStatus(),
      baseURL: baseURL.value,
      isLoading: isLoading.value,
      metrics: { ...metrics },
    }
  }

  /**
   * Enable or disable protobuf support
   */
  const setProtobufEnabled = (enabled) => {
    protobufClient.setProtobufEnabled(enabled)
  }

  return {
    // State
    isLoading: computed(() => isLoading.value),
    baseURL: computed(() => baseURL.value),

    // Methods
    get,
    post,
    uploadPlayerFile,
    getClientStatus,
    setProtobufEnabled,

    // Metrics
    metrics: computed(() => ({ ...metrics })),
  }
}
