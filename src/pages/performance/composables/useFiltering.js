import { computed } from 'vue'
import { getMinutesPlayed } from '../../../utils/playerUtils'
import { createPlayerMatcher } from '../positions'

export function useFiltering(allPlayersData, filters) {
  const filteredPlayers = computed(() => {
    const matches = createPlayerMatcher(
      filters.selectedDivisions.value,
      filters.selectedPositions.value,
      filters.getPlayerDivision
    )
    const minutes = filters.selectedMinutes.value
    const overall = filters.selectedOverall.value
    return allPlayersData.value.filter(
      (player) =>
        (player.Overall || 0) >= overall && matches(player) && getMinutesPlayed(player) >= minutes
    )
  })

  return { filteredPlayers }
}
