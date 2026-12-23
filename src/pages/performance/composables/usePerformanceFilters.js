import { debounce } from 'quasar'
import { computed, ref, watch } from 'vue'
import { getMinutesPlayed, getPlayerDivision } from '../../../utils/playerUtils'

// A loop, not Math.max(...values): a full save has more players than a call can take arguments.
const highest = (players, read, floor) =>
  players.reduce((max, player) => Math.max(max, read(player)), floor)

export function usePerformanceFilters(allPlayersData) {
  // The sliders move at once; the filters that follow them wait for a pause.
  const sliderValue = ref(0)
  const selectedMinutes = ref(0)
  const overallSliderValue = ref(0)
  const selectedOverall = ref(0)
  const selectedDivisions = ref([])
  const selectedPositions = ref([])

  const maxMinutes = computed(() => highest(allPlayersData.value, getMinutesPlayed, 2000))
  const maxOverall = computed(() => highest(allPlayersData.value, (p) => p.Overall || 0, 100))

  const availableDivisions = computed(() =>
    [...new Set(allPlayersData.value.map(getPlayerDivision).filter(Boolean))].sort()
  )

  const follow = (slider, selected) =>
    watch(
      slider,
      debounce(() => {
        selected.value = slider.value
      }, 300)
    )
  follow(sliderValue, selectedMinutes)
  follow(overallSliderValue, selectedOverall)

  // Keep selected divisions within available
  watch(availableDivisions, (divisions) => {
    selectedDivisions.value = selectedDivisions.value.filter((d) => divisions.includes(d))
  })

  return {
    sliderValue,
    selectedMinutes,
    overallSliderValue,
    selectedOverall,
    selectedDivisions,
    selectedPositions,
    availableDivisions,
    maxMinutes,
    maxOverall,
  }
}
