import { computed, ref, shallowRef, watch } from 'vue'
import { fetchCareerHistory, fetchPlayerMonth } from '../services/careerHistoryService'
import { progressYears } from '../utils/playerYears'

/**
 * The year to show a player in, out of those that the save has their attributes for.
 * @param {Function} datasetId
 * @param {Function} uid
 * @param {import('vue').Ref} progress what usePlayerProgress gives
 * @param {Function} onError called when a year could not be loaded; today's player shows again
 */
export function usePlayerYear(datasetId, uid, progress, onError) {
  const years = computed(() => progressYears(progress.value))
  // '' is now.
  const year = ref('')
  // What playerInYear needs, or null for now. The previous year stays until the next is there.
  const then = shallowRef(null)

  let latest = 0
  async function selectYear(value) {
    const request = ++latest
    year.value = value
    if (!value) {
      then.value = null
      return
    }
    const { month } = years.value.find((option) => option.value === value)
    const { end } = progress.value
    try {
      const [ratings, seasons] = await Promise.all([
        fetchPlayerMonth(datasetId(), uid(), month),
        // The ratings are worth showing without the stats.
        fetchCareerHistory(datasetId(), uid()).catch(() => null),
      ])
      if (request === latest) then.value = { ratings, seasons, end }
    } catch (error) {
      if (request !== latest) return
      console.error('Error fetching the player of another year:', error)
      selectYear('')
      onError(value)
    }
  }
  // Before anything renders, so that no other player shows with these ratings.
  watch([datasetId, uid, progress], () => selectYear(''), { flush: 'sync' })

  return { years, year, then, selectYear }
}
