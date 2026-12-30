<template>
    <SectionCard title="World XI" icon="public" class="world-xi">
        <template #actions>
            <SegmentedControl v-model="mode" :options="MODES" label="Pick the World XI by" />
            <q-select
                v-model="formationKey"
                :options="formationOptions"
                label="Formation"
                outlined
                dense
                emit-value
                map-options
                class="world-xi__formation"
            />
            <q-toggle v-model="teamOfTheYear" label="Team of the Year cards" />
            <LineupImagesButton
                :players="loading || problem ? [] : Object.values(picks)"
                :dataset-id="datasetId"
                title="the World XI"
            />
        </template>

        <p class="world-xi__summary">{{ summary }}</p>

        <div v-if="loading" class="world-xi__loading">
            <q-spinner-dots color="primary" size="2.5em" />
        </div>
        <EmptyState v-else-if="problem" icon="person_off" title="No World XI" :description="problem">
            <template v-if="failed" #actions>
                <q-btn flat no-caps color="primary" label="Try again" @click="load()" />
            </template>
        </EmptyState>
        <div v-else class="world-xi__pitch">
            <PitchDisplay
                :formation="layout"
                :players="starters"
                display-mode="cards"
                disable-drag
                :currency-symbol="playerStore.detectedCurrencySymbol"
                :dataset-id="datasetId"
                @player-click="openPlayer"
            >
                <template v-if="mode === 'performance'" #card-note="{ player }">
                    <span class="world-xi__rating" title="Average rating">
                        {{ averageRatingOf(player).toFixed(2) }}
                    </span>
                </template>
            </PitchDisplay>
        </div>

        <PlayerDetailDialog
            :player="openedPlayer"
            :show="showPlayer"
            :currency-symbol="playerStore.detectedCurrencySymbol"
            :dataset-id="datasetId"
            @close="showPlayer = false"
        />
    </SectionCard>
</template>

<script>
import { computed, defineComponent, ref, shallowRef, watch } from 'vue'
import { getPlayerOverallForRole } from '@/composables/useBestXI'
import { useLatest } from '@/composables/useLatest'
import { formationOptions } from '@/composables/useLineup'
import SegmentedControl from '@/pages/performance/components/SegmentedControl.vue'
import { fetchWorldXiCandidates } from '@/services/datasetPlayers'
import { usePlayerStore } from '@/stores/playerStore'
import { getFormationLayout } from '@/utils/formations'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '@/utils/lazyDialog'
import { cardPositions } from '@/utils/playerCardMapper'
import { createTeamOfTheYear } from '@/utils/teamOfTheSeason'
import { averageRatingOf, pickWorldXi, ratePerformance } from '@/utils/worldXi'
import LineupImagesButton from '../LineupImagesButton.vue'
import EmptyState from '../layout/EmptyState.vue'
import SectionCard from '../layout/SectionCard.vue'
import PitchDisplay from '../PitchDisplay.vue'

const MODES = [
  { value: 'overall', label: 'Overall rating' },
  { value: 'performance', label: 'Top 5 leagues performers' },
]

// Which attributes matter in a slot: wing-backs count as full-backs.
const upgradePositionOf = (slotRole) => {
  const position = cardPositions(slotRole)[0]
  return { RWB: 'RB', LWB: 'LB' }[position] ?? position
}

export default defineComponent({
  name: 'WorldXiWidget',
  components: {
    EmptyState,
    LineupImagesButton,
    PitchDisplay,
    PlayerDetailDialog,
    SectionCard,
    SegmentedControl,
  },
  setup() {
    const playerStore = usePlayerStore()
    const datasetId = computed(() => playerStore.currentDatasetId)
    const mode = ref('overall')
    const formationKey = ref('433_wide')
    const teamOfTheYear = ref(false)
    const layout = computed(() => getFormationLayout(formationKey.value))

    // Everyone the eleven can come from, with their leagues. See world_xi.go.
    const candidates = useLatest(() => fetchWorldXiCandidates(datasetId.value, mode.value))
    watch(
      [datasetId, mode, () => playerStore.revision],
      () => (datasetId.value ? candidates.load() : candidates.clear()),
      { immediate: true }
    )
    const leagues = computed(() => candidates.value.value?.leagues ?? [])
    const picks = computed(() => {
      const players = candidates.value.value?.players ?? []
      return mode.value === 'performance'
        ? pickWorldXi(players, layout.value, ratePerformance)
        : pickWorldXi(players, layout.value)
    })
    // As the pitch shows them: rated in the position they play.
    const starters = computed(() => {
      const slots = layout.value
        .flatMap((row) => row.positions)
        .filter((slot) => picks.value[slot.id])
      let players = slots.map((slot) => {
        const player = picks.value[slot.id]
        const Overall = getPlayerOverallForRole(player, slot.role)
        return { ...player, Overall, exactPositionMatch: true }
      })
      if (teamOfTheYear.value) {
        const lineup = players.map((player, index) => ({
          player,
          displayPosition: upgradePositionOf(slots[index].role),
        }))
        players = createTeamOfTheYear(lineup, candidates.value.value?.leagueAverages ?? {})
      }
      return Object.fromEntries(slots.map((slot, index) => [slot.id, players[index]]))
    })

    const loading = candidates.isLoading
    const problem = computed(() => {
      if (!datasetId.value) return 'The players of this save are not loaded.'
      if (candidates.error.value) return 'The players could not be loaded.'
      if (Object.keys(picks.value).length > 0) return ''
      return mode.value === 'performance'
        ? 'Nobody in the top five leagues has an average rating yet.'
        : 'Nobody in this save fits the formation.'
    })
    const summary = computed(() => {
      if (mode.value === 'overall')
        return 'The best players in the save by overall in their position.'
      const names = leagues.value.map(({ name }) => name).join(', ')
      return `The best average ratings among first-team regulars in the top five leagues by reputation${names ? `: ${names}` : ''}.`
    })

    const openedPlayer = shallowRef(null)
    const showPlayer = ref(false)
    const openPlayer = (player) => {
      // The Dataset's own player: the one on the pitch has the overall of its slot.
      openedPlayer.value =
        Object.values(picks.value).find((picked) => picked.uid === player.uid) ?? player
      showPlayer.value = true
    }

    return {
      MODES,
      averageRatingOf,
      datasetId,
      formationKey,
      formationOptions,
      layout,
      failed: computed(() => Boolean(candidates.error.value)),
      load: candidates.load,
      loading,
      mode,
      openPlayer,
      openedPlayer,
      picks,
      playerStore,
      problem,
      showPlayer,
      starters,
      summary,
      teamOfTheYear,
    }
  },
})
</script>

<style lang="scss" scoped>
.world-xi {
    // The pitch needs the width of the whole dashboard.
    grid-column: 1 / -1;
    min-width: 0;

    :deep(.section-card__actions) {
        flex-wrap: wrap;
    }

    &__formation {
        width: 260px;
        max-width: 100%;
    }

    &__summary {
        margin: 0;
        font-size: 0.85rem;
        color: var(--text-secondary);
    }

    &__loading {
        display: grid;
        place-items: center;
        min-height: 320px;
    }

    &__pitch {
        overflow-x: auto;

        // Room for a line of five cards: narrower screens scroll sideways.
        :deep(.pitch-container) {
            min-width: 540px;
        }
    }

    &__rating {
        position: absolute;
        top: 0;
        left: 50%;
        transform: translateX(-50%);
        padding: 1px 8px;
        border-radius: 999px;
        background: rgba(0, 0, 0, 0.78);
        color: #fff;
        font-size: 0.75rem;
        font-weight: 700;
        font-variant-numeric: tabular-nums;
    }
}
</style>
