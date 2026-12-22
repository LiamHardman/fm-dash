import { computed, ref, shallowRef, watch } from 'vue'
import { fetchFullPlayerStats, fetchPlayerPercentiles } from '../services/playerService'
import {
  getComparisonOptions,
  getDefaultComparisonGroup,
  getDefaultDivisionFilter,
} from '../utils/comparisonGroups'

const uidOf = (player) => player?.uid ?? player?.UID

// Lists leave out `attributes`. The numbers stand in for them.
const withAttributes = (player) =>
  Object.keys(player.attributes || {}).length > 0
    ? player
    : {
        ...player,
        attributes: { ...player.numericAttributes, ...player.performanceStatsNumeric },
      }

/**
 * Everything about the player of a dialog: the details that lists leave out, and how the player
 * compares with others.
 * @param {Object} props The dialog's props: `show`, `player` and `datasetId`
 */
export function usePlayerDetails(props) {
  const details = shallowRef(null)
  const isLoading = ref(false)
  const error = ref(null)

  // Percentile per stat, per group of players, for the chosen divisions. null until loaded.
  const percentiles = shallowRef(null)
  const percentilesFailed = ref(false)
  const divisionFilter = ref('all')
  // The group that the user chose for this player.
  const chosenGroup = ref(null)

  const player = computed(() => {
    if (!props.player) return null
    return {
      ...withAttributes({ ...props.player, ...details.value }),
      // Not those of a list or of the details: they may compare with other divisions.
      performancePercentiles: percentiles.value,
    }
  })
  const comparisonGroup = computed({
    get: () => chosenGroup.value || getDefaultComparisonGroup(player.value),
    set: (group) => {
      chosenGroup.value = group
    },
  })

  // Only the latest request of each kind may change the state.
  let detailsRequest = 0
  let percentilesRequest = 0

  async function loadDetails() {
    const request = ++detailsRequest
    details.value = null
    error.value = null
    isLoading.value = true
    try {
      const { data } = await fetchFullPlayerStats(props.datasetId, uidOf(props.player))
      if (request !== detailsRequest) return
      if (!data?.player) throw new Error('The player was not found.')
      details.value = data.player
    } catch (reason) {
      if (request === detailsRequest) error.value = reason.message
    } finally {
      if (request === detailsRequest) isLoading.value = false
    }
  }

  async function loadPercentiles() {
    const request = ++percentilesRequest
    percentiles.value = null
    percentilesFailed.value = false
    try {
      const loaded = await fetchPlayerPercentiles(
        props.datasetId,
        uidOf(props.player),
        divisionFilter.value
      )
      if (request === percentilesRequest) percentiles.value = loaded
    } catch (reason) {
      if (request !== percentilesRequest) return
      console.error('Error fetching percentiles:', reason)
      percentilesFailed.value = true
    }
  }

  function selectDivisionFilter(filter) {
    divisionFilter.value = filter
    loadPercentiles()
  }

  // The player on show, so that opening the dialog again does not load them again.
  let loaded = {}
  watch(
    () => [props.show, props.player, props.datasetId],
    ([show, current, datasetId]) => {
      if (!show || !datasetId || uidOf(current) === undefined) return
      if (loaded.player === current && loaded.datasetId === datasetId && !error.value) return
      loaded = { player: current, datasetId }
      chosenGroup.value = null
      divisionFilter.value = getDefaultDivisionFilter(current)
      loadDetails()
      loadPercentiles()
    },
    { immediate: true }
  )

  return {
    player,
    isLoading,
    error,
    loadDetails,
    percentiles,
    percentilesFailed,
    loadPercentiles,
    divisionFilter,
    selectDivisionFilter,
    comparisonGroup,
    comparisonOptions: computed(() => getComparisonOptions(player.value)),
  }
}
