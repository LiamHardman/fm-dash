import { defineStore } from 'pinia'
import { computed, ref, shallowRef } from 'vue'
import { fetchDatasetSummary } from '../services/datasetPlayers.js'
import playerService from '../services/playerService.js'
import { PerformanceTracker } from '../utils/performance.js'
import uploadFlowProfiler from '../utils/performanceProfiler.js'
import { useRecentDatasetsStore } from './recentDatasetsStore.js'

export const usePlayerStore = defineStore('player', () => {
  // What the open Dataset has (see fetchDatasetSummary), but not its players: pages ask for those
  // they show. Null until it is loaded.
  const summary = shallowRef(null)
  // Goes up when the players of the open Dataset may have changed: pages then ask again.
  const revision = ref(0)
  // The summary being loaded, shared by everyone who asks for the same one: { id, promise }.
  let summaryLoad = null
  const currentDatasetId = ref(sessionStorage.getItem('currentDatasetId') || null)
  const detectedCurrencySymbol = ref(sessionStorage.getItem('detectedCurrencySymbol') || '£')
  const loading = ref(false)
  const error = ref('')
  const allAvailableRoles = ref([])
  // The dataset they are of: datasets of different games have different roles.
  let rolesDatasetId = null
  const protobufMetrics = ref({
    enabled: false,
    compressionRatio: 0,
    requestCount: 0,
    averagePayloadSize: 0,
  })

  const namesOf = (kind) => computed(() => summary.value?.[kind] ?? [])
  const uniqueClubs = namesOf('clubs')
  const uniqueNationalities = namesOf('nationalities')
  const uniqueMediaHandlings = namesOf('mediaHandlings')
  const uniquePersonalities = namesOf('personalities')
  const uniqueDivisions = namesOf('divisions')

  const datasetTransferValueRange = computed(() => {
    if (!summary.value?.playerCount) return { min: 0, max: 100000000 }
    const min = Math.max(0, summary.value.minTransferValue)
    const max = summary.value.maxTransferValue
    // A range slider needs room between its ends.
    return { min, max: max > min ? max : min + 50000 }
  })

  async function uploadPlayerFile(formData, maxSizeBytes = null, onProgress = null) {
    // Start profiling the upload flow
    uploadFlowProfiler.startUploadFlow()

    const tracker = new PerformanceTracker('Upload Process')
    loading.value = true
    error.value = ''

    try {
      // Stage 1: Upload file (onProgress handles this)
      uploadFlowProfiler.markStep('file_upload_start')
      tracker.checkpoint('Starting upload')
      // The answer needs no players: pages ask for those they show.
      formData.set('echo', 'none')
      const response = await playerService.uploadPlayerFile(formData, maxSizeBytes, onProgress)
      uploadFlowProfiler.markStep('file_upload_end', {
        playerCount: response.playerCount,
      })
      tracker.checkpoint('Upload completed')

      uploadFlowProfiler.markStep('session_storage_start')
      summary.value = null
      currentDatasetId.value = response.datasetId
      detectedCurrencySymbol.value = response.detectedCurrencySymbol || '£'
      sessionStorage.setItem('currentDatasetId', currentDatasetId.value)
      sessionStorage.setItem('detectedCurrencySymbol', detectedCurrencySymbol.value)
      uploadFlowProfiler.markStep('session_storage_end')
      tracker.checkpoint('Session storage updated')

      // Record this upload in the cross-session recent-datasets history (used
      // by the dashboard home) so users can jump back into a past save.
      try {
        const uploadedFile = formData.get('playerFile')
        useRecentDatasetsStore().recordDataset({
          datasetId: response.datasetId,
          label: uploadedFile?.name || 'FM Save',
          playerCount: response.playerCount || 0,
        })
      } catch (_e) {}

      // Stage 2 & 3: what the Dataset has, and its roles
      if (onProgress) onProgress(80)
      uploadFlowProfiler.markStep('api_calls_start')
      await Promise.all([loadSummary(response.datasetId), fetchAllAvailableRoles()])
      uploadFlowProfiler.markStep('api_calls_end')
      tracker.checkpoint('Data fetching completed')

      // Stage 4: Complete
      if (onProgress) onProgress(100)
      tracker.finish()

      uploadFlowProfiler.endUploadFlow()
      return response
    } catch (e) {
      uploadFlowProfiler.markStep('error_handling', { error: e.message })
      tracker.checkpoint('Error occurred')
      if (e.status === 413 && e.message) {
        error.value = e.message
      } else {
        error.value = `Failed to process file: ${e.message || 'Unknown error'}`
      }
      resetState()
      uploadFlowProfiler.endUploadFlow()
      throw e
    } finally {
      loading.value = false
    }
  }

  function loadSummary(datasetId) {
    if (summaryLoad?.id === datasetId) return summaryLoad.promise
    const load = { id: datasetId }
    const run = async () => {
      try {
        const loaded = await fetchDatasetSummary(datasetId)
        if (summaryLoad !== load) return
        summary.value = loaded
        currentDatasetId.value = datasetId
        detectedCurrencySymbol.value = loaded.currencySymbol || '£'
        sessionStorage.setItem('currentDatasetId', datasetId)
        sessionStorage.setItem('detectedCurrencySymbol', detectedCurrencySymbol.value)
      } catch (e) {
        if (summaryLoad === load) error.value = `Failed to load the dataset: ${e.message}`
        throw e
      } finally {
        if (summaryLoad === load) {
          summaryLoad = null
          loading.value = false
        }
      }
    }
    summaryLoad = load
    loading.value = true
    error.value = ''
    load.promise = run()
    return load.promise
  }

  /** Opens a Dataset: loads what it has, unless it is the one already open. */
  async function openDataset(datasetId) {
    if (summary.value && currentDatasetId.value === datasetId && !summaryLoad) return
    if (currentDatasetId.value !== datasetId) summary.value = null
    await loadSummary(datasetId)
  }

  /** After a change to the open Dataset's players or their ratings: pages show the new ones. */
  async function refreshDataset() {
    const opened = summaryLoad?.id ?? (summary.value && currentDatasetId.value)
    summaryLoad = null // it may have the old state
    try {
      if (opened) await loadSummary(opened)
    } finally {
      revision.value++
    }
  }

  async function fetchAllAvailableRoles(force = false) {
    const datasetId = currentDatasetId.value
    if (allAvailableRoles.value.length > 0 && rolesDatasetId === datasetId && !force) return
    try {
      const response = await playerService.getAvailableRoles(datasetId)
      if (datasetId !== currentDatasetId.value) return // another dataset opened meanwhile

      // Update protobuf metrics if available
      if (response._protobuf) {
        updateProtobufMetrics(response._protobuf)
      }

      // Extract roles from response (handle both protobuf and JSON formats)
      const roles = response.roles || response
      allAvailableRoles.value = Array.isArray(roles) ? roles.sort() : []
      rolesDatasetId = datasetId
    } catch (_e) {
      if (datasetId !== currentDatasetId.value) return
      allAvailableRoles.value = []
    }
  }

  function resetState() {
    summaryLoad = null
    loading.value = false
    summary.value = null
    currentDatasetId.value = null
    detectedCurrencySymbol.value = '£'
    allAvailableRoles.value = []
    sessionStorage.removeItem('currentDatasetId')
    sessionStorage.removeItem('detectedCurrencySymbol')
  }

  /**
   * Update protobuf metrics based on API response
   * @param {Object} protobufInfo - Protobuf metadata from response
   */
  function updateProtobufMetrics(protobufInfo) {
    protobufMetrics.value.enabled = protobufInfo.format === 'protobuf'
    protobufMetrics.value.requestCount++

    if (protobufInfo.payloadSize) {
      // Update average payload size
      protobufMetrics.value.averagePayloadSize =
        (protobufMetrics.value.averagePayloadSize * (protobufMetrics.value.requestCount - 1) +
          protobufInfo.payloadSize) /
        protobufMetrics.value.requestCount
    }

    if (protobufInfo.compressionRatio) {
      protobufMetrics.value.compressionRatio = protobufInfo.compressionRatio
    }
  }

  /**
   * Toggle protobuf support
   * @param {boolean} enabled - Whether protobuf should be enabled
   */
  function setProtobufEnabled(enabled) {
    playerService.setProtobufEnabled(enabled)
  }

  /**
   * Get protobuf client status
   */
  function getProtobufStatus() {
    return {
      ...playerService.getClientStatus(),
      metrics: { ...protobufMetrics.value },
    }
  }

  function setCurrencySymbol(symbol) {
    detectedCurrencySymbol.value = symbol
    sessionStorage.setItem('detectedCurrencySymbol', symbol)
  }

  function setCurrentDatasetId(datasetId) {
    if (datasetId !== currentDatasetId.value) resetState()
    currentDatasetId.value = datasetId
    if (datasetId) sessionStorage.setItem('currentDatasetId', datasetId)
    else sessionStorage.removeItem('currentDatasetId')
  }

  return {
    summary,
    revision,
    currentDatasetId,
    detectedCurrencySymbol,
    loading,
    error,
    uniqueClubs,
    uniqueNationalities,
    uniqueDivisions,
    uniqueMediaHandlings,
    uniquePersonalities,
    datasetTransferValueRange,
    allAvailableRoles,
    protobufMetrics,
    uploadPlayerFile,
    openDataset,
    refreshDataset,
    fetchAllAvailableRoles,
    resetState,
    setProtobufEnabled,
    getProtobufStatus,
    setCurrencySymbol,
    setCurrentDatasetId,
  }
})
