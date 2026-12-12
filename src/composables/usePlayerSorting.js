import { computed, toValue } from 'vue'
import { sortPlayers } from '../utils/playerSorting'

/**
 * The first `limit` players in sort order. Sorting is synchronous on purpose: with precomputed
 * keys it costs less than copying the players to a worker, and the table renders the final order
 * once instead of an unsorted slice first.
 */
export function usePlayerSorting(players, specification, limit = 1000) {
  const sortedPlayers = computed(() =>
    sortPlayers(toValue(players), toValue(specification)).slice(0, limit)
  )
  const totalSortedCount = computed(() => toValue(players).length)
  const isSliced = computed(() => totalSortedCount.value > limit)
  return { sortedPlayers, totalSortedCount, isSliced }
}
