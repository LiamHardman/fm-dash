import { useQuasar } from 'quasar'
import { computed, reactive, ref, shallowRef, watch } from 'vue'
import { useLineup } from '../../../composables/useLineup'
import { usePlayerQuery } from '../../../composables/usePlayerQuery'
import {
  fetchClubPlayers,
  fetchDatasetSummary,
  fetchScouting,
} from '../../../services/datasetPlayers'
import playerService from '../../../services/playerService'
import {
  budgetLimits,
  defaultExtras,
  defaultNeed,
  describeRelaxations,
  findClubPlayers,
  limitSteps,
  queryToNeed,
  squadDepth,
  squadStrip,
  VIEWS,
} from '../need'

const DEFAULT_SORT = { key: 'rating', descending: true }
// Views that are about something other than today's rating.
const VIEW_SORTS = {
  bargains: { key: 'value', descending: true },
  wonderkids: { key: 'peer', descending: true },
}
const NO_DEPTH = { starters: [], cover: [], others: [] }
// These are looked for from the low end first.
const ASCENDING = new Set(['name', 'age', 'fee', 'wage', 'contract'])
// Results are loaded a few pages of the table at a time, up to as many as the server gives.
const LOADED = 48
const LOADED_MAX = 1000

/**
 * The state of the Scouting page: the squad, the need, and who on the market fits it.
 * @param {() => { id: string, revision: number, summary: Object }} dataset getter
 */
export function useScouting(dataset) {
  const $q = useQuasar()

  // ── The squad ──────────────────────────────────────────────────────────────
  const team = shallowRef(null) // { club, division }
  // The squad may come from another file: { datasetId, clubs }. The market stays this dataset's.
  const squadFile = shallowRef(null)
  const isUploadingSquad = ref(false)
  const lineup = useLineup({ subject: 'team' })

  const squad = shallowRef([])
  const squadError = ref('')
  const isSquadLoading = ref(false)
  const teamNames = computed(() => squadFile.value?.clubs ?? dataset().summary?.clubs ?? [])

  let latestSquad = 0
  async function loadSquad() {
    const request = ++latestSquad
    const { club, division } = team.value ?? {}
    squadError.value = ''
    isSquadLoading.value = true
    let players = []
    try {
      const datasetId = squadFile.value?.datasetId ?? dataset().id
      if (club) players = findClubPlayers(await fetchClubPlayers(datasetId, club), club, division)
    } catch (error) {
      if (request === latestSquad) squadError.value = error.message || 'Unknown server error'
    }
    if (request !== latestSquad) return
    basePlayer.value = null
    squad.value = players
    if (players.length > 0) lineup.setSquad(players)
    else lineup.clearSquad(squadError.value && `The squad could not be loaded: ${squadError.value}`)
    isSquadLoading.value = false
  }

  const lineupState = computed(() => ({
    squad: squad.value,
    layout: lineup.currentFormationLayout.value,
    composition: lineup.squadComposition.value,
  }))
  const strip = computed(() =>
    lineup.selectedFormationKey.value ? squadStrip(lineupState.value) : []
  )

  // ── The need ───────────────────────────────────────────────────────────────
  const view = ref('upgrades')
  const need = reactive(defaultNeed())
  const basePlayer = shallowRef(null) // the user's choice; see `base`

  const depth = computed(() =>
    need.position ? squadDepth(lineupState.value, need.position, need.role) : NO_DEPTH
  )
  // The player to improve on: the user's choice, or else the weakest starter.
  const base = computed(() => {
    const { starters, cover, others } = depth.value
    const everyone = [...starters, ...cover, ...others]
    return (
      everyone.find(({ player }) => player === basePlayer.value) ??
      starters.at(-1) ??
      everyone[0] ??
      null
    )
  })
  // The best cover, when that is somebody else.
  const otherCover = computed(() => {
    const cover = depth.value.cover[0]
    return cover && cover.player !== base.value?.player ? cover : null
  })

  function selectPosition(position) {
    Object.assign(need, { position, role: null, stats: {} })
    basePlayer.value = null
  }

  // ── The market ─────────────────────────────────────────────────────────────
  const chosenSort = ref(null)
  const sort = computed(() => chosenSort.value ?? VIEW_SORTS[view.value] ?? DEFAULT_SORT)
  function sortBy(key) {
    const again = sort.value.key === key
    chosenSort.value = {
      key,
      descending: again ? !sort.value.descending : !ASCENDING.has(key),
    }
  }
  watch(view, () => {
    chosenSort.value = null
  })

  const isStarted = ref(false)
  const limit = ref(LOADED)
  const selectedUid = ref(null)
  const farUid = ref(null) // someone selected who is not among the first LOADED_MAX
  // What decides who is found, and in what order.
  const search = computed((previous) => {
    if (!isStarted.value) return null
    // The rating to improve on comes with the squad.
    if (isSquadLoading.value) return previous ?? null
    return {
      dataset: { id: dataset().id, revision: dataset().revision },
      base: base.value,
      cover: otherCover.value,
      request: {
        need: JSON.parse(JSON.stringify(need)),
        view: view.value,
        sort: sort.value,
        squad: team.value && { datasetId: squadFile.value?.datasetId, ...team.value },
        baseRating: base.value?.rating ?? null,
        coverRating: otherCover.value?.rating ?? null,
      },
    }
  })
  const searchKey = computed(
    () => search.value && JSON.stringify([search.value.dataset, search.value.request])
  )
  watch(
    searchKey,
    () => {
      limit.value = LOADED
    },
    { flush: 'sync' }
  )

  const asked = computed(
    () => searchKey.value && { key: searchKey.value, limit: limit.value, far: farUid.value }
  )

  const {
    result: found,
    error: marketError,
    isSlow,
    reload,
  } = usePlayerQuery(
    () => asked.value,
    async (own, options) => {
      const { dataset: from, base, cover, request } = search.value
      const wanted = { limit: own.limit, selected: selectedUid.value }
      const answer = await fetchScouting(from.id, { ...request, ...wanted }, options)
      // With what it was asked for, as the page may already want something else.
      return { ...answer, asked: own, view: request.view, need: request.need, base, cover }
    }
  )

  const results = computed(() => found.value?.results ?? [])
  const selected = computed((previous) => {
    const { selected: later, asked: answered } = found.value ?? {}
    const mine = [...results.value, later].find((r) => r && r.player.uid === selectedUid.value)
    if (mine) return mine
    // They may still be coming.
    const isAnswered = JSON.stringify(answered) === JSON.stringify(asked.value)
    return (isAnswered ? null : previous) ?? results.value[0] ?? null
  })
  /** Loads the results up to a number of them. */
  function showUpTo(count) {
    if (count > limit.value && limit.value < LOADED_MAX) {
      limit.value = Math.min(LOADED_MAX, count + LOADED)
    }
  }

  const coverOffer = computed(() => {
    const { cover, coverCount } = found.value ?? {}
    return cover && coverCount > 0 ? { ...cover, count: coverCount } : null
  })

  // ── Limits ─────────────────────────────────────────────────────────────────
  const maxFee = computed(() => Math.max(0, dataset().summary?.maxTransferValue ?? 0))
  const maxWage = computed(() => dataset().summary?.maxWage ?? 0)

  async function uploadSquadFile(file) {
    isUploadingSquad.value = true
    try {
      const formData = new FormData()
      formData.append('playerFile', file)
      formData.append('echo', 'none')
      const { datasetId } = await playerService.uploadPlayerFile(formData)
      const { clubs } = await fetchDatasetSummary(datasetId)
      squadFile.value = { datasetId, clubs }
      await setTeam(null)
      $q.notify({ type: 'positive', message: 'Squad file loaded. Now choose the team.' })
    } catch (error) {
      console.error('Error uploading squad file:', error)
      $q.notify({ type: 'negative', message: `Failed to load the squad file: ${error.message}` })
    } finally {
      isUploadingSquad.value = false
    }
  }

  function setTeam(value) {
    team.value = value
    return loadSquad()
  }

  // The limits the page opened with; the user can change them like any other.
  let openingLimits = budgetLimits()
  /** Limits the need to what the managed club can spend, unless there are other limits. */
  function limitToBudgets(managedTeam) {
    if (need.fee !== openingLimits.fee || need.wage !== openingLimits.wage) return
    openingLimits = budgetLimits(managedTeam ?? undefined)
    Object.assign(need, openingLimits)
  }

  /** Starts afresh for a dataset, from the address and the club the user manages. */
  async function start(query, managedTeam) {
    const asked = queryToNeed(query)
    isStarted.value = false
    squadFile.value = null
    chosenSort.value = null
    selectedUid.value = null
    farUid.value = null
    openingLimits = budgetLimits()
    await setTeam(asked.team ?? managedTeam)
    selectPosition(null)
    view.value = asked.view
    Object.assign(need, defaultNeed(), asked.need)
    // An address the page wrote always has a position, and has the limits the user left.
    if (!query.position) limitToBudgets(managedTeam)
    if (!need.position && !asked.anyPosition) need.position = strip.value[0]?.position ?? null
    basePlayer.value = squad.value.find(({ uid }) => String(uid) === asked.against) ?? null
    isStarted.value = true
  }

  watch(
    () => dataset().revision,
    () => {
      if (isStarted.value) loadSquad()
    }
  )

  return {
    team,
    setTeam,
    teamNames,
    squad,
    squadFile,
    isUploadingSquad,
    uploadSquadFile,
    clearSquadFile: () => {
      squadFile.value = null
    },
    lineup,
    strip,
    view,
    need,
    selectPosition,
    resetExtras: () => Object.assign(need, defaultExtras()),
    roleOptions: computed(() =>
      found.value?.need.position === need.position ? found.value.roles : []
    ),
    depth,
    basePlayer,
    base,
    selectBase: (player) => {
      basePlayer.value = player
    },
    feeSteps: computed(() => limitSteps(maxFee.value, 100_000)),
    wageSteps: computed(() => limitSteps(maxWage.value, 1000)),
    maxFee,
    maxWage,
    counts: computed(() =>
      Object.fromEntries(
        VIEWS.map(({ value }) => {
          const asked = value === 'scout' || (value === 'upgrades' && !need.position)
          return [value, asked ? null : found.value?.counts[value]]
        })
      )
    ),
    sort,
    sortBy,
    found,
    marketError,
    isSlow,
    reload,
    results,
    showUpTo,
    selected,
    /** Selects someone of the results; `at` is their index there. */
    select: (uid, at) => {
      selectedUid.value = uid
      if (at >= LOADED_MAX) farUid.value = uid
      else showUpTo(at + 1)
    },
    relaxations: computed(() => describeRelaxations(found.value?.relaxations ?? [])),
    coverOffer,
    limitToBudgets,
    start,
  }
}
