<template>
    <q-dialog
        :model-value="show"
        class="player-dialog"
        backdrop-filter="blur(3px)"
        transition-show="scale"
        transition-hide="scale"
        :maximized="$q.screen.width <= 860"
        @hide="$emit('close')"
    >
        <q-card class="player-detail" :aria-label="player?.name || 'Player details'">
            <template v-if="player?.name">
                <PlayerBar
                    :player="player"
                    :club="details.club"
                    :managed-club="details.managedClub?.club"
                    :currency="currencySymbol"
                    :logo-version="logoVersion"
                >
                    <template #card>
                        <PlayerCardMenu
                            :card-player="cardPlayer"
                            :club="details.club"
                            :currency="currencySymbol"
                            :dataset-id="datasetId"
                            :logo-version="logoVersion"
                            @open-card-generator="showCardGenerator = true"
                            @logo-change="logoVersion++"
                        />
                    </template>
                    <template #actions>
                        <button type="button" class="detail-button" :aria-pressed="isCompared" @click="toggleComparison">
                            {{ isCompared ? 'In comparison' : 'Add to comparison' }}
                        </button>
                        <q-btn v-close-popup flat round dense icon="close" aria-label="Close" class="player-detail__close" />
                    </template>
                </PlayerBar>

                <q-tabs
                    v-if="snapshotTabs.length > 1"
                    :model-value="activeSnapshotIndex"
                    dense
                    no-caps
                    active-color="primary"
                    indicator-color="primary"
                    align="left"
                    class="player-detail__snapshots"
                    @update:model-value="$emit('update:activeSnapshotIndex', $event)"
                >
                    <q-tab v-for="({ label }, index) in snapshotTabs" :key="index" :name="index" :label="label" />
                </q-tabs>

                <div ref="scroller" class="player-detail__scroll">
                    <div v-if="verdict" class="verdict">
                        <b>{{ verdict.headline }}</b>
                        <span>{{ verdict.detail }}</span>
                    </div>

                    <div class="toolbar">
                        <SegmentedControl v-model="activeTab" :options="TABS" label="View" class="toolbar__tabs" />
                        <template v-if="activeTab !== 'scoutReport'">
                            <LabelledSelect
                                :model-value="details.opponentUid"
                                :options="opponentOptions"
                                label="Compare with"
                                class="toolbar__first-select"
                                @update:model-value="details.selectOpponent"
                            />
                            <template v-if="activeTab !== 'background'">
                                <LabelledSelect
                                    :model-value="details.divisions"
                                    :options="details.divisionOptions"
                                    label="Typical range"
                                    :hint="topLeaguesHint"
                                    @update:model-value="details.selectDivisions"
                                />
                                <LabelledSelect v-model="details.group" :options="details.groupOptions" label="Position" />
                            </template>
                        </template>
                    </div>

                    <div class="player-detail__body">
                        <div v-if="details.error" role="alert" class="detail-empty player-detail__error">
                            <b>Some details could not be loaded</b>
                            {{ details.error }}
                            <button type="button" class="detail-link" @click="details.loadDetails()">Try again</button>
                        </div>
                        <AttributesView v-if="activeTab === 'attributes'" :details="details" :currency="currencySymbol" />
                        <PerformanceView v-else-if="activeTab === 'performance'" :details="details" :currency="currencySymbol" />
                        <BackgroundView
                            v-else-if="activeTab === 'background'"
                            :details="details"
                            :dataset-id="datasetId"
                            :currency="currencySymbol"
                        />
                        <div v-else class="scout-columns">
                            <ScoutReportTab
                                :player="player"
                                :dataset-id="datasetId"
                                :currency-symbol="currencySymbol"
                                :initial-position="initialScoutPosition"
                                @open="openOther"
                            />
                            <SimilarPlayers
                                :details="details"
                                :dataset-id="datasetId"
                                :currency="currencySymbol"
                                @open="openOther"
                            />
                        </div>
                    </div>
                </div>
            </template>
            <template v-else>
                <q-btn v-close-popup flat round dense icon="close" aria-label="Close" class="player-detail__lone-close" />
                <EmptyState
                    icon="person_off"
                    title="Player data not available"
                    description="Unable to load player information."
                />
            </template>
        </q-card>
    </q-dialog>

    <CardGeneratorDialog
        v-if="player && showCardGenerator"
        :show="showCardGenerator"
        :player="props.player"
        @close="showCardGenerator = false"
    />
    <!-- Another player opens on top, so that closing them leads back here. -->
    <PlayerDetailDialog
        v-if="otherPlayer"
        :player="otherPlayer"
        :show="showOther"
        :currency-symbol="currencySymbol"
        :dataset-id="datasetId"
        @close="showOther = false"
    />
</template>

<script setup>
import { useQuasar } from 'quasar'
import { computed, defineAsyncComponent, reactive, ref, shallowRef, watch } from 'vue'
import { usePlayerDetails } from '../composables/usePlayerDetails'
import SegmentedControl from '../pages/performance/components/SegmentedControl.vue'
import { useComparisonStore } from '../stores/comparisonStore'
import { usePlayerStore } from '../stores/playerStore'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '../utils/lazyDialog'
import { uidOf } from '../utils/playerFacts'
import { roleScore } from '../utils/playerRoles'
import { getVerdict } from '../utils/playerVerdict'
import EmptyState from './layout/EmptyState.vue'
import AttributesView from './player-detail/AttributesView.vue'
import BackgroundView from './player-detail/BackgroundView.vue'
import LabelledSelect from './player-detail/LabelledSelect.vue'
import PerformanceView from './player-detail/PerformanceView.vue'
import PlayerBar from './player-detail/PlayerBar.vue'
import PlayerCardMenu from './player-detail/PlayerCardMenu.vue'
import SimilarPlayers from './player-detail/SimilarPlayers.vue'

const ScoutReportTab = defineAsyncComponent(() => import('./ScoutReportTab.vue'))
const CardGeneratorDialog = defineAsyncComponent(() => import('./CardGeneratorDialog.vue'))

const props = defineProps({
  player: { type: Object, default: null },
  show: { type: Boolean, default: false },
  currencySymbol: { type: String, default: '$' },
  datasetId: { type: String, default: null },
  // One entry ({ label }) per snapshot of the player, when the caller has several, for example
  // from saves over time. The caller swaps `player` and `datasetId` on
  // `update:activeSnapshotIndex`.
  snapshotTabs: { type: Array, default: () => [] },
  activeSnapshotIndex: { type: Number, default: 0 },
  // The tab to open on: 'attributes', 'performance', 'background' or 'scoutReport'.
  initialTab: { type: String, default: 'attributes' },
  // The position to select on the scout report tab, instead of the player's best.
  initialScoutPosition: { type: String, default: '' },
})
defineEmits(['close', 'update:activeSnapshotIndex'])

const TABS = [
  { value: 'attributes', label: 'Attributes' },
  { value: 'performance', label: 'Performance' },
  { value: 'background', label: 'Background' },
  { value: 'scoutReport', label: 'Scout report' },
]

const $q = useQuasar()
const playerStore = usePlayerStore()
const comparisonStore = useComparisonStore()

const activeTab = ref(props.initialTab)
const showCardGenerator = ref(false)
// Changes when the user corrects the club's logo, to load it again.
const logoVersion = ref(0)

const details = reactive(usePlayerDetails(props))
const player = computed(() => details.player)

// Another player opens on the first tab. Another snapshot of the same one stays where it was.
watch(
  () => uidOf(props.player),
  () => {
    activeTab.value = props.initialTab
  }
)
const scroller = ref(null)
watch(
  [activeTab, () => props.player],
  () => {
    if (scroller.value) scroller.value.scrollTop = 0
  },
  { flush: 'post' }
)

// A team of the season has the player on a special card, with a rating and position of its own.
const cardPlayer = computed(() => {
  if (!props.player.totsDisplayPosition) return player.value
  const { attributes, numericAttributes } = player.value
  return { ...player.value, ...props.player, attributes, numericAttributes }
})

const verdict = computed(() =>
  details.managedClub && details.role
    ? getVerdict(player.value, details.role, details.managedClub.players, props.currencySymbol)
    : null
)

const opponentOptions = computed(() => [
  { value: '', label: 'Nobody' },
  ...[...details.opponents].map(([value, other]) => ({
    value,
    label: `${other.name} (${roleScore(other, details.role) ?? '–'})`,
  })),
])
const topLeaguesHint = computed(() =>
  details.topLeagues.length ? `Top five leagues: ${details.topLeagues.join(', ')}` : ''
)

const otherPlayer = shallowRef(null)
const showOther = ref(false)
function openOther(other) {
  otherPlayer.value = other
  showOther.value = true
}

const isCompared = computed(
  () =>
    !!props.player &&
    !!playerStore.currentDatasetId &&
    comparisonStore.isInComparison(playerStore.currentDatasetId, props.player)
)

function toggleComparison() {
  const { currentDatasetId } = playerStore
  if (!currentDatasetId) return
  const { name } = props.player
  if (isCompared.value) {
    comparisonStore.removeFromComparison(currentDatasetId, props.player)
    $q.notify({ type: 'info', message: `${name} removed from comparison`, timeout: 1500 })
  } else if (comparisonStore.addToComparison(currentDatasetId, props.player)) {
    $q.notify({ type: 'positive', message: `${name} added to comparison`, timeout: 1500 })
  } else {
    $q.notify({ type: 'warning', message: 'Comparison is full (max 4 players)', timeout: 1500 })
  }
}
</script>

<style lang="scss">
/* The backdrop is part of q-dialog, out of reach of scoped styles. */
.player-dialog .q-dialog__backdrop {
    background: rgba(0, 0, 0, 0.5);

    .body--dark & {
        background: rgba(0, 0, 0, 0.8);
    }
}

/* Shared by the views of the dialog, and by its card menu, which is outside the dialog. */
.player-detail,
.card-menu {
    // The player compared with, and the user's own club.
    --versus: #c2500f;
    --track: rgba(0, 0, 0, 0.16);
    --on-accent: #ffffff;

    .body--dark & {
        --versus: #f08a45;
        --track: rgba(255, 255, 255, 0.2);
        --on-accent: #0b1a33;
    }

    .detail-heading {
        margin: 0 0 4px;
        padding-bottom: 5px;
        border-bottom: 1px solid var(--surface-border-strong);
        font-size: 1rem;
        font-weight: 650;
        line-height: 1.4;
        letter-spacing: normal;
    }

    .detail-note {
        margin: 6px 0;
        color: var(--text-secondary);
        font-size: 0.8125rem;
    }

    .detail-empty {
        max-width: 66ch;
        padding: 22px;
        border: 1px dashed var(--surface-border-strong);
        border-radius: var(--radius-md);
        color: var(--text-secondary);

        b {
            display: block;
            margin-bottom: 3px;
            color: var(--text-primary);
        }
    }

    .detail-button {
        padding: 7px 12px;
        border: 1px solid var(--surface-border-strong);
        border-radius: var(--radius-sm);
        background: var(--surface-card);
        color: var(--text-primary);
        font: inherit;
        font-weight: 550;
        white-space: nowrap;
        cursor: pointer;

        &:hover {
            background: var(--accent-soft);
        }

        &:disabled {
            opacity: 0.6;
            cursor: default;
        }

        &[aria-pressed='true'] {
            border-color: var(--accent);
            background: var(--accent-soft-strong);
        }

        &--primary,
        &--primary:hover {
            border-color: var(--accent);
            background: var(--accent);
            color: var(--on-accent);
        }
    }

    .detail-link {
        padding: 0;
        border: 0;
        background: none;
        color: var(--accent);
        font: inherit;
        font-weight: 600;
        text-align: left;
        cursor: pointer;

        &:hover {
            text-decoration: underline;
        }
    }

    .detail-button:focus-visible,
    .detail-link:focus-visible {
        outline: 2px solid var(--accent);
        outline-offset: 2px;
    }

    .detail-table {
        overflow-x: auto;

        table {
            width: 100%;
            border-collapse: collapse;
        }

        th,
        td {
            padding: 6px 10px;
            border-bottom: 1px solid var(--surface-border);
            text-align: right;
            white-space: nowrap;

            &:first-child {
                padding-left: 0;
            }
        }

        th {
            color: var(--text-secondary);
            font-size: 0.7813rem;
            font-weight: 500;
        }

        .text-left {
            text-align: left;
        }

        small {
            display: block;
            color: var(--text-secondary);
        }

        tfoot td {
            border: 0;
            font-weight: 700;
        }

        &__quiet td {
            color: var(--text-secondary);
        }

        @media (max-width: 600px) {
            th,
            td {
                padding: 6px 7px;
            }
        }
    }
}
</style>

<style lang="scss" scoped>
.q-card.player-detail {
    display: flex;
    flex-direction: column;
    width: min(1400px, 96vw);
    max-width: none;
    height: min(880px, 96vh);
    max-height: none;
    overflow: hidden;
    border-radius: var(--radius-lg);
    background: var(--surface-card);
    box-shadow: var(--shadow-3);
    color: var(--text-primary);
    font-variant-numeric: tabular-nums;

    @media (max-width: 860px) {
        width: 100%;
        height: 100%;
        border-radius: 0;
    }

    // A phone has no room for a bar that stays: everything scrolls but the close button.
    @media (max-width: 600px) {
        display: block;
        overflow: auto;
    }
}

.player-detail {
    &__snapshots {
        flex-shrink: 0;
        border-bottom: 1px solid var(--surface-border);
    }

    &__scroll {
        flex: 1;
        overflow: auto;
        overscroll-behavior: contain;
    }

    &__body {
        padding: 12px 20px 24px;
    }

    &__error {
        margin-bottom: 14px;
    }

    &__lone-close {
        align-self: flex-end;
        margin: 8px;
    }

    @media (max-width: 600px) {
        &__scroll {
            overflow: visible;
        }

        &__body {
            padding: 12px 14px 24px;
        }

        &__close {
            position: fixed;
            top: 8px;
            right: 8px;
            z-index: 4;
            background: var(--surface-raised);
        }
    }
}

.verdict {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 14px;
    padding: 10px 20px;
    border-bottom: 1px solid var(--surface-border);
    color: var(--text-secondary);

    b {
        color: var(--text-primary);
        font-size: 1rem;
        font-weight: 650;
    }

    @media (max-width: 600px) {
        padding: 10px 14px;
    }
}

.toolbar {
    position: sticky;
    top: 0;
    z-index: 3;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
    padding: 8px 20px;
    border-bottom: 1px solid var(--surface-border);
    background: var(--surface-card);

    &__first-select {
        margin-left: auto;
    }

    @media (max-width: 860px) {
        &__first-select {
            margin-left: 0;
        }
    }

    @media (max-width: 600px) {
        position: static;
        padding: 8px 14px;

        &__tabs {
            width: 100%;
            flex-wrap: nowrap;

            :deep(button) {
                flex: 1;
                justify-content: center;
                padding: 7px 3px;
                font-size: 0.8rem;
                white-space: nowrap;
            }
        }
    }
}

.scout-columns {
    display: grid;
    grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
    gap: 24px 40px;

    @media (max-width: 860px) {
        grid-template-columns: minmax(0, 1fr);
    }
}
</style>
