import { useQuasar } from 'quasar'
import { computed, reactive, ref, shallowRef, watch } from 'vue'
import playerService, { fetchTeamData, findPlayerUpgrades } from '../services/playerService'
import { usePlayerStore } from '../stores/playerStore'
import { getBestRole, getRoleRating } from '../utils/roleRatings'
import { getPlayerShortPositions, getSlotExactPositions } from './useBestXI'
import { useLineup } from './useLineup'

export const MIN_AGE = 15
export const MAX_AGE = 50
export const UPGRADES_PER_PAGE = 6

const POSITIONS = 'GK DR DC DL WBR WBL DM MR MC ML AMR AMC AML ST'.split(' ')
const STATS = 'PAC DRI SHO PAS DEF PHY GK DIV HAN REF KIC SPD POS'.split(' ')

const noStatLimits = () => Object.fromEntries(STATS.map((stat) => [stat, 0]))

const positionOptions = [
  { label: 'Any Position Group', value: null },
  ...POSITIONS.map((position) => ({ label: position, value: position })),
]

// The lowest and highest positive amount, for a slider.
const getRange = (players, field, fallbackMax) => {
  let min = Number.POSITIVE_INFINITY
  let max = 0
  for (const { [field]: amount } of players) {
    if (!(amount > 0)) continue
    if (amount < min) min = amount
    if (amount > max) max = amount
  }
  return max > 0 ? { min, max } : { min: 0, max: fallbackMax }
}

/**
 * The state and actions of the upgrade finder: choose a player of a team, and find better ones.
 * @param {Object} props The dialog's props: `show`, `players` and `datasetId`
 */
export function useUpgradeFinder(props) {
  const $q = useQuasar()
  const playerStore = usePlayerStore()
  const lineup = useLineup({ subject: 'team' })

  // The team may come from a dataset of its own: { id, players }. It is not put in the player
  // store, because the page behind the dialog shows what is there.
  const teamDataset = shallowRef(null)
  const isUploadingTeam = ref(false)

  const teamName = ref(null)
  const teamSearch = ref('')
  const position = ref(null)
  const role = ref(null)
  const basePlayerName = ref(null)

  const improvement = ref(1)
  const maxAge = ref(MAX_AGE)
  // null means no limit.
  const valueLimit = ref(null)
  const salaryLimit = ref(null)
  const minStats = reactive(noStatLimits())

  const isSearching = ref(false)
  const hasSearched = ref(false)
  const upgrades = ref([])
  const page = ref(1)

  const teamDatasetId = computed(() => teamDataset.value?.id || props.datasetId)
  const teamNames = computed(() => {
    if (!props.show) return []
    const players = teamDataset.value?.players || props.players
    const clubs = new Set(players.map((player) => player.club).filter((club) => club?.trim()))
    return [...clubs].sort()
  })
  const teamOptions = computed(() => {
    const needle = teamSearch.value.toLowerCase()
    return teamNames.value.filter((name) => name.toLowerCase().includes(needle))
  })
  const valueRange = computed(() =>
    getRange(props.show ? props.players : [], 'transferValueAmount', 100_000_000)
  )
  const salaryRange = computed(() =>
    getRange(props.show ? props.players : [], 'wageAmount', 1_000_000)
  )

  const limit = (stored, range) =>
    computed({
      get: () => Math.min(stored.value ?? range.value.max, range.value.max),
      set: (amount) => {
        stored.value = amount < range.value.max ? amount : null
      },
    })
  const maxValue = limit(valueLimit, valueRange)
  const maxSalary = limit(salaryLimit, salaryRange)

  const roleOptions = computed(() => [
    { label: 'Any Role', value: null },
    ...(position.value ? playerStore.allAvailableRoles : [])
      .filter((name) => name.startsWith(`${position.value} - `))
      .sort((a, b) => a.localeCompare(b))
      .map((name) => ({ label: name, value: name })),
  ])

  const basePlayerOptions = computed(() => {
    if (!position.value) return []
    const rating = (player) => getRoleRating(player, role.value, position.value)
    return lineup.players.value
      .filter((player) => getPlayerShortPositions(player).includes(position.value))
      .sort((a, b) => rating(b) - rating(a))
  })
  const basePlayer = computed(
    () => lineup.players.value.find((player) => player.name === basePlayerName.value) || null
  )
  const baseRating = computed(() =>
    basePlayer.value ? getRoleRating(basePlayer.value, role.value, position.value) : null
  )

  const ratedUpgrades = computed(() =>
    upgrades.value.map((player) => {
      const rating = getRoleRating(player, role.value, position.value)
      return { ...player, Overall: rating, overall: rating }
    })
  )
  const pageCount = computed(() => Math.ceil(upgrades.value.length / UPGRADES_PER_PAGE))
  const pageUpgrades = computed(() =>
    ratedUpgrades.value.slice((page.value - 1) * UPGRADES_PER_PAGE, page.value * UPGRADES_PER_PAGE)
  )

  // Only the latest request of each kind may change the state.
  let teamRequest = 0
  let searchRequest = 0

  function clearResults() {
    searchRequest++
    isSearching.value = false
    hasSearched.value = false
    upgrades.value = []
  }

  async function selectTeam(name) {
    const request = ++teamRequest
    teamName.value = name
    basePlayerName.value = null
    role.value = null
    lineup.clearSquad()
    clearResults()
    if (!name) return
    try {
      const { data } = await fetchTeamData(teamDatasetId.value, 'team', name)
      if (request !== teamRequest) return
      lineup.setSquad(data?.players || [])
    } catch (error) {
      if (request !== teamRequest) return
      console.error('Error fetching team data:', error)
      lineup.clearSquad('Failed to load team data. Please try again.')
    }
  }

  function selectPosition(value) {
    position.value = value
    role.value = null
    basePlayerName.value = null
  }

  async function findUpgrades() {
    if (!basePlayer.value) return
    const request = ++searchRequest
    isSearching.value = true
    hasSearched.value = true
    page.value = 1
    let players = []
    try {
      const { data } = await findPlayerUpgrades({
        datasetId: props.datasetId,
        teamDatasetId: teamDatasetId.value,
        team: teamName.value,
        position: position.value,
        role: role.value,
        minOverall: Math.max(1, baseRating.value + improvement.value),
        // 0 means no limit.
        maxAge: maxAge.value < MAX_AGE ? maxAge.value : 0,
        maxTransferValue: valueLimit.value ?? 0,
        maxSalary: salaryLimit.value ?? 0,
        ...Object.fromEntries(STATS.map((stat) => [`min${stat}`, minStats[stat]])),
      })
      players = data?.players || []
    } catch (error) {
      console.error('Error finding upgrades:', error)
      if (request === searchRequest) {
        $q.notify({ type: 'negative', message: 'The search failed. Please try again.' })
      }
    }
    if (request !== searchRequest) return
    upgrades.value = players
    isSearching.value = false
  }

  function selectRole(value) {
    role.value = value
    if (hasSearched.value) findUpgrades()
  }

  /** Searches for a better player than the one in a slot of the formation. */
  function selectSlot({ slotId, slotRole }) {
    selectPosition(getSlotExactPositions(slotRole)[0] || slotRole)
    const starter = lineup.squadComposition.value[slotId]?.[0]?.player
    if (!starter) return
    basePlayerName.value = starter.name
    role.value = getBestRole(starter, position.value)
    findUpgrades()
  }

  const resetStats = () => Object.assign(minStats, noStatLimits())

  function setTeamDataset(dataset) {
    teamDataset.value = dataset
    selectTeam(null)
  }

  async function uploadTeamDataset(file) {
    isUploadingTeam.value = true
    try {
      const formData = new FormData()
      formData.append('playerFile', file)
      const { datasetId, players } = await playerService.uploadPlayerFile(formData)
      setTeamDataset({
        id: datasetId,
        players: players || (await playerService.getPlayersByDatasetId(datasetId)).players || [],
      })
      $q.notify({ type: 'positive', message: 'Team dataset uploaded.', position: 'top' })
    } catch (error) {
      console.error('Error uploading team dataset:', error)
      $q.notify({
        type: 'negative',
        message: `Failed to upload team dataset: ${error.message}`,
        position: 'top',
      })
    } finally {
      isUploadingTeam.value = false
    }
  }

  function reset() {
    setTeamDataset(null)
    selectPosition(null)
    teamSearch.value = ''
    improvement.value = 1
    maxAge.value = MAX_AGE
    valueLimit.value = null
    salaryLimit.value = null
    resetStats()
  }

  watch(
    () => props.show,
    (show) => {
      if (!show) reset()
      else if (playerStore.allAvailableRoles.length === 0) playerStore.fetchAllAvailableRoles()
    },
    { immediate: true }
  )

  return {
    lineup,
    hasTeamDataset: computed(() => teamDataset.value !== null),
    isUploadingTeam,
    uploadTeamDataset,
    clearTeamDataset: () => setTeamDataset(null),
    teamName,
    teamSearch,
    teamOptions,
    selectTeam,
    position,
    positionOptions,
    selectPosition,
    role,
    roleOptions,
    selectRole,
    selectSlot,
    basePlayerName,
    basePlayerOptions,
    baseRating,
    improvement,
    maxAge,
    maxValue,
    valueRange,
    maxSalary,
    salaryRange,
    minStats,
    resetStats,
    isSearching,
    hasSearched,
    findUpgrades,
    upgrades: ratedUpgrades,
    page,
    pageCount,
    pageUpgrades,
  }
}
