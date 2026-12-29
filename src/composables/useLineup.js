import { useQuasar } from 'quasar'
import { computed, ref, shallowRef, watch } from 'vue'
import { formations, getFormationLayout } from '../utils/formations'
import {
  computeSquadComposition,
  findBestFormation,
  getPlayerOverallForRole,
  getPlayerShortPositions,
  getSlotExactPositions,
  rateLines,
} from './useBestXI'

const TONES = {
  success: ['bg-green-2 text-positive', 'bg-positive text-white'],
  info: ['bg-blue-2 text-primary', 'bg-info text-white'],
  warning: ['bg-warning text-dark', 'bg-warning text-dark'],
  error: ['bg-red-2 text-negative', 'bg-negative text-white'],
  muted: ['text-grey-7', 'text-grey-5'],
}

export const formationOptions = Object.entries(formations).map(([value, { name }]) => ({
  label: name,
  value,
}))

/**
 * The lineup of a team or nation: its formation, best XI and depth chart. Everything follows
 * from the players and the formation, so the lineup shown always belongs to the squad shown.
 * @param {Object} options
 * @param {string} options.subject What the squad is, for messages: "team" or "nation"
 * @param {number} [options.minStarters] Starters a formation needs to be picked automatically
 */
export function useLineup({ subject, minStarters }) {
  const $q = useQuasar()
  const players = shallowRef([])
  const selectedFormationKey = ref(null)
  // Why there is no lineup: { text, tone }.
  const notice = ref(null)
  // The starters after the user dragged a player, until the squad or formation changes.
  const movedStarters = shallowRef(null)

  const currentFormationLayout = computed(() => getFormationLayout(selectedFormationKey.value))

  const lineup = computed(() =>
    selectedFormationKey.value && players.value.length > 0
      ? computeSquadComposition(players.value, currentFormationLayout.value)
      : { squadComposition: {}, bestTeamAverageOverall: null }
  )
  const squadComposition = computed(() => lineup.value.squadComposition)

  const starters = computed(() => {
    if (movedStarters.value) return movedStarters.value
    return Object.fromEntries(
      Object.entries(squadComposition.value).map(([slotId, [starter]]) => [
        slotId,
        starter
          ? {
              ...starter.player,
              Overall: starter.overallInRole,
              exactPositionMatch: starter.exactMatch,
            }
          : null,
      ])
    )
  })

  const averageOverall = computed(() => {
    if (!movedStarters.value) return lineup.value.bestTeamAverageOverall
    const ratings = Object.values(movedStarters.value)
      .filter(Boolean)
      .map((player) => player.Overall)
    return Math.round(ratings.reduce((a, b) => a + b, 0) / ratings.length)
  })

  const lineRatings = computed(() => rateLines(starters.value, currentFormationLayout.value))

  const message = computed(() => {
    if (notice.value) return notice.value
    if (players.value.length === 0) return { text: '', tone: 'muted' }
    if (!selectedFormationKey.value) return { text: 'Select a formation.', tone: 'muted' }
    if (movedStarters.value) {
      return {
        text: `Lineup adjusted. New Avg Overall: ${averageOverall.value}. (Depth chart not updated by drag & drop).`,
        tone: 'info',
      }
    }
    if (!averageOverall.value) {
      return {
        text: 'Could not assign any suitable players to form a Best XI.',
        tone: 'error',
      }
    }
    return {
      text: `Best XI & Depth calculated. Average Overall: ${averageOverall.value}.`,
      tone: 'success',
    }
  })
  const calculationMessage = computed(() => message.value.text)
  const calculationMessageClass = computed(
    () => TONES[message.value.tone][$q.dark.isActive ? 1 : 0]
  )

  // Synchronous, so that a render never combines a new squad with the old one's moves.
  watch(
    [players, selectedFormationKey],
    () => {
      movedStarters.value = null
      if (selectedFormationKey.value) notice.value = null
    },
    { flush: 'sync' }
  )

  const goalkeeperCount = computed(
    () => players.value.filter((p) => p.position_groups?.includes('Goalkeepers')).length
  )

  /** Shows a squad in its best formation. */
  function setSquad(squad) {
    players.value = squad
    selectedFormationKey.value = findBestFormation(squad, minStarters)
    if (squad.length === 0) {
      notice.value = { text: `No players found for this ${subject}.`, tone: 'muted' }
    } else if (!selectedFormationKey.value) {
      notice.value = { text: `No suitable formation found for this ${subject}.`, tone: 'muted' }
    }
  }

  /** Removes the squad. `reason` says why, when it could not be loaded. */
  function clearSquad(reason = '') {
    players.value = []
    selectedFormationKey.value = null
    notice.value = reason ? { text: reason, tone: 'error' } : null
  }

  const inSlot = (name, role) => {
    const player = players.value.find((p) => p.name === name)
    return (
      player && {
        ...player,
        Overall: getPlayerOverallForRole(player, role),
        exactPositionMatch: getPlayerShortPositions(player).some((pos) =>
          getSlotExactPositions(role).includes(pos)
        ),
      }
    )
  }

  /** Puts a dragged player in another slot, and whoever was there in the player's old slot. */
  function movePlayer({ player, fromSlotId, toSlotId, toSlotRole }) {
    const moved = inSlot(player.name, toSlotRole)
    if (!moved) return
    const next = { ...starters.value, [toSlotId]: moved }
    if (fromSlotId) {
      const replaced = starters.value[toSlotId]
      const fromSlot = currentFormationLayout.value
        .flatMap((row) => row.positions)
        .find((slot) => slot.id === fromSlotId)
      next[fromSlotId] = (replaced && fromSlot && inSlot(replaced.name, fromSlot.role)) || null
    }
    movedStarters.value = next
  }

  /** Undoes every move, back to the calculated best XI. */
  function reset() {
    movedStarters.value = null
  }

  return {
    players,
    formationOptions,
    selectedFormationKey,
    currentFormationLayout,
    squadComposition,
    starters,
    averageOverall,
    lineRatings,
    calculationMessage,
    calculationMessageClass,
    // Only when keepers are most of the squad: the table then shows goalkeeper columns.
    isGoalkeeperView: computed(() => goalkeeperCount.value > players.value.length / 2),
    setSquad,
    clearSquad,
    movePlayer,
    isMoved: computed(() => movedStarters.value !== null),
    reset,
  }
}
