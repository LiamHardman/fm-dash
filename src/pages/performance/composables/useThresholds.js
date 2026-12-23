import { getMinutesPlayed } from '../../../utils/playerUtils'
import { createPlayerMatcher } from '../positions'

/**
 * Default minimum overall and minutes for the selected divisions and positions: the best
 * `overall` players by rating, then the `minutes` of those who played the most.
 */
export function useThresholds(
  allPlayersData,
  filters,
  getPlayerDivision,
  targets = { overall: 250, minutes: 100 }
) {
  const calculateThresholds = () => {
    const players = allPlayersData.value.filter(
      createPlayerMatcher(
        filters.selectedDivisions.value,
        filters.selectedPositions.value,
        getPlayerDivision
      )
    )
    if (players.length === 0) return { minutes: 0, overall: 0 }

    const nth = (values, n) => values.sort((a, b) => b - a)[Math.min(n, values.length) - 1] || 0

    const overall = nth(
      players.map((p) => p.Overall || 0),
      targets.overall
    )
    const minutes = nth(
      players.filter((p) => (p.Overall || 0) >= overall).map(getMinutesPlayed),
      targets.minutes
    )
    return { minutes: Math.round(minutes / 50) * 50, overall }
  }

  return { calculateThresholds }
}
