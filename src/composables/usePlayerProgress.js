import { computed, shallowRef, watch } from 'vue'
import { fetchPlayerProgress } from '../services/careerHistoryService'
import { useSaveImportStore } from '../stores/saveImportStore'

/**
 * A player's attributes each month, or null: only saves have them, and only for the players of
 * the club that the user manages. Without them there is nothing to show, so an error is not
 * told apart.
 * @param {Function} datasetId
 * @param {Function} uid
 */
export function usePlayerProgress(datasetId, uid) {
  const saveImport = useSaveImportStore()
  // They arrive with the career history: see careerHistory in saveImportStore.js.
  const importState = computed(() => saveImport.careerHistory[datasetId()])
  const progress = shallowRef(null)

  let latest = 0
  watch(
    [datasetId, uid, importState],
    async (_now, [previousDataset, previousUid] = []) => {
      // They come with the managed club's careers, and stay as they are when everyone else's land.
      const isSamePlayer = previousDataset === datasetId() && previousUid === uid()
      if (isSamePlayer && progress.value && importState.value !== 'pending') return
      const request = ++latest
      progress.value = null
      if (importState.value === 'pending') return
      try {
        const loaded = await fetchPlayerProgress(datasetId(), uid())
        if (request === latest) progress.value = loaded
      } catch (error) {
        console.error('Error fetching the attribute progress:', error)
      }
    },
    { immediate: true }
  )
  return progress
}
