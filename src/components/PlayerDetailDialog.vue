<template>
    <q-dialog
        :model-value="show"
        class="player-dialog"
        backdrop-filter="blur(3px)"
        transition-show="scale"
        transition-hide="scale"
        @hide="$emit('close')"
    >
        <q-card class="player-dialog__card">
            <DialogHeader icon="person" :title="player?.name || 'Player Details'">
                <template #actions>
                    <q-btn
                        v-if="player"
                        dense
                        flat
                        round
                        :icon="isCompared ? 'compare_arrows' : 'add_to_queue'"
                        :color="isCompared ? 'warning' : 'primary'"
                        :aria-label="isCompared ? 'Remove from Comparison' : 'Add to Comparison'"
                        @click="toggleComparison"
                    >
                        <InfoTooltip :text="isCompared ? 'Remove from Comparison' : 'Add to Comparison'" />
                    </q-btn>
                </template>
            </DialogHeader>

            <div class="player-dialog__tabs">
                <q-tabs
                    v-if="snapshotTabs.length > 1"
                    :model-value="activeSnapshotIndex"
                    dense
                    no-caps
                    active-color="primary"
                    indicator-color="primary"
                    align="left"
                    class="q-mb-xs"
                    @update:model-value="$emit('update:activeSnapshotIndex', $event)"
                >
                    <q-tab v-for="({ label }, index) in snapshotTabs" :key="index" :name="index" :label="label" />
                </q-tabs>
                <q-tabs v-model="activeTab" dense inline-label indicator-color="transparent" class="view-tabs">
                    <q-tab name="simple" label="Simple" icon="style" />
                    <q-tab name="advanced" label="Advanced" icon="analytics" />
                    <q-tab name="scoutReport" label="AI Scout Report" icon="travel_explore" />
                </q-tabs>
            </div>

            <q-card-section v-if="player?.name" class="scroll player-dialog__content">
                <q-banner v-if="details.error" rounded class="bg-red-1 text-red-8 q-mb-md">
                    <template #avatar>
                        <q-icon name="error" color="red" />
                    </template>
                    Failed to load detailed attributes: {{ details.error }}
                    <template #action>
                        <q-btn flat color="red" label="Retry" @click="details.loadDetails()" />
                    </template>
                </q-banner>

                <ScoutReportTab
                    v-if="activeTab === 'scoutReport'"
                    :player="player"
                    :dataset-id="datasetId"
                    :currency-symbol="currencySymbol"
                    :initial-position="initialScoutPosition"
                />
                <div v-else class="row q-col-gutter-lg">
                    <div class="col-12 col-md-4">
                        <PlayerSummary
                            v-if="activeTab === 'simple'"
                            :player="player"
                            :card-player="cardPlayer"
                            :club="club"
                            :currency-symbol="currencySymbol"
                            :dataset-id="datasetId"
                            :comparison-group="details.comparisonGroup"
                            :logo-version="logoVersion"
                            @open-card-generator="showCardGenerator = true"
                            @logo-change="logoVersion++"
                        />
                        <PerformancePanel
                            v-else
                            v-model:comparison-group="details.comparisonGroup"
                            :division-filter="details.divisionFilter"
                            :player="player"
                            :is-goalkeeper="isGoalkeeper"
                            :comparison-options="details.comparisonOptions"
                            :percentiles="details.percentiles"
                            :failed="details.percentilesFailed"
                            @update:division-filter="details.selectDivisionFilter"
                            @retry="details.loadPercentiles()"
                        />
                    </div>

                    <div class="col-12 col-md-8">
                        <PlayerProfile
                            v-if="activeTab === 'advanced'"
                            :key="uid"
                            :player="player"
                            :club="club"
                            :is-goalkeeper="isGoalkeeper"
                            :currency-symbol="currencySymbol"
                            :logo-version="logoVersion"
                            class="q-mb-lg"
                        />
                        <div class="row q-col-gutter-lg">
                            <div class="col-12 col-md-8">
                                <div class="row q-col-gutter-lg">
                                    <div v-for="panel in mainPanels" :key="panel.title" class="col-12 col-md-6">
                                        <AttributePanel v-bind="panel" :player="player" :loading="details.isLoading" />
                                    </div>
                                    <CareerSummaryCard
                                        v-if="activeTab === 'simple'"
                                        :dataset-id="datasetId"
                                        :player-uid="uid"
                                        :player-name="player.name"
                                    />
                                </div>
                            </div>
                            <div class="col-12 col-md-4">
                                <div class="row q-col-gutter-md">
                                    <div class="col-12">
                                        <AttributePanel
                                            icon="fitness_center"
                                            title="Physical"
                                            :attributes="PHYSICAL_ATTRIBUTES"
                                            :player="player"
                                            :loading="details.isLoading"
                                        />
                                    </div>
                                    <HiddenAttributesCard :player="player" />
                                    <div v-if="player.roleSpecificOveralls?.length > 0" class="col-12">
                                        <RolesPanel :roles="player.roleSpecificOveralls" />
                                    </div>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </q-card-section>
            <q-card-section v-else>
                <EmptyState
                    icon="person_off"
                    title="Player data not available"
                    description="Unable to load player information."
                />
            </q-card-section>
        </q-card>
    </q-dialog>

    <CardGeneratorDialog
        v-if="player && showCardGenerator"
        :show="showCardGenerator"
        :player="props.player"
        @close="showCardGenerator = false"
    />
</template>

<script setup>
import { useQuasar } from 'quasar'
import { computed, defineAsyncComponent, reactive, ref } from 'vue'
import { usePlayerDetails } from '../composables/usePlayerDetails'
import { useComparisonStore } from '../stores/comparisonStore'
import { usePlayerStore } from '../stores/playerStore'
import {
  GOALKEEPING_ATTRIBUTES,
  MENTAL_ATTRIBUTES,
  PHYSICAL_ATTRIBUTES,
  TECHNICAL_ATTRIBUTES,
} from '../utils/attributeInfo'
import { getPlayablePositions } from '../utils/comparisonGroups'
import CareerSummaryCard from './CareerSummaryCard.vue'
import HiddenAttributesCard from './HiddenAttributesCard.vue'
import DialogHeader from './layout/DialogHeader.vue'
import EmptyState from './layout/EmptyState.vue'
import AttributePanel from './player-detail/AttributePanel.vue'
import InfoTooltip from './player-detail/InfoTooltip.vue'
import PerformancePanel from './player-detail/PerformancePanel.vue'
import PlayerProfile from './player-detail/PlayerProfile.vue'
import PlayerSummary from './player-detail/PlayerSummary.vue'
import RolesPanel from './player-detail/RolesPanel.vue'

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
  // The tab to open on: 'simple', 'advanced' or 'scoutReport'.
  initialTab: { type: String, default: 'simple' },
  // The position to select on the AI Scout Report tab, instead of the player's best.
  initialScoutPosition: { type: String, default: '' },
})
defineEmits(['close', 'update:activeSnapshotIndex'])

const $q = useQuasar()
const playerStore = usePlayerStore()
const comparisonStore = useComparisonStore()

const activeTab = ref(props.initialTab)
const showCardGenerator = ref(false)
// Changes when the user corrects the club's logo, to load it again.
const logoVersion = ref(0)

const details = reactive(usePlayerDetails(props))
const player = computed(() => details.player)
const uid = computed(() => player.value?.uid ?? player.value?.UID)
const club = computed(() => (player.value?.club === '-' ? '' : player.value?.club || ''))
const isGoalkeeper = computed(() => getPlayablePositions(player.value).includes('GK'))

// A team of the season has the player on a special card, with a rating and position of its own.
const cardPlayer = computed(() => {
  if (!props.player.totsDisplayPosition) return player.value
  const { attributes, numericAttributes } = player.value
  return { ...player.value, ...props.player, attributes, numericAttributes }
})

const mainPanels = computed(() => [
  isGoalkeeper.value
    ? { icon: 'sports_soccer', title: 'Goalkeeping', attributes: GOALKEEPING_ATTRIBUTES }
    : { icon: 'build', title: 'Technical', attributes: TECHNICAL_ATTRIBUTES },
  { icon: 'psychology', title: 'Mental', attributes: MENTAL_ATTRIBUTES },
])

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

<style lang="scss" scoped>
.player-dialog__card {
    display: flex;
    flex-direction: column;
    width: 95vw;
    max-width: 1400px;
    max-height: 90vh;
    overflow: hidden;
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-3);
    background: var(--surface-card);
    color: var(--text-primary);

    .body--dark & {
        background: var(--surface-page);
    }
}

.player-dialog__tabs {
    flex-shrink: 0;
    padding: 6px 12px 8px;
    background: var(--surface-raised);
    border-bottom: 1px solid var(--surface-border);
}

.player-dialog__content {
    flex-grow: 1;
    padding: 20px;

    @media (max-width: 480px) {
        padding: 12px;
    }
}

.view-tabs {
    .q-tab {
        flex: 1;
        min-height: 36px;
        margin-right: 4px;
        padding: 0 12px;
        border: 1px solid var(--surface-border);
        border-radius: 18px;
        background: var(--surface-card);
        color: var(--text-secondary);

        &:hover {
            color: var(--text-primary);
        }

        &.q-tab--active {
            border-color: var(--accent);
            background: var(--accent);
            color: var(--text-on-brand);
        }
    }

    @media (max-width: 480px) {
        .q-tab {
            min-height: 28px;
            padding: 0 6px;
        }
    }
}
</style>

<style lang="scss">
/* The backdrop is part of q-dialog, out of reach of the scoped styles. */
.player-dialog .q-dialog__backdrop {
    background: rgba(0, 0, 0, 0.5);

    .body--dark & {
        background: rgba(0, 0, 0, 0.8);
    }
}
</style>
