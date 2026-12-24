import { useQuasar } from 'quasar'
import { computed, reactive, ref, shallowRef, watch } from 'vue'
import { getPlayerShortPositions } from '../../../composables/useBestXI'
import { useLineup } from '../../../composables/useLineup'
import playerService from '../../../services/playerService'
import {
  createNeedFilter,
  createValueScorer,
  defaultExtras,
  defaultNeed,
  feeOf,
  findClubPlayers,
  findMarket,
  findRelaxations,
  limitSteps,
  maxOf,
  pickView,
  queryToNeed,
  rateCandidates,
  sortCandidates,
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

/**
 * The state of the Scouting page: the squad, the need, and who on the market fits it.
 * @param {import('vue').Ref<Object[]>} allPlayers The dataset's players
 */
export function useScouting(allPlayers) {
  const $q = useQuasar()

  // ── The squad ──────────────────────────────────────────────────────────────
  const team = shallowRef(null) // { club, division }
  // The squad may come from another file: { players }. The market stays this dataset's.
  const squadFile = shallowRef(null)
  const isUploadingSquad = ref(false)
  const lineup = useLineup({ subject: 'team' })

  const squadSource = computed(() => squadFile.value?.players ?? allPlayers.value)
  const squad = computed(() =>
    findClubPlayers(squadSource.value, team.value?.club, team.value?.division)
  )
  const teamNames = computed(() =>
    [...new Set(squadSource.value.map(({ club }) => club))].filter((club) => club?.trim()).sort()
  )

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
  const baseRating = computed(() => base.value?.rating ?? null)

  function selectPosition(position) {
    Object.assign(need, { position, role: null, stats: {} })
    basePlayer.value = null
  }

  watch(
    squad,
    (players) => {
      basePlayer.value = null
      if (players.length > 0) lineup.setSquad(players)
      else lineup.clearSquad()
    },
    { flush: 'sync' }
  )

  // ── The market ─────────────────────────────────────────────────────────────
  const market = computed(() => findMarket(allPlayers.value, squad.value))
  const scoreValue = computed(() => createValueScorer(market.value))
  const candidates = computed(() =>
    rateCandidates(market.value, { position: need.position, role: need.role }, scoreValue.value)
  )
  const fitting = computed(() => candidates.value.filter(createNeedFilter(need)))

  const roleOptions = computed(() => {
    if (!need.position) return []
    const names = new Set()
    for (const player of market.value) {
      if (!getPlayerShortPositions(player).includes(need.position)) continue
      for (const { roleName } of player.roleSpecificOveralls || []) names.add(roleName)
    }
    return [...names].filter((name) => name.startsWith(`${need.position} - `)).sort()
  })

  const inView = (name) => pickView(name, fitting.value, need, baseRating.value)
  const counts = computed(() =>
    Object.fromEntries(
      VIEWS.map(({ value }) => {
        const asked = value === 'scout' || (value === 'upgrades' && !need.position)
        return [value, asked ? null : inView(value).length]
      })
    )
  )

  const chosenSort = ref(null)
  const sort = computed(() => chosenSort.value ?? VIEW_SORTS[view.value] ?? DEFAULT_SORT)
  function sortBy(key) {
    const again = sort.value.key === key
    chosenSort.value = {
      key,
      descending: again ? !sort.value.descending : !ASCENDING.has(key),
    }
  }

  const results = computed(() => sortCandidates(inView(view.value), sort.value))
  // Those a fee limit hides only because the save has no fee for them.
  const hiddenWithoutFee = computed(() => {
    if (need.fee === null) return 0
    const anyFee = candidates.value.filter(createNeedFilter(need, 'fee'))
    return pickView(view.value, anyFee, need, baseRating.value).filter(
      ({ player }) => feeOf(player) === null
    ).length
  })

  const selectedPlayer = shallowRef(null)
  const selected = computed(
    () =>
      results.value.find(({ player }) => player === selectedPlayer.value) ??
      results.value[0] ??
      null
  )

  // What to offer when nobody fits.
  const relaxations = computed(() =>
    results.value.length === 0
      ? findRelaxations(view.value, candidates.value, need, baseRating.value)
      : []
  )
  const coverOffer = computed(() => {
    const cover = depth.value.cover[0]
    if (view.value !== 'upgrades' || results.value.length > 0) return null
    if (!cover || cover.player === base.value?.player) return null
    const count = pickView('upgrades', fitting.value, need, cover.rating).length
    return count > 0 ? { ...cover, count } : null
  })

  watch(view, () => {
    chosenSort.value = null
  })

  // ── Limits ─────────────────────────────────────────────────────────────────
  const maxFee = computed(() => maxOf(allPlayers.value, 'transferValueAmount'))
  const maxWage = computed(() => maxOf(allPlayers.value, 'wageAmount'))

  async function uploadSquadFile(file) {
    isUploadingSquad.value = true
    try {
      const formData = new FormData()
      formData.append('playerFile', file)
      const { datasetId, players } = await playerService.uploadPlayerFile(formData)
      team.value = null
      squadFile.value = {
        players: players || (await playerService.getPlayersByDatasetId(datasetId)).players || [],
      }
      $q.notify({ type: 'positive', message: 'Squad file loaded. Now choose the team.' })
    } catch (error) {
      console.error('Error uploading squad file:', error)
      $q.notify({ type: 'negative', message: `Failed to load the squad file: ${error.message}` })
    } finally {
      isUploadingSquad.value = false
    }
  }

  /** Starts afresh for a dataset, from the address and the club the user manages. */
  function start(query, managedTeam) {
    const asked = queryToNeed(query)
    squadFile.value = null
    chosenSort.value = null
    selectedPlayer.value = null
    team.value = asked.team ?? managedTeam
    selectPosition(null)
    view.value = asked.view
    Object.assign(need, defaultNeed(), asked.need)
    if (!need.position && !asked.anyPosition) need.position = strip.value[0]?.position ?? null
    basePlayer.value = squad.value.find(({ uid }) => String(uid) === asked.against) ?? null
  }

  return {
    team,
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
    roleOptions,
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
    counts,
    sort,
    sortBy,
    results,
    hiddenWithoutFee,
    selected,
    selectPlayer: (player) => {
      selectedPlayer.value = player
    },
    relaxations,
    coverOffer,
    start,
  }
}
