import { computed, shallowRef, watch } from 'vue'
import { fetchOverallTrends } from '../services/careerHistoryService'
import { useSaveImportStore } from '../stores/saveImportStore'

/**
 * How the Overall of each of the user's own players moved over the last months, as
 * fetchOverallTrends gives it. Only saves have it; null without, and after an error.
 * @param {Function} datasetId
 * @returns {{trends: import('vue').ShallowRef, loading: import('vue').ComputedRef<boolean>}}
 *   loading: they may still come
 */
export function useOverallTrends(datasetId) {
  const saveImport = useSaveImportStore()
  // They arrive with the career history: see careerHistory in saveImportStore.js.
  const importState = computed(() => saveImport.careerHistory[datasetId()])
  const trends = shallowRef(null)
  const requesting = shallowRef(false)
  const loading = computed(() => requesting.value || importState.value === 'pending')

  let latest = 0
  watch(
    // The whole save replacing the squad of an import can change ratings.
    [datasetId, importState, () => saveImport.completedVersion],
    async (_now, [previousDataset] = []) => {
      const request = ++latest
      if (previousDataset !== datasetId()) trends.value = null
      requesting.value = importState.value !== 'pending'
      if (!requesting.value) return
      try {
        const loaded = await fetchOverallTrends(datasetId())
        if (request === latest) trends.value = loaded
      } catch (error) {
        console.error('Error fetching the overall trends:', error)
      } finally {
        if (request === latest) requesting.value = false
      }
    },
    { immediate: true }
  )
  return { trends, loading }
}
