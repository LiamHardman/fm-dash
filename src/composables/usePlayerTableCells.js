import { toValue } from 'vue'
import { getUnifiedRatingClass } from '../utils/colourSets'
import { formatCurrency } from '../utils/currencyUtils'
import { HIDDEN_FIELD_PREFIX } from '../utils/playerSorting.js'

export function usePlayerTableCells(isGoalkeeperView, currencySymbol) {
  // GK stat mapping for both display and sorting consistency
  const gkStatMapping = {
    pac: 'div', // Diving -> Pace
    sho: 'han', // Handling -> Shooting
    pas: 'kic', // Kicking -> Passing
    dri: 'ref', // Reflexes -> Dribbling
    def: 'spd', // Speed -> Defending
    phy: 'pos', // Positioning -> Physical
  }

  // Custom rating class for TotalStats with specific ranges
  const getTotalStatsRatingClass = (value) => {
    const numValue = Number.parseInt(value, 10)
    if (Number.isNaN(numValue)) return 'rating-na'

    // Custom ranges for TotalStats
    if (numValue >= 520) return 'rating-tier-6' // Elite
    if (numValue >= 470) return 'rating-tier-5' // Very good
    if (numValue >= 430) return 'rating-tier-4' // Good
    if (numValue >= 390) return 'rating-tier-3' // Average
    if (numValue >= 350) return 'rating-tier-2' // Below average
    return 'rating-tier-1' // Poor
  }

  const getMoneyClass = (numericAmount) => {
    if (numericAmount === null || numericAmount === undefined) return 'money-na'
    return 'money-uniform'
  }

  const getValueScoreClass = (valueScore) => {
    if (valueScore === null || valueScore === undefined) return 'rating-na'
    const score = Number(valueScore)
    if (Number.isNaN(score)) return 'rating-na'

    if (score >= 80) return 'rating-tier-6' // Excellent value - highest tier
    if (score >= 60) return 'rating-tier-5' // Great value
    if (score >= 40) return 'rating-tier-4' // Good value
    if (score >= 20) return 'rating-tier-3' // Fair value
    if (score >= 0) return 'rating-tier-2' // Poor value
    return 'rating-na'
  }

  const onFlagError = (event) => {
    if (event.target) event.target.style.display = 'none'
    const placeholderIcon = event.target.nextElementSibling
    if (placeholderIcon?.classList.contains('q-icon')) {
      placeholderIcon.style.display = 'inline-flex'
    }
  }

  const formatDisplayCurrency = (numericAmount, originalDisplayValue) => {
    return formatCurrency(numericAmount, toValue(currencySymbol), originalDisplayValue)
  }

  // Main player value getter for both display and sorting
  const getPlayerValue = (player, fieldKey, _columnName = null) => {
    if (typeof fieldKey === 'string' && fieldKey.startsWith(HIDDEN_FIELD_PREFIX)) {
      return player.hiddenAttributes?.[fieldKey.slice(HIDDEN_FIELD_PREFIX.length)]
    }
    // For regular view, map GK stats to standard FIFA stats if the player is a goalkeeper
    if (!toValue(isGoalkeeperView) && player.position && player.position.includes('GK')) {
      const mappedStat = gkStatMapping[fieldKey]
      if (mappedStat && player[mappedStat] !== undefined) {
        return player[mappedStat]
      }
    }

    // For goalkeeper view, all players should show goalkeeper stats
    if (toValue(isGoalkeeperView)) {
      // Map outfield FIFA stats to goalkeeper stats
      const gkStatMappingReverse = {
        pac: 'div', // Pace -> Diving
        sho: 'han', // Shooting -> Handling
        pas: 'kic', // Passing -> Kicking
        dri: 'ref', // Dribbling -> Reflexes
        def: 'spd', // Defending -> Speed
        phy: 'pos', // Physical -> Positioning
      }
      const mappedStat = gkStatMappingReverse[fieldKey]
      if (mappedStat && player[mappedStat] !== undefined) {
        return player[mappedStat]
      }
    }

    // Default behavior - use the field key
    return player[fieldKey]
  }

  const getDisplayValue = (player, col) => getPlayerValue(player, col.field, col.name)

  return {
    getUnifiedRatingClass,
    getTotalStatsRatingClass,
    getMoneyClass,
    getValueScoreClass,
    onFlagError,
    formatDisplayCurrency,
    getPlayerValue,
    getDisplayValue,
  }
}
