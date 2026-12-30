import { debounce } from 'quasar'
import { computed, ref, watch } from 'vue'
import { usePlayerQuery } from '../../../composables/usePlayerQuery'
import { fetchPerformancePlayers } from '../../../services/datasetPlayers'
import { POSITION_GROUPS } from '../positions'

/**
 * The filters of the Performance page, and the players of a Dataset that pass them.
 * @param {() => { datasetId: string, revision: number } | null} dataset The one to show, if any;
 *   the revision goes up when its players change
 */
export function usePerformanceFilters(dataset) {
  const selectedDivisions = ref([])
  // Short positions, or the names of position groups. Nothing selected means any.
  const selectedPositions = ref([])
  const sliderValue = ref(0)
  const overallSliderValue = ref(0)
  // Null while the server chooses, from the leagues and positions.
  const minimums = ref(null)

  const { result, error } = usePlayerQuery(
    () =>
      dataset() && {
        ...dataset(),
        params: {
          division: selectedDivisions.value,
          position: selectedPositions.value.flatMap((name) => POSITION_GROUPS[name] ?? [name]),
          ...minimums.value,
        },
      },
    ({ datasetId, params }, { signal }) => fetchPerformancePlayers(datasetId, { ...params, signal })
  )
  watch(result, (answer) => {
    if (!answer || minimums.value) return
    sliderValue.value = answer.minMinutes
    overallSliderValue.value = answer.minOverall
  })

  // The sliders move at once; the players follow when they pause.
  const commit = debounce(() => {
    minimums.value = { minMinutes: sliderValue.value, minOverall: overallSliderValue.value }
  }, 300)

  return {
    sliderValue,
    overallSliderValue,
    selectedDivisions,
    selectedPositions,
    result,
    error,
    filteredPlayers: computed(() => result.value?.players ?? []),
    playerCount: computed(() => result.value?.playerCount ?? 0),
    availableDivisions: computed(() => result.value?.divisions ?? []),
    maxMinutes: computed(() => result.value?.maxMinutes ?? 0),
    maxOverall: computed(() => result.value?.maxOverall ?? 0),
    setMinutes: (value) => {
      sliderValue.value = value
      commit()
    },
    setOverall: (value) => {
      overallSliderValue.value = value
      commit()
    },
    reset: () => {
      commit.cancel()
      minimums.value = null
      selectedDivisions.value = []
    },
  }
}
