import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { getPlayerDivision } from '../../../utils/playerUtils'
import { useFiltering } from './useFiltering'
import { usePerformanceFilters } from './usePerformanceFilters'
import { useThresholds } from './useThresholds'

// As the player store holds a listed player: minutes are a performance stat.
const listed = (Mins, Overall = 70) => ({
  division: 'Premier League',
  shortPositions: ['ST'],
  Overall,
  numericAttributes: { Fin: 15 },
  performanceStatsNumeric: { Mins },
  attributes: { Fin: '15', Mins: Mins.toLocaleString('en-US') },
})

const filtersFor = (players) => {
  const filters = usePerformanceFilters(players)
  const { filteredPlayers } = useFiltering(players, { ...filters, getPlayerDivision })
  return { filters, filteredPlayers }
}

describe('performance page filters', () => {
  it('filters on the minutes in the performance stats', () => {
    const players = ref([listed(3600), listed(900), listed(0)])
    const { filters, filteredPlayers } = filtersFor(players)
    filters.selectedMinutes.value = 900

    expect(filteredPlayers.value).toEqual(players.value.slice(0, 2))
  })

  it('matches about 100 players at the default thresholds', () => {
    const players = ref(Array.from({ length: 400 }, (_, i) => listed(i * 10, 40 + (i % 50))))
    const { filters, filteredPlayers } = filtersFor(players)
    const thresholds = useThresholds(players, filters, getPlayerDivision).calculateThresholds()
    filters.selectedMinutes.value = thresholds.minutes
    filters.selectedOverall.value = thresholds.overall

    expect(thresholds.minutes).toBeGreaterThan(0)
    expect(filteredPlayers.value.length).toBeGreaterThan(90)
    expect(filteredPlayers.value.length).toBeLessThan(110)
  })

  it('finds the slider limits of a full save', () => {
    const player = listed(100)
    const players = ref([...new Array(200_000).fill(player), listed(4321)])
    const filters = usePerformanceFilters(players)

    expect(filters.maxMinutes.value).toBe(4321)
    expect(filters.maxOverall.value).toBe(100)
  })
})
