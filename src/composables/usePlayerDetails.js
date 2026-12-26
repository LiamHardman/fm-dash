import { computed, ref, shallowRef, watch } from 'vue'
import {
  fetchFullPlayerStats,
  fetchManagedSquad,
  fetchPlayerStanding,
  fetchScoutStars,
} from '../services/playerService'
import { useComparisonStore } from '../stores/comparisonStore'
import { usePlayerStore } from '../stores/playerStore'
import {
  getComparisonGroup,
  getComparisonOptions,
  getMainPosition,
  getPlayablePositions,
  groupText,
} from '../utils/comparisonGroups'
import { uidOf } from '../utils/playerFacts'
import {
  hasPhaseRoles,
  outOfPossessionRolesOf,
  parseRole,
  roleScore,
  rolesOf,
} from '../utils/playerRoles'
import { playerInYear, seasonText, yearMonthText } from '../utils/playerYears'

const TOP_LEAGUES = 'top5'
const ALL_LEAGUES = 'all'
// An attribute that counts this much in a role (of 100) is a key one.
const KEY_WEIGHT = 60

const leagueOption = (name) => ({ value: name, label: name })

// Lists leave out `attributes`. The numbers stand in for them.
const withAttributes = (player) =>
  Object.keys(player.attributes || {}).length > 0
    ? player
    : {
        ...player,
        attributes: { ...player.numericAttributes, ...player.performanceStatsNumeric },
      }

/**
 * Loads something again whenever asked, keeping only what the latest request gave.
 * @param {Function} fetchValue
 */
function useLatest(fetchValue) {
  const value = shallowRef(null)
  const error = ref(null)
  const isLoading = ref(false)
  let latest = 0

  async function load({ keepOld = false } = {}) {
    const request = ++latest
    if (!keepOld) value.value = null
    error.value = null
    isLoading.value = true
    try {
      const loaded = await fetchValue()
      if (request === latest) value.value = loaded
    } catch (reason) {
      if (request !== latest) return
      value.value = null
      error.value = reason.message
    } finally {
      if (request === latest) isLoading.value = false
    }
  }
  function clear() {
    latest++
    value.value = null
    error.value = null
    isLoading.value = false
  }
  return { value, error, isLoading, load, clear }
}

/**
 * Everything about the player of a dialog: the details that lists leave out, how the player
 * compares with others, and the user's own squad.
 * @param {Object} props The dialog's props: `show`, `player`, `datasetId` and
 *   `initialScoutPosition`
 * @param {Function} [then] what usePlayerYear loaded of an earlier year to show the player in,
 *   or null for now
 */
export function usePlayerDetails(props, then = () => null) {
  const comparisonStore = useComparisonStore()
  const playerStore = usePlayerStore()

  const details = useLatest(async () => {
    const { data } = await fetchFullPlayerStats(props.datasetId, uidOf(props.player))
    if (!data?.player) throw new Error('The player was not found.')
    return data.player
  })
  const playerNow = computed(() => props.player && { ...props.player, ...details.value.value })
  const player = computed(() => {
    if (!playerNow.value) return null
    return withAttributes(then() ? playerInYear(playerNow.value, then()) : playerNow.value)
  })
  // Others are only known as they are now, so an earlier year has no percentiles.
  const ofNow = (percentile) => (then() ? null : percentile)
  const isGoalkeeper = computed(() => getPlayablePositions(player.value).includes('GK'))

  // The role that attributes and team-mates are judged by.
  const roles = computed(() => rolesOf(player.value))
  const chosenRole = ref(null)
  const role = computed(() => chosenRole.value || roles.value[0]?.roleName || '')
  const outOfPossessionRoles = computed(() => outOfPossessionRolesOf(player.value))
  // The role to look for in the player list, which lacks the roles without the ball.
  const listedRole = computed(() =>
    roles.value.some(({ roleName }) => roleName === role.value)
      ? role.value
      : roles.value[0]?.roleName || ''
  )

  // The group of positions to compare with: that of the role, or the user's choice.
  const chosenGroup = ref(null)
  const group = computed({
    get: () =>
      chosenGroup.value ||
      getComparisonGroup(parseRole(role.value).position || getMainPosition(player.value)),
    set: (value) => {
      chosenGroup.value = value
    },
  })
  function selectRole(roleName) {
    chosenRole.value = roleName
    chosenGroup.value = null
    chosenPosition.value = ''
  }

  // The position to scout the player in: that of the role, or the user's choice.
  const chosenPosition = ref('')
  const positions = computed(() => {
    const listed = player.value?.shortPositions ?? player.value?.ShortPositions
    return listed?.length ? listed : getPlayablePositions(player.value)
  })
  const position = computed({
    get: () => {
      const ofRole = parseRole(role.value).position
      return (
        chosenPosition.value ||
        (positions.value.includes(ofRole) ? ofRole : positions.value[0]) ||
        ''
      )
    },
    set: (value) => {
      chosenPosition.value = value
    },
  })

  // The divisions to compare with. The choice stays when another player opens.
  const divisions = ref(TOP_LEAGUES)
  const standing = useLatest(() =>
    fetchPlayerStanding(props.datasetId, uidOf(props.player), divisions.value)
  )

  // The managed club. The dialog works without one.
  const squad = useLatest(() => fetchManagedSquad(props.datasetId))
  const managedClub = computed(() => squad.value.value)
  const stars = useLatest(async () => {
    const [uid, starsPosition] = [uidOf(props.player), position.value]
    const found = await fetchScoutStars(props.datasetId, uid, starsPosition)
    return found && { ...found, uid, position: starsPosition }
  })

  // The player to compare with: nobody until the user picks one.
  const opponentUid = ref('')
  const opponentStanding = useLatest(() =>
    fetchPlayerStanding(props.datasetId, opponentUid.value, divisions.value)
  )
  // Those of the player list come without their roles out of possession.
  const opponentDetails = useLatest(async () => {
    const { data } = await fetchFullPlayerStats(props.datasetId, opponentUid.value)
    return data?.player ?? null
  })
  const opponents = computed(() => {
    const byUid = new Map()
    const inRole = (managedClub.value?.players ?? [])
      .filter((other) => roleScore(other, role.value) !== null)
      .sort((a, b) => roleScore(b, role.value) - roleScore(a, role.value))
    for (const other of [
      ...inRole,
      ...comparisonStore.getPlayersForDataset(props.datasetId),
      ...(managedClub.value?.players ?? []),
    ]) {
      const uid = String(uidOf(other))
      const isShown = roleScore(other, role.value) !== null || uid === opponentUid.value
      const isCompared = comparisonStore.isInComparison(props.datasetId, other)
      if (uid !== String(uidOf(props.player)) && !byUid.has(uid) && (isShown || isCompared))
        byUid.set(uid, other)
    }
    return byUid
  })
  const opponent = computed(() => {
    const found = opponents.value.get(opponentUid.value)
    if (!found) return null
    // The player list, when it is of this dataset, has the texts that a squad leaves out.
    const listed =
      playerStore.currentDatasetId === props.datasetId &&
      playerStore.allPlayers.find((other) => String(uidOf(other)) === opponentUid.value)
    const outOfPossessionRoles =
      found.outOfPossessionRoles ?? opponentDetails.value.value?.outOfPossessionRoles
    return withAttributes({ ...found, ...listed, outOfPossessionRoles })
  })
  function selectOpponent(uid) {
    opponentUid.value = uid
    opponentDetails.clear()
    if (!uid) {
      opponentStanding.clear()
      return
    }
    opponentStanding.load()
    if (hasPhaseRoles(player.value) && !opponents.value.get(uid)?.outOfPossessionRoles) {
      opponentDetails.load()
    }
  }

  function selectDivisions(value) {
    divisions.value = value
    // The labels follow what the standing says it compares with, so the old one can stay.
    standing.load({ keepOld: true })
    if (opponentUid.value) opponentStanding.load({ keepOld: true })
  }
  const topLeagues = computed(() => standing.value.value?.topLeagues ?? [])
  // A dataset without divisions has none, and then everyone is compared with.
  const hasTopLeagues = computed(() => !standing.value.value || topLeagues.value.length > 0)
  const divisionOptions = computed(() => {
    const own = [managedClub.value?.division, player.value?.division]
    // The chosen one stays on offer for a player of another dataset.
    if (!standing.value.value?.leagues?.includes(divisions.value)) own.push(divisions.value)
    return [
      ...(hasTopLeagues.value ? [{ value: TOP_LEAGUES, label: 'Top five leagues' }] : []),
      { value: ALL_LEAGUES, label: 'All leagues' },
      ...[...new Set(own)]
        .filter((name) => name && name !== '-' && name !== TOP_LEAGUES && name !== ALL_LEAGUES)
        .map(leagueOption),
    ]
  })
  // Every league by name, each in one place only.
  const divisionGroups = computed(() => {
    const offered = new Set(divisionOptions.value.map(({ value }) => value))
    const others = (names) => names.filter((name) => !offered.has(name)).map(leagueOption)
    const top = topLeagues.value
    const rest = (standing.value.value?.leagues ?? []).filter((name) => !top.includes(name))
    return [
      { label: 'In the top five', options: others(top) },
      { label: 'Other leagues', options: others(rest) },
    ].filter(({ options }) => options.length > 0)
  })
  /** Who the player is compared with, such as "strikers in the top five leagues". */
  const against = computed(() => {
    const used = standing.value.value?.divisions
    const where = { [TOP_LEAGUES]: 'the top five leagues', [ALL_LEAGUES]: 'all leagues' }[used]
    return `${groupText(group.value)} in ${where || used}`
  })

  const loadStanding = () => standing.load()
  // The player on show, so that opening the dialog again does not load them again.
  let loaded = {}
  watch(
    () => [props.show, props.player, props.datasetId],
    ([show, current, datasetId]) => {
      if (!show || !datasetId || uidOf(current) === undefined) return
      if (loaded.player === current && loaded.datasetId === datasetId && !details.error.value)
        return
      loaded = { player: current, datasetId }
      chosenRole.value = null
      chosenGroup.value = null
      chosenPosition.value = props.initialScoutPosition
      selectOpponent('')
      details.load()
      standing.load()
      squad.load()
    },
    { immediate: true }
  )
  // They are against today's squad and division, so those of today stay for an earlier year.
  watch([managedClub, position, () => !then()], ([club, pos, isNow]) => {
    if (!club || !pos) stars.clear()
    else if (isNow) stars.load({ keepOld: stars.value.value?.uid === uidOf(props.player) })
  })

  return {
    player,
    /** The player as in the save, whichever year is on show. */
    playerNow,
    uid: computed(() => uidOf(player.value)),
    club: computed(() => (player.value?.club === '-' ? '' : player.value?.club || '')),
    isGoalkeeper,
    isLoading: details.isLoading,
    error: details.error,
    loadDetails: () => details.load(),
    /** The month of an earlier year on show, such as "Jun 2047", or an empty text for now. */
    monthShown: computed(() => (then() ? yearMonthText(then().ratings.month) : '')),
    /** Its season, such as "2046/47". */
    seasonShown: computed(() => (then() ? seasonText(then().ratings.month) : '')),

    roles,
    outOfPossessionRoles,
    hasPhaseRoles: computed(() => hasPhaseRoles(player.value)),
    role,
    listedRole,
    selectRole,
    group,
    groupOptions: computed(() => getComparisonOptions(player.value)),
    divisions: computed(() =>
      divisions.value === TOP_LEAGUES && !hasTopLeagues.value ? ALL_LEAGUES : divisions.value
    ),
    divisionOptions,
    divisionGroups,
    selectDivisions,
    topLeagues,
    against,

    standingError: standing.error,
    isStandingLoading: standing.isLoading,
    loadStanding,
    minMinutes: computed(() => standing.value.value?.minMinutes ?? 0),
    attributeStanding: (key) => {
      const found = standing.value.value?.attributes[group.value]?.[key]
      return found ? { ...found, percentile: ofNow(found.percentile) } : null
    },
    roleWeight: (key) => standing.value.value?.roleWeights[role.value]?.[key] ?? 0,
    isKeyAttribute: (key) =>
      (standing.value.value?.roleWeights[role.value]?.[key] ?? 0) >= KEY_WEIGHT,
    statPercentile: (key) => ofNow(percentileOf(standing.value.value, group.value, key)),
    /** { min, low, high, max } of a stat in the group. */
    statRange: (key) => standing.value.value?.ranges?.[group.value]?.[key] ?? null,
    opponentPercentile: (key) => percentileOf(opponentStanding.value.value, group.value, key),

    positions,
    position,
    /** { squadStars, divisionStars, position }, always as of now. */
    stars: stars.value,
    managedClub,
    managedTeamMissing: computed(
      () => !managedClub.value && !squad.isLoading.value && !squad.error.value
    ),
    opponents,
    opponentUid,
    opponent,
    selectOpponent,
  }
}

function percentileOf(standing, group, key) {
  const percentile = standing?.performance[group]?.[key]
  return percentile >= 0 ? percentile : null
}
