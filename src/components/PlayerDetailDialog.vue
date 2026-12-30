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
        <q-card class="player-detail" :aria-label="details.player?.name || 'Player details'">
            <template v-if="details.player?.name">
                <PlayerBar
                    :player="details.player"
                    :club="details.club"
                    :managed-club="details.managedClub?.club"
                    :currency="currencySymbol"
                    :logo-version="logoVersion"
                    :ages="hasYears ? agesIn(details.playerNow.age, years) : []"
                    :is-earlier="!!details.monthShown"
                >
                    <template v-if="!isCardShown" #card>
                        <PlayerCardMenu
                            :panel-props="cardPanelProps"
                            @open-card-generator="showCardGenerator = true"
                            @generate-image="showDynamicImage = true"
                            @logo-change="logoVersion++"
                        />
                    </template>
                    <template #actions>
                        <button type="button" class="detail-button" :aria-pressed="isCompared" @click="toggleComparison">
                            {{ isCompared ? 'In comparison' : 'Add to comparison' }}
                        </button>
                        <q-btn v-close-popup flat round dense icon="close" aria-label="Close" class="player-detail__close" />
                        <LabelledSelect
                            :model-value="details.opponentUid"
                            :options="opponentOptions"
                            label="Compare with"
                            class="player-detail__opponent"
                            @update:model-value="details.selectOpponent"
                        />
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

                <RatingsBar
                    :stars="details.stars"
                    :managed-team-missing="details.managedTeamMissing"
                    :has-years="hasYears"
                    :month-shown="details.monthShown"
                    :season-shown="details.seasonShown"
                >
                    <LabelledSelect
                        v-if="!isWide && canChooseYear"
                        :model-value="year"
                        :options="years"
                        label="Year"
                        @update:model-value="selectYear"
                    />
                    <template v-if="isWide">
                        <button v-if="isOverview && progress" type="button" class="detail-button" @click="activeTab = 'progress'">
                            Progress
                        </button>
                        <LabelledSelect
                            v-if="canChooseYear"
                            :model-value="year"
                            :options="years"
                            label="Year"
                            @update:model-value="selectYear"
                        />
                        <button type="button" class="detail-button" @click="toggleOverview">
                            {{ isOverview ? 'AI scout report' : 'Back to overview' }}
                        </button>
                    </template>
                    <SegmentedControl
                        v-else
                        :model-value="view"
                        :options="tabs"
                        label="View"
                        class="view-tabs"
                        @update:model-value="activeTab = $event"
                    />
                </RatingsBar>

                <div ref="scroller" class="player-detail__body">
                    <div v-if="details.error" role="alert" class="detail-empty player-detail__error">
                        <b>Some details could not be loaded</b>
                        {{ details.error }}
                        <button type="button" class="detail-link" @click="details.loadDetails()">Try again</button>
                    </div>

                    <div v-if="view === 'scoutReport'" class="scout-columns">
                        <ScoutReportTab
                            v-model:position="details.position"
                            :positions="details.positions"
                            :managed-team-missing="details.managedTeamMissing"
                            :player="details.player"
                            :dataset-id="datasetId"
                            :currency-symbol="currencySymbol"
                            @open="openOther"
                        />
                        <SimilarPlayers
                            :details="details"
                            :dataset-id="datasetId"
                            :currency="currencySymbol"
                            @open="openOther"
                        />
                    </div>

                    <ProgressView v-else-if="view === 'progress'" :details="details" :progress="progress" />

                    <!-- Everything at once. The bars take the place of the card, the career and
                         the column of hidden attributes, which moves to that of the career. -->
                    <div
                        v-else-if="isWide"
                        class="overview"
                        :class="{ 'overview--hidden-column': hasHidden && !bars, 'overview--versus': details.opponent }"
                    >
                        <PerformanceView :details="details" :has-years="hasYears" compact>
                            <template v-if="isCardShown" #card>
                                <PlayerCardPanel
                                    v-bind="cardPanelProps"
                                    class="overview__card"
                                    @open-card-generator="showCardGenerator = true"
                                    @generate-image="showDynamicImage = true"
                                    @logo-change="logoVersion++"
                                />
                            </template>
                        </PerformanceView>
                        <AttributesView :details="details" :bars="bars" wide>
                            <CareerTable
                                v-if="!bars"
                                :dataset-id="datasetId"
                                :uid="details.uid"
                                :name="details.player.name"
                                :goalkeeper="details.isGoalkeeper"
                                class="overview__career"
                            />
                            <div v-else-if="hasHidden" class="overview__hidden" :class="{ 'as-of-now': details.monthShown }">
                                <HiddenAttributes name="Personality" :player="details.player" :opponent="details.opponent" />
                                <HiddenAttributes name="Hidden" :player="details.player" :opponent="details.opponent" />
                            </div>
                        </AttributesView>
                        <div v-if="hasHidden && !bars" :class="{ 'as-of-now': details.monthShown }">
                            <HiddenAttributes name="Personality" :player="details.player" :opponent="details.opponent" />
                            <HiddenAttributes name="Hidden" :player="details.player" :opponent="details.opponent" class="overview__next" />
                        </div>
                    </div>

                    <AttributesView v-else-if="view === 'attributes'" :details="details" :bars="bars" :wide="$q.screen.width >= 1000" />
                    <PerformanceView v-else-if="view === 'performance'" :details="details" :has-years="hasYears" />
                    <BackgroundView v-else :details="details" :dataset-id="datasetId" />
                </div>

                <footer v-if="view !== 'scoutReport' && view !== 'progress'" class="detail-footer">
                    <span v-if="details.opponent" class="detail-footer__versus">
                        <i /><b>{{ details.opponent.name }}</b> {{ opponentFacts }}
                    </span>
                    <template v-if="isWide || view !== 'background'">
                        <LabelledSelect v-model="details.group" :options="details.groupOptions" label="Compared with" />
                        <LabelledSelect
                            :model-value="details.divisions"
                            :options="details.divisionOptions"
                            :groups="details.divisionGroups"
                            label="League"
                            :hint="topLeaguesHint"
                            @update:model-value="details.selectDivisions"
                        />
                        <span v-if="details.standingError" role="alert">
                            Could not load how players compare.
                            <button type="button" class="detail-link" @click="details.loadStanding()">Try again</button>
                        </span>
                        <span v-else-if="bars && (isWide || view === 'attributes')" class="detail-footer__key">
                            <i />Typical range
                        </span>
                    </template>
                    <q-toggle
                        v-if="isWide || view === 'attributes'"
                        :model-value="bars"
                        dense
                        left-label
                        label="Comparison bars"
                        class="detail-footer__toggle"
                        @update:model-value="uiStore.setComparisonBars"
                    />
                </footer>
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
        v-if="details.player && showCardGenerator"
        :show="showCardGenerator"
        :player="details.monthShown ? cardPlayer : props.player"
        :dataset-id="datasetId"
        :dynamic-image-url="dynamicImage.imageUrl"
        @generate-image="showDynamicImage = true"
        @close="closeCardGenerator"
    />
    <!-- After the card generator, which it can open from, so that it shows on top. -->
    <DynamicImageDialog
        v-if="details.player && showDynamicImage"
        :show="showDynamicImage"
        :player="details.monthShown ? cardPlayer : details.player"
        :card-props="cardPanelProps.cardProps"
        :state="dynamicImage"
        @close="showDynamicImage = false"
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
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onBeforeUnmount,
  onMounted,
  reactive,
  ref,
  shallowRef,
  watch,
} from 'vue'
import { usePlayerDetails } from '../composables/usePlayerDetails'
import { usePlayerImage } from '../composables/usePlayerImage'
import { usePlayerProgress } from '../composables/usePlayerProgress'
import { usePlayerYear } from '../composables/usePlayerYear'
import SegmentedControl from '../pages/performance/components/SegmentedControl.vue'
import { useComparisonStore } from '../stores/comparisonStore'
import { usePlayerStore } from '../stores/playerStore'
import { useShortlistStore } from '../stores/shortlistStore'
import { useUiStore } from '../stores/uiStore'
import { hasHiddenAttributes } from '../utils/hiddenAttributes'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '../utils/lazyDialog'
import { uidOf, valueText, wageText } from '../utils/playerFacts'
import { roleScore } from '../utils/playerRoles'
import { agesIn } from '../utils/playerYears'
import EmptyState from './layout/EmptyState.vue'
import AttributesView from './player-detail/AttributesView.vue'
import BackgroundView from './player-detail/BackgroundView.vue'
import CareerTable from './player-detail/CareerTable.vue'
import HiddenAttributes from './player-detail/HiddenAttributes.vue'
import LabelledSelect from './player-detail/LabelledSelect.vue'
import PerformanceView from './player-detail/PerformanceView.vue'
import PlayerBar from './player-detail/PlayerBar.vue'
import PlayerCardMenu from './player-detail/PlayerCardMenu.vue'
import PlayerCardPanel from './player-detail/PlayerCardPanel.vue'
import ProgressView from './player-detail/ProgressView.vue'
import RatingsBar from './player-detail/RatingsBar.vue'
import SimilarPlayers from './player-detail/SimilarPlayers.vue'

const ScoutReportTab = defineAsyncComponent(() => import('./ScoutReportTab.vue'))
const CardGeneratorDialog = defineAsyncComponent(() => import('./CardGeneratorDialog.vue'))
const DynamicImageDialog = defineAsyncComponent(() => import('./DynamicImageDialog.vue'))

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
  // What to open on: 'attributes', 'performance', 'progress', 'background' or 'scoutReport'. A wide screen
  // shows the attributes, performance and background together.
  initialTab: { type: String, default: 'attributes' },
  // The position to scout the player in, instead of that of their best role.
  initialScoutPosition: { type: String, default: '' },
  // Given 1 or -1 by the right and left arrow keys, has the caller show the next or previous player of its list.
  openBeside: { type: Function, default: null },
})
defineEmits(['close', 'update:activeSnapshotIndex'])

const TABS = [
  { value: 'attributes', label: 'Attributes' },
  { value: 'performance', label: 'Performance' },
  { value: 'progress', label: 'Progress' },
  { value: 'background', label: 'Background' },
  { value: 'scoutReport', label: 'Scout report' },
]

const $q = useQuasar()
const playerStore = usePlayerStore()
const comparisonStore = useComparisonStore()
const shortlistStore = useShortlistStore()
const uiStore = useUiStore()

// Room for everything at once. Smaller screens have tabs.
const isWide = computed(() => $q.screen.width >= 1280 && $q.screen.height >= 740)
const bars = computed(() => uiStore.showComparisonBars)
const activeTab = ref(props.initialTab)
// The attributes each month. Only players of the club that the user manages in a save have them.
const progress = usePlayerProgress(
  () => (props.show ? props.datasetId : null),
  () => uidOf(props.player)
)
const tabs = computed(() => TABS.filter(({ value }) => value !== 'progress' || progress.value))
const view = computed(() =>
  activeTab.value === 'progress' && !progress.value ? 'attributes' : activeTab.value
)
// Of a wide screen: everything but the views that take its place.
const isOverview = computed(() => view.value !== 'scoutReport' && view.value !== 'progress')
// The scout report is about the player now.
const { years, year, then, selectYear } = usePlayerYear(
  () => (props.show ? props.datasetId : null),
  () => uidOf(props.player),
  progress,
  (failed) =>
    $q.notify({
      type: 'negative',
      message: `Could not load the player of ${failed}`,
      timeout: 2500,
    })
)
// Everything then keeps its place from one year to another: see playerInYear.
const hasYears = computed(() => years.value.length > 1)
const canChooseYear = computed(() => hasYears.value && view.value !== 'scoutReport')
watch(view, (shown) => {
  if (shown === 'scoutReport') selectYear('')
})
const isCardShown = computed(() => isWide.value && !bars.value && isOverview.value)

const showCardGenerator = ref(false)
const showDynamicImage = ref(false)
// Escape reaches both when the image dialog is open over the card generator: close only the top one.
function closeCardGenerator() {
  if (!showDynamicImage.value) showCardGenerator.value = false
}
const dynamicImage = reactive(
  usePlayerImage(
    () => (props.show ? props.datasetId : null),
    () => uidOf(props.player)
  )
)
// Changes when the user corrects the club's logo, to load it again.
const logoVersion = ref(0)

const details = reactive(usePlayerDetails(props, () => then.value))

// Another player opens on the first tab, unless the arrow keys led to them. Another snapshot of the
// same one stays where it was.
let isStepping = false
watch(
  () => uidOf(props.player),
  () => {
    if (!isStepping) activeTab.value = props.initialTab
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
  // The save has the attributes of then because the player was the club's, on loan or not.
  if (details.monthShown) {
    return { ...details.player, club: details.player.parentClub || details.player.club }
  }
  if (!props.player.totsDisplayPosition) return details.player
  const { attributes, numericAttributes } = details.player
  return { ...details.player, ...props.player, attributes, numericAttributes }
})

const cardPanelProps = computed(() => ({
  cardProps: {
    player: cardPlayer.value,
    currencySymbol: props.currencySymbol,
    datasetId: props.datasetId,
    edition: cardPlayer.value.cardEdition,
    positionOverride: cardPlayer.value.totsDisplayPosition,
    showSupportingInfo: false,
    playerFaceUrl: dynamicImage.imageUrl || undefined,
  },
  canGenerateImage: !!props.datasetId,
  club: details.club,
  // The check is of today's club.
  hidesLogoCheck: !!details.monthShown && cardPlayer.value.club !== details.player.club,
  logoVersion: logoVersion.value,
}))

const hasHidden = computed(
  () => uiStore.showHiddenAttributes && hasHiddenAttributes([details.player])
)

function toggleOverview() {
  activeTab.value = isOverview.value ? 'scoutReport' : 'attributes'
}

const opponentFacts = computed(() => {
  const { opponent } = details
  const wage = wageText(opponent, props.currencySymbol)
  return [opponent.age, valueText(opponent, props.currencySymbol), wage !== '–' && `${wage} a week`]
    .filter((text) => text && text !== '–')
    .join(', ')
})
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

async function addToShortlist() {
  const datasetId = props.datasetId || playerStore.currentDatasetId
  if (!datasetId) return
  const { name } = props.player
  // As they are now, also while an earlier year is on show.
  const added = await shortlistStore.addPlayer(datasetId, details.playerNow, props.currencySymbol)
  $q.notify({
    type: added ? 'positive' : 'warning',
    message: added ? `${name} added to Shortlist` : `${name} is already in this Shortlist`,
    position: 'top',
    timeout: 2000,
  })
}

const PLAYER_STEPS = { ArrowRight: 1, ArrowLeft: -1 }
// The years are newest first, as in their menu: up is a year later.
const YEAR_STEPS = { ArrowDown: 1, ArrowUp: -1 }

function stepPlayer(step) {
  isStepping = true
  props.openBeside(step)
  nextTick(() => {
    isStepping = false
  })
}

function stepYear(step) {
  const index = years.value.findIndex(({ value }) => value === year.value)
  const beside = years.value[index + step]
  if (beside) selectYear(beside.value)
}

// These have uses of their own for the keys, or are on top of this dialog.
const KEEPS_KEYS =
  'input, select, textarea, [contenteditable], [role="tab"], .q-menu, .q-dialog:not(.player-dialog)'

// On the window, because the focus is lost when a focused button goes away with its player.
function onKeydown(event) {
  if (!props.show || !props.player) return
  if (showOther.value || showCardGenerator.value || showDynamicImage.value) return
  if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey)
    return
  if (event.target.closest?.(KEEPS_KEYS)) return

  const playerStep = props.openBeside && PLAYER_STEPS[event.key]
  const yearStep = canChooseYear.value && YEAR_STEPS[event.key]
  if (playerStep || yearStep) {
    event.preventDefault()
    // Each step takes requests, so holding the key down does not race through them.
    if (event.repeat) return
    if (playerStep) stepPlayer(playerStep)
    else stepYear(yearStep)
  } else if (event.key.toLowerCase() === 's' && !event.repeat) {
    addToShortlist()
  }
}
onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<style lang="scss">
/* The backdrop is part of q-dialog, out of reach of scoped styles. */
.player-dialog .q-dialog__backdrop {
    background: rgba(0, 0, 0, 0.5);

    .body--dark & {
        background: rgba(0, 0, 0, 0.8);
    }
}

/* Shared by the views of the dialog, and by its card menu, tooltips and career dialog, which are outside it. */
.player-detail,
.career-detail,
.info-tooltip,
.card-menu {
    // The player compared with, and the user's own club.
    --versus: #c2500f;
    --track: rgba(0, 0, 0, 0.16);
    --on-accent: #ffffff;
    --row: 28px;
    --stat-row: 23px;

    .body--dark & {
        --versus: #f08a45;
        --track: rgba(255, 255, 255, 0.2);
        --on-accent: #0b1a33;
    }

    // A laptop's browser window.
    @media (max-height: 960px) {
        --row: 26px;
        --stat-row: 21px;
        --card-width: 155px;
    }

    @media (max-height: 940px) {
        --card-width: 132px;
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

    // What the save only has of today, while an earlier year is on show.
    .as-of-now {
        opacity: 0.5;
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
    width: min(1600px, 97vw);
    max-width: none;
    height: min(980px, 96vh);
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

    // A phone has no room for bars that stay: everything scrolls but the close button.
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

    &__body {
        flex: 1;
        padding: 12px 20px;
        overflow: auto;
        overscroll-behavior: contain;
    }

    &__error {
        margin-bottom: 14px;
    }

    // Its options are other players and ratings in each year, which would change its width.
    @media (min-width: 561px) {
        &__opponent :deep(.labelled-select__input) {
            width: 190px;
        }
    }

    &__lone-close {
        align-self: flex-end;
        margin: 8px;
    }

    @media (max-width: 600px) {
        &__body {
            padding: 12px 14px;
            overflow: visible;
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

.view-tabs {
    @media (max-width: 600px) {
        width: 100%;

        :deep(button) {
            flex: 1;
            justify-content: center;
            padding: 7px 3px;
            font-size: 0.8rem;
            white-space: nowrap;
        }
    }
}

.overview {
    display: grid;
    --stats: 440px;

    grid-template-columns: var(--stats) minmax(0, 1fr);
    gap: 28px;
    min-height: 100%;

    &--hidden-column {
        grid-template-columns: var(--stats) minmax(0, 1fr) 184px;
    }

    // Room for the values of both players.
    &--versus {
        --stats: 478px;
    }

    &__card {
        margin-bottom: 10px;

        // The tools go beside the card to leave more height for the stats.
        @media (max-height: 940px) {
            grid-template-columns: auto minmax(0, 1fr);
            grid-template-rows: auto 1fr;
            justify-items: start;

            :deep(.card-panel__card) {
                grid-row: 1 / 3;
            }

            :deep(.card-panel__tools) {
                flex-direction: column;
                padding-top: 14px;
            }

            :deep(.detail-button) {
                padding: 4px 6px;
                font-size: 0.6875rem;
                line-height: 1.25;
                white-space: normal;
            }

            :deep(.logo-check__row) {
                flex-wrap: wrap;
                gap: 0;
            }
        }
    }

    &__next {
        margin-top: 14px;
    }

    &__career {
        max-height: 270px;
        overflow: auto;
        container-type: inline-size;
        font-size: 0.8125rem;

        :deep(th),
        :deep(td) {
            padding: 4px 7px;
        }

        :deep(.gt-xs) {
            @container (max-width: 460px) {
                display: none;
            }
        }

        @media (max-height: 960px) {
            max-height: 240px;
        }

        @media (max-height: 940px) {
            max-height: 158px;
        }
    }

    // The eight of the personality in two columns, the five hidden ones in a third.
    &__hidden {
        display: grid;
        grid-template-columns: minmax(0, 2.1fr) minmax(0, 1fr);
        gap: 18px;
        font-size: 0.8125rem;

        > :first-child :deep(.hidden-attributes) {
            display: grid;
            grid-template-columns: repeat(2, minmax(0, 1fr));
            gap: 0 18px;
        }
    }
}

.detail-footer {
    display: flex;
    flex-shrink: 0;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 14px;
    padding: 6px 20px;
    border-top: 1px solid var(--surface-border);
    background: var(--surface-raised);
    color: var(--text-secondary);
    font-size: 0.8125rem;

    i {
        display: inline-block;
        margin-right: 6px;
    }

    &__versus {
        b {
            color: var(--versus);
        }

        i {
            width: 11px;
            height: 11px;
            border: 3px solid var(--versus);
            border-radius: 50%;
            vertical-align: -1.5px;
        }
    }

    &__key i {
        width: 24px;
        height: 8px;
        border-radius: 3px;
        background: var(--track);
    }

    &__toggle {
        margin-left: auto;
        color: var(--text-primary);
    }

    @media (max-width: 600px) {
        padding: 8px 14px;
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
