<template>
    <q-page class="dataset-page full-height">
        <!-- Compact Top Bar with Filters and Actions -->
        <div class="top-bar" v-if="!pageLoading && !pageLoadingError && allPlayersData.length > 0">
            <div class="top-bar-content">
                <!-- Left section: Dataset info and stats -->
                <div class="dataset-info">
                    <div class="dataset-title">
                        <q-icon name="analytics" size="1.2rem" class="q-mr-xs" />
                        FM Data Hub
                    </div>
                    <div class="dataset-stats">
                        <span class="stat-item">{{ formatNumber(allPlayersData.length) }} Players</span>
                        <span class="stat-separator">•</span>
                        <span class="stat-item">{{ formatNumber(uniqueClubs.length) }} Clubs</span>
                        <span class="stat-separator">•</span>
                        <span class="stat-item">{{ formatNumber(uniqueNationalities.length) }} Nations</span>
                    </div>
                    <div class="managed-team-affordance" :title="managedTeam?.division" @click="openManagedTeamDialog">
                        <q-icon name="shield" size="0.9rem" class="q-mr-xs" />
                        <span v-if="managedTeam">Managed: {{ managedTeam.club }}</span>
                        <span v-else>Set managed team</span>
                        <span class="change-link">change</span>
                    </div>
                </div>

                <!-- Center section: Quick Actions -->
                <div class="quick-actions">
                    <q-btn
                        unelevated
                        dense
                        icon="person_search"
                        label="Find a signing"
                        color="primary"
                        @click="showWhoToSign = true"
                        :disable="allPlayersData.length === 0"
                        class="action-btn"
                        size="sm"
                    />
                    <q-btn
                        unelevated
                        dense
                        :icon="managedTeam ? 'find_replace' : 'lock_open'"
                        :label="managedTeam ? 'Improve my squad' : 'Set up squad tools'"
                        color="secondary"
                        outline
                        @click="openUpgradeFinder"
                        :disable="allPlayersData.length === 0"
                        class="action-btn"
                        size="sm"
                    />
                    <q-btn
                        unelevated
                        dense
                        icon="travel_explore"
                        label="Explore players"
                        color="positive"
                        outline
                        @click="explorePlayers"
                        :disable="allPlayersData.length === 0"
                        class="action-btn"
                        size="sm"
                    />
                    <q-btn
                        v-if="!managedTeam"
                        unelevated
                        dense
                        icon="lock"
                        label="Scout Assistant"
                        color="grey-7"
                        @click="openManagedTeamDialog"
                        class="action-btn assistant-locked-btn"
                        size="sm"
                    >
                        <q-tooltip>Set a managed club to unlock squad-aware Scout Assistant</q-tooltip>
                    </q-btn>
                    <q-btn-dropdown unelevated dense icon="more_horiz" label="Actions" outline color="grey-6" class="action-btn" size="sm">
                        <q-list dense>
                            <q-item v-close-popup clickable @click="openWonderkids"><q-item-section avatar><q-icon name="stars" /></q-item-section><q-item-section>Wonderkids</q-item-section></q-item>
                            <q-item v-close-popup clickable @click="openBargainHunter"><q-item-section avatar><q-icon name="local_offer" /></q-item-section><q-item-section>Bargains</q-item-section></q-item>
                            <q-item v-close-popup clickable @click="openFreeAgents"><q-item-section avatar><q-icon name="person_off" /></q-item-section><q-item-section>Free Agents</q-item-section></q-item>
                            <q-item v-close-popup clickable :disable="loading || !filteredPlayers?.length" @click="openExportOptions"><q-item-section avatar><q-icon name="download" /></q-item-section><q-item-section>Export results</q-item-section></q-item>
                        </q-list>
                    </q-btn-dropdown>
                </div>

                <!-- Right section: Share and filters toggle -->
                <div class="top-bar-controls">
                    <q-btn-dropdown flat dense icon="bookmarks" label="Searches" class="save-search-btn" size="sm">
                        <q-list dense>
                            <q-item v-close-popup clickable @click="openSaveSearch"><q-item-section avatar><q-icon name="bookmark_add" /></q-item-section><q-item-section>Save search</q-item-section></q-item>
                            <q-item v-close-popup clickable to="/saved-searches"><q-item-section avatar><q-icon name="bookmarks" /></q-item-section><q-item-section>Saved searches</q-item-section></q-item>
                            <q-item v-close-popup clickable @click="shareCurrentSearch"><q-item-section avatar><q-icon name="link" /></q-item-section><q-item-section>Share search</q-item-section></q-item>
                        </q-list>
                    </q-btn-dropdown>
                    <q-btn
                        v-if="currentDatasetId"
                        flat
                        dense
                        icon="share"
                        @click="shareDataset"
                        class="share-btn"
                        size="sm"
                    >
                        <q-tooltip>Share Dataset</q-tooltip>
                    </q-btn>
                    <q-btn
                        flat
                        dense
                        :icon="showFilters ? 'filter_list_off' : 'filter_list'"
                        label="Filters"
                        @click="showFilters = !showFilters"
                        class="filter-toggle-btn"
                        size="sm"
                    >
                        <q-badge v-if="activeFilterCount" color="primary" class="q-ml-xs" :label="activeFilterCount" />
                    </q-btn>
                </div>
            </div>

            <!-- Collapsible Filters Section -->
            <q-slide-transition>
                <div v-show="showFilters" class="filters-section">
                    <div class="starter-presets" aria-label="Starter presets">
                        <span class="starter-presets__label">Start with:</span>
                        <q-btn flat dense class="preset-btn" :class="{ 'preset-btn--on': playerFilters?.activeStarterPreset === 'first-team-ready' }" label="First-team ready" @click="applyStarterPreset('first-team-ready')" />
                        <q-btn flat dense class="preset-btn" :class="{ 'preset-btn--on': playerFilters?.activeStarterPreset === 'high-potential-wonderkid' }" label="High-potential wonderkid" @click="applyStarterPreset('high-potential-wonderkid')" />
                        <q-btn flat dense class="preset-btn" :class="{ 'preset-btn--on': playerFilters?.activeStarterPreset === 'affordable-target' }" label="Affordable target" @click="applyStarterPreset('affordable-target')" />
                        <q-btn flat dense class="preset-btn" :class="{ 'preset-btn--on': playerFilters?.activeStarterPreset === 'free-agent-depth' }" label="Free-agent depth" @click="applyStarterPreset('free-agent-depth')" />
                    </div>
                    <PlayerFilters
                        ref="playerFilters"
                        @filter-changed="handleFiltersChanged"
                        :all-available-roles="allAvailableRoles"
                        :unique-clubs="uniqueClubs"
                        :unique-nationalities="uniqueNationalities"
                        :unique-divisions="uniqueDivisions"
                        :unique-media-handlings="uniqueMediaHandlings"
                        :unique-personalities="uniquePersonalities"
                        :hidden-attributes-available="hiddenAttributesAvailable"
                        :inf-available="infAvailable"
                        :transfer-value-range="transferValueRangeForFilters"
                        :initial-dataset-range="initialDatasetTransferValueRangeForFilters"
                        :salary-range="salaryRangeForFilters"
                        :currency-symbol="detectedCurrencySymbol"
                        :age-slider-min-default="AGE_SLIDER_MIN_DEFAULT"
                        :age-slider-max-default="AGE_SLIDER_MAX_DEFAULT"
                        :is-loading="loading"
                    />
                </div>
            </q-slide-transition>
        </div>

        <q-banner
            v-if="!managedTeam && (!managedTeamDismissed || managedTeamStale)"
            class="managed-team-banner"
            rounded
            inline-actions
        >
            <template #avatar><q-icon :name="managedTeamStale ? 'warning_amber' : 'shield'" color="secondary" /></template>
            <div class="text-subtitle2">{{ managedTeamStale ? 'Managed club needs updating' : 'Unlock squad-aware tools' }}</div>
            <div class="text-caption">Set your club to compare the squad, improve recruitment, and use Scout Assistant. Player discovery remains available without it.</div>
            <template #action>
                <q-btn flat color="secondary" label="Set managed club" @click="openManagedTeamDialog" />
                <q-btn v-if="!managedTeamStale" flat label="Dismiss" @click="skipManagedTeamDialog" />
            </template>
        </q-banner>

        <!-- Loading State -->
        <div v-if="pageLoading" class="loading-container">
            <q-spinner-dots color="primary" size="3em" />
            <div class="loading-text">Loading dataset...</div>
        </div>

        <!-- Error State -->
        <div v-if="pageLoadingError" class="error-container">
            <EmptyState icon="error" title="Couldn't load dataset" :description="pageLoadingError">
                <template #actions>
                    <q-btn unelevated color="primary" label="Import a save" @click="router.push('/save-import')" />
                </template>
            </EmptyState>
        </div>

        <!-- No Data State -->
        <div v-if="!pageLoading && !pageLoadingError && allPlayersData.length === 0" class="no-data-container">
            <EmptyState
                icon="warning"
                title="No player data found"
                description="No player data found for this dataset."
            >
                <template #actions>
                    <q-btn unelevated color="primary" label="Import a save" @click="router.push('/save-import')" />
                </template>
            </EmptyState>
        </div>

        <!-- Full Screen Player Data Table -->
        <div
            v-if="!pageLoading && !pageLoadingError && allPlayersData.length > 0"
            class="table-container"
        >
            <div class="table-wrapper">
                <PlayerDataTable
                    :players="filteredPlayers"
                    :loading="loading"
                    @player-selected="handlePlayerSelected"
                    @team-selected="handleTeamSelected"
                    :is-goalkeeper-view="isGoalkeeperView"
                    :currency-symbol="detectedCurrencySymbol"
                    :dataset-id="currentDatasetId"
                    :match-filters="currentFilters"
                    class="full-screen-table"
                >
                    <template #title><span class="table-title">Players ({{ filteredPlayers.length.toLocaleString() }})</span></template>
                </PlayerDataTable>
            </div>
        </div>

        <!-- Dialogs -->
        <PlayerDetailDialog
            :player="playerForDetailView"
            :show="showPlayerDetailDialog"
            @close="showPlayerDetailDialog = false"
            :currency-symbol="detectedCurrencySymbol"
            :dataset-id="currentDatasetId"
        />
        <UpgradeFinderDialog
            :show="showUpgradeFinder"
            :players="allPlayersData"
            @close="showUpgradeFinder = false"
            :currency-symbol="detectedCurrencySymbol"
            :dataset-id="currentDatasetId"
        />
        <WonderkidsDialog
            :show="showWonderkids"
            :players="allPlayersData"
            @close="showWonderkids = false"
            :currency-symbol="detectedCurrencySymbol"
            :dataset-id="currentDatasetId"
        />
        <BargainHunterDialog
            :show="showBargainHunter"
            :players="allPlayersData"
            @close="showBargainHunter = false"
            :currency-symbol="detectedCurrencySymbol"
            :dataset-id="currentDatasetId"
        />
        <WhoToSignDialog
            :show="showWhoToSign"
            :teams="uniqueClubs"
            :players="allPlayersData"
            @close="showWhoToSign = false"
            :currency-symbol="detectedCurrencySymbol"
            :dataset-id="currentDatasetId"
        />
        <ManagedTeamDialog
            :show="showManagedTeamDialog"
            :dataset-id="currentDatasetId"
            :clubs="uniqueClubs"
            :players="allPlayersData"
            :initial-club="managedTeam ? managedTeam.club : ''"
            :initial-division="managedTeam ? managedTeam.division : ''"
            @close="showManagedTeamDialog = false"
            @skip="skipManagedTeamDialog"
            @saved="onManagedTeamSaved"
        />
        <FreeAgentsDialog
            :show="showFreeAgents"
            :players="allPlayersData"
            @close="showFreeAgents = false"
            :currency-symbol="detectedCurrencySymbol"
            :dataset-id="currentDatasetId"
        />
        <ExportOptionsDialog
            :show="showExportOptions"
            :player-count="filteredPlayers ? filteredPlayers.length : 0"
            @close="showExportOptions = false"
            @export="handleExportWithOptions"
        />
        <PlayerComparisonDialog
            :show="showComparisonDialog"
            :players="currentDatasetId ? comparisonStore.getPlayersForDataset(currentDatasetId) : []"
            @close="showComparisonDialog = false"
            @remove-player="(p) => comparisonStore.removeFromComparison(currentDatasetId, p)"
        />

        <q-dialog v-model="showSaveSearchDialog">
            <q-card style="min-width: 340px">
                <q-card-section><div class="text-h6">Save this search</div></q-card-section>
                <q-card-section class="q-pt-none">
                    <q-input v-model="saveSearchName" outlined autofocus label="Search name" @keyup.enter="saveCurrentSearch" />
                </q-card-section>
                <q-card-actions align="right">
                    <q-btn flat label="Cancel" v-close-popup />
                    <q-btn unelevated color="primary" label="Save" :disable="!saveSearchName.trim()" @click="saveCurrentSearch" />
                </q-card-actions>
            </q-card>
        </q-dialog>
        <PlayerComparisonTray
            v-if="currentDatasetId"
            :players="comparisonStore.getPlayersForDataset(currentDatasetId)"
            @remove-player="(p) => comparisonStore.removeFromComparison(currentDatasetId, p)"
            @clear="comparisonStore.clearComparison(currentDatasetId)"
            @open="showComparisonDialog = true"
        />
    </q-page>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BargainHunterDialog from '../components/BargainHunterDialog.vue'
import ExportOptionsDialog from '../components/ExportOptionsDialog.vue'
import FreeAgentsDialog from '../components/FreeAgentsDialog.vue'
import PlayerFilters from '../components/filters/PlayerFilters.vue'
import EmptyState from '../components/layout/EmptyState.vue'
import ManagedTeamDialog from '../components/ManagedTeamDialog.vue'
import PlayerComparisonDialog from '../components/PlayerComparisonDialog.vue'
import PlayerComparisonTray from '../components/PlayerComparisonTray.vue'
import PlayerDataTable from '../components/PlayerDataTable.vue'
import UpgradeFinderDialog from '../components/UpgradeFinderDialog.vue'
import WhoToSignDialog from '../components/WhoToSignDialog.vue'
import WonderkidsDialog from '../components/WonderkidsDialog.vue'
import { useAnalytics } from '../composables/useAnalytics'
import { useComparisonStore } from '../stores/comparisonStore'
import { usePlayerStore } from '../stores/playerStore'
import { useSavedSearchStore } from '../stores/savedSearchStore'
import { useUiStore } from '../stores/uiStore'
import { useWishlistStore } from '../stores/wishlistStore'
import { exportPlayersToCSV } from '../utils/csvExport'
import { defaultHiddenFilters, hasHiddenAttributes } from '../utils/hiddenAttributes.js'
import { infFlagsAvailable } from '../utils/infFlags.js'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '../utils/lazyDialog'
import {
  attributeFilterKey,
  createOverallView,
  createPlayerFilter,
  FM_ATTRIBUTE_KEYS,
} from '../utils/playerFilter.js'
import { decodeSearchRecipe, encodeSearchRecipe } from '../utils/savedSearch'

export default {
  name: 'DatasetPage',
  components: {
    EmptyState,
    PlayerDataTable,
    PlayerDetailDialog,
    PlayerFilters,
    UpgradeFinderDialog,
    WonderkidsDialog,
    BargainHunterDialog,
    WhoToSignDialog,
    ManagedTeamDialog,
    FreeAgentsDialog,
    ExportOptionsDialog,
    PlayerComparisonTray,
    PlayerComparisonDialog,
  },
  setup() {
    const quasarInstance = useQuasar()
    const router = useRouter()
    const route = useRoute()
    const playerStore = usePlayerStore()
    const wishlistStore = useWishlistStore()
    const savedSearchStore = useSavedSearchStore()
    const comparisonStore = useComparisonStore()
    const uiStore = useUiStore()
    const analytics = useAnalytics()

    const pageLoading = ref(true)
    const pageLoadingError = ref('')
    const playerForDetailView = ref(null)
    const showPlayerDetailDialog = ref(false)
    const showUpgradeFinder = ref(false)
    const showWonderkids = ref(false)
    const showBargainHunter = ref(false)
    const showWhoToSign = ref(false)
    const showManagedTeamDialog = ref(false)
    const managedTeam = ref(null) // { club, division } | null
    const managedTeamDismissed = ref(false)
    const managedTeamStale = ref(false)
    const showSaveSearchDialog = ref(false)
    const saveSearchName = ref('')

    function managedTeamSkipKey(datasetId) {
      return `scoutReport:managedTeamSkipped:${datasetId}`
    }

    async function checkManagedTeam(datasetId) {
      if (!datasetId) return
      try {
        const res = await fetch(`/api/managed-team/${datasetId}`)
        if (res.ok) {
          const savedTeam = await res.json()
          if (uniqueClubs.value.includes(savedTeam?.club)) {
            managedTeam.value = savedTeam
            managedTeamStale.value = false
          } else {
            managedTeam.value = null
            managedTeamStale.value = true
          }
          showManagedTeamDialog.value = false
          managedTeamDismissed.value = false
          return
        }
      } catch (e) {
        console.error('[DatasetPage] failed to check managed team', e)
      }
      managedTeam.value = null
      managedTeamStale.value = false
      managedTeamDismissed.value = localStorage.getItem(managedTeamSkipKey(datasetId)) === '1'
      showManagedTeamDialog.value = false
    }

    function openManagedTeamDialog() {
      showManagedTeamDialog.value = true
    }

    function skipManagedTeamDialog() {
      showManagedTeamDialog.value = false
      managedTeamDismissed.value = true
      if (currentDatasetId.value) {
        localStorage.setItem(managedTeamSkipKey(currentDatasetId.value), '1')
      }
    }

    function onManagedTeamSaved(team) {
      managedTeam.value = team
      managedTeamStale.value = false
      managedTeamDismissed.value = false
      showManagedTeamDialog.value = false
      if (currentDatasetId.value) {
        localStorage.removeItem(managedTeamSkipKey(currentDatasetId.value))
      }
    }

    const showFreeAgents = ref(false)
    const showExportOptions = ref(false)
    const showComparisonDialog = ref(false)
    const playerFilters = ref(null)

    const currentFilters = ref({
      name: '',
      position: '',
      role: '',
      club: '',
      nationality: [],
      mediaHandling: [],
      personality: [],
      ageRange: {
        min: playerStore.AGE_SLIDER_MIN_DEFAULT,
        max: playerStore.AGE_SLIDER_MAX_DEFAULT,
      },
      transferValueRangeLocal: {
        min: 0,
        max: 100000000,
      },
      maxSalary: 1000000, // Default to 1M, will be updated by watch function
      minOverall: 0,
      minCA: 0,
      minPAC: 0,
      minSHO: 0,
      minPAS: 0,
      minDRI: 0,
      minDEF: 0,
      minPHY: 0,
      minGK: 0,
      minDIV: 0,
      minHAN: 0,
      minREF: 0,
      minKIC: 0,
      minSPD: 0,
      minPOS: 0,
      minMBR: 0,
      continentNationalities: [],
    })

    for (const attrKey of FM_ATTRIBUTE_KEYS) {
      currentFilters.value[attributeFilterKey(attrKey)] = 0
    }
    Object.assign(currentFilters.value, defaultHiddenFilters())

    // Seeds the free-text search from ?search= whenever it changes (ticket 04,
    // .scratch/llm-refinements/issues/04-chat-query-rewrite-and-navigation.md) — the
    // chat widget's navigate_to_page tool sets this. Watched reactively, not just on
    // mount, since Vue Router doesn't remount this component for a query-only change
    // on the same route, so a second chat message while already here still updates
    // the table. The param stays in the URL (shareable/bookmarkable), not stripped
    // after being consumed.
    watch(
      () => route.query.search,
      (search) => {
        if (typeof search === 'string' && search) {
          currentFilters.value.name = search
        }
      },
      { immediate: true }
    )

    // Computed properties from store
    const allPlayersData = computed(() => playerStore.allPlayers)
    // Removed normalization/calibration; use raw FIFA-based overall from weights
    const detectedCurrencySymbol = computed(() => playerStore.detectedCurrencySymbol)
    const currentDatasetId = computed(() => playerStore.currentDatasetId)
    const loading = computed(() => playerStore.loading)
    const uniqueClubs = computed(() => playerStore.uniqueClubs)
    const uniqueNationalities = computed(() => playerStore.uniqueNationalities)
    const uniqueDivisions = computed(() => {
      return playerStore.uniqueDivisions || []
    })
    const uniqueMediaHandlings = computed(() => playerStore.uniqueMediaHandlings)
    const uniquePersonalities = computed(() => playerStore.uniquePersonalities)

    const transferValueRangeForFilters = computed(() => {
      const range = playerStore.currentDatasetTransferValueRange || {
        min: 0,
        max: 100000000,
      }
      return range
    })
    const initialDatasetTransferValueRangeForFilters = computed(() => {
      const range = playerStore.initialDatasetTransferValueRange || {
        min: 0,
        max: 100000000,
      }
      return range
    })
    const salaryRangeForFilters = computed(() => {
      const range = playerStore.salaryRange || { min: 0, max: 1000000 }
      // Debug logging
      if (range.max === 10000) {
        console.log(
          'Salary range debug:',
          range,
          'playerStore.salaryRange:',
          playerStore.salaryRange
        )
      }
      return range
    })

    const allAvailableRoles = computed(() => playerStore.allAvailableRoles)
    const AGE_SLIDER_MIN_DEFAULT = computed(() => playerStore.AGE_SLIDER_MIN_DEFAULT)
    const AGE_SLIDER_MAX_DEFAULT = computed(() => playerStore.AGE_SLIDER_MAX_DEFAULT)

    // Filter players based on current filters
    // Hidden attributes (save imports): the UI exists only with the Settings toggle on and
    // a Dataset that carries them; otherwise their filters are inactive.
    const hiddenAttributesAvailable = computed(
      () => uiStore.showHiddenAttributes && hasHiddenAttributes(allPlayersData.value)
    )

    const infAvailable = computed(() => infFlagsAvailable(allPlayersData.value))

    // The managed club's own players live on the My Team page, so the players table leaves them out.
    const browsablePlayers = computed(() => {
      const players = allPlayersData.value || []
      const team = managedTeam.value
      if (!team?.club) return players
      return players.filter(
        (player) =>
          !(player.club === team.club && (!team.division || player.division === team.division))
      )
    })
    const matchingPlayers = computed(() =>
      browsablePlayers.value.filter(
        createPlayerFilter(currentFilters.value, {
          infAvailable: infAvailable.value,
          hiddenAttributesAvailable: hiddenAttributesAvailable.value,
        })
      )
    )
    const applyOverallView = createOverallView()
    const filteredPlayers = computed(() =>
      applyOverallView(matchingPlayers.value, {
        role: currentFilters.value.role,
        useStatSummary: uiStore.useStatSummaryForOverall,
      })
    )

    const isGoalkeeperView = computed(() => {
      // First check explicit position or role filters
      if (
        currentFilters.value.position?.includes('GK') ||
        currentFilters.value.role?.includes('Goalkeeper')
      ) {
        return true
      }

      // If we have filtered players, check if majority are goalkeepers
      if (filteredPlayers.value && filteredPlayers.value.length > 0) {
        const goalkeeperCount = filteredPlayers.value.filter((player) => {
          const playerPositions = player.short_positions || player.shortPositions || []
          const isGK =
            player.position?.includes('GK') ||
            playerPositions.includes('GK') ||
            player.position_groups?.includes('Goalkeepers')
          return isGK
        }).length

        // Show goalkeeper view if more than 50% of filtered players are goalkeepers
        // and we have at least one goalkeeper
        return goalkeeperCount > 0 && goalkeeperCount > filteredPlayers.value.length / 2
      }

      return false
    })

    const fetchDataset = async (datasetId, signal = null) => {
      pageLoading.value = true
      pageLoadingError.value = ''
      try {
        // Check if we already have data for this dataset in the store
        const hasExistingData =
          playerStore.allPlayers.length > 0 && playerStore.currentDatasetId === datasetId

        if (hasExistingData) {
          console.log('Using existing data from store for dataset:', datasetId)
          // Data is already available, just ensure roles are loaded
          if (playerStore.allAvailableRoles.length === 0) {
            await playerStore.fetchAllAvailableRoles()
          }
        } else {
          // Fetch data from API
          await playerStore.fetchPlayersByDatasetId(
            datasetId,
            null,
            null,
            null,
            null,
            null,
            'all',
            null,
            'all',
            { signal }
          )
          if (signal?.aborted || route.params.datasetId !== datasetId) return

          // Add logging to see what data was received
          console.log('=== DATASET LOADED DEBUG ===')
          console.log('Dataset ID:', datasetId)
          console.log('Total players loaded:', playerStore.allPlayers.length)
          console.log('Current dataset ID in store:', playerStore.currentDatasetId)

          // Log details of first few players to see their data structure
          const samplePlayers = playerStore.allPlayers.slice(0, 3)
          samplePlayers.forEach((player, index) => {
            console.log(`--- Sample Player ${index + 1}: ${player.name} ---`)
            console.log('Player UID:', player.uid || player.UID)
            console.log('Player Position:', player.position || player.Position)
            console.log('Player ShortPositions:', player.shortPositions || player.ShortPositions)
            console.log('Player roleSpecificOveralls:', player.roleSpecificOveralls)
            console.log('Player roleSpecificOveralls type:', typeof player.roleSpecificOveralls)
            console.log(
              'Player roleSpecificOveralls length:',
              Array.isArray(player.roleSpecificOveralls)
                ? player.roleSpecificOveralls.length
                : 'N/A'
            )
            console.log(
              'Player NumericAttributes:',
              player.numericAttributes || player.NumericAttributes
            )
            console.log(
              'Player PerformanceStatsNumeric:',
              player.performanceStatsNumeric || player.PerformanceStatsNumeric
            )
            console.log('Player Overall:', player.overall || player.Overall)
            console.log('Player Attributes:', player.attributes || player.Attributes)
            console.log('--- End Sample Player ---')
          })
          console.log('=== END DATASET LOADED DEBUG ===')

          await playerStore.fetchAllAvailableRoles()
        }

        if (signal?.aborted || route.params.datasetId !== datasetId) return
        await wishlistStore.initializeWishlistForDataset(datasetId)
        if (signal?.aborted) return

        const initTvRange = playerStore.initialDatasetTransferValueRange
        const initSalaryRange = playerStore.salaryRange

        currentFilters.value.transferValueRangeLocal = {
          min: initTvRange && initTvRange.min !== undefined ? initTvRange.min : 0,
          max: initTvRange && initTvRange.max !== undefined ? initTvRange.max : 100000000,
          userSet: false,
        }
        currentFilters.value.maxSalary =
          initSalaryRange && initSalaryRange.max !== undefined ? initSalaryRange.max : 1000000
      } catch (err) {
        if (signal?.aborted || route.params.datasetId !== datasetId) return
        pageLoadingError.value = `Failed to load dataset: ${err.message || 'Unknown server error'}.`
      } finally {
        if (!signal?.aborted && route.params.datasetId === datasetId) pageLoading.value = false
      }
    }

    onMounted(async () => {
      await savedSearchStore.load().catch(() => {})
      const datasetIdFromRoute = route.params.datasetId
      if (datasetIdFromRoute) {
        // Check if we have cached data for this dataset
        const hasCachedData =
          playerStore.allPlayers.length > 0 && playerStore.currentDatasetId === datasetIdFromRoute

        if (hasCachedData) {
          console.log('Using cached data for dataset:', datasetIdFromRoute)
          console.log('=== CACHED DATA DEBUG ===')
          console.log('Total cached players:', playerStore.allPlayers.length)
          console.log('Current dataset ID in store:', playerStore.currentDatasetId)

          // Log details of first few cached players to see their data structure
          const sampleCachedPlayers = playerStore.allPlayers.slice(0, 3)
          sampleCachedPlayers.forEach((player, index) => {
            console.log(`--- Cached Player ${index + 1}: ${player.name} ---`)
            console.log('Player UID:', player.uid || player.UID)
            console.log('Player Position:', player.position || player.Position)
            console.log('Player ShortPositions:', player.shortPositions || player.ShortPositions)
            console.log('Player roleSpecificOveralls:', player.roleSpecificOveralls)
            console.log('Player roleSpecificOveralls type:', typeof player.roleSpecificOveralls)
            console.log(
              'Player roleSpecificOveralls length:',
              Array.isArray(player.roleSpecificOveralls)
                ? player.roleSpecificOveralls.length
                : 'N/A'
            )
            console.log(
              'Player NumericAttributes:',
              player.numericAttributes || player.NumericAttributes
            )
            console.log(
              'Player PerformanceStatsNumeric:',
              player.performanceStatsNumeric || player.PerformanceStatsNumeric
            )
            console.log('Player Overall:', player.overall || player.Overall)
            console.log('Player Attributes:', player.attributes || player.Attributes)
            console.log('--- End Cached Player ---')
          })
          console.log('=== END CACHED DATA DEBUG ===')

          pageLoading.value = false // Don't show loading if we have cached data
        }

        await fetchDataset(datasetIdFromRoute)
        await checkManagedTeam(datasetIdFromRoute)
        await nextTick()
        const savedSearchId = route.query.savedSearchId
        const savedSearch =
          typeof savedSearchId === 'string' ? savedSearchStore.getById(savedSearchId) : null
        if (savedSearch) playerFilters.value?.setFilters(savedSearch.filters)
        const recipe =
          typeof route.query.recipe === 'string' ? decodeSearchRecipe(route.query.recipe) : null
        if (recipe) playerFilters.value?.setFilters(recipe)
      } else {
        pageLoadingError.value = 'No dataset ID provided in URL.'
        pageLoading.value = false
      }
    })

    const shareDataset = async () => {
      if (!currentDatasetId.value) return
      const shareUrl = `${window.location.origin}/dataset/${currentDatasetId.value}`
      try {
        await navigator.clipboard.writeText(shareUrl)
        quasarInstance.notify({
          message: 'Dataset link copied to clipboard!',
          color: 'positive',
          icon: 'check_circle',
          position: 'top',
          timeout: 2000,
        })
      } catch (_err) {
        const textArea = document.createElement('textarea')
        textArea.value = shareUrl
        document.body.appendChild(textArea)
        textArea.select()
        document.execCommand('copy')
        document.body.removeChild(textArea)
        quasarInstance.notify({
          message: 'Dataset link copied to clipboard!',
          color: 'positive',
          icon: 'check_circle',
          position: 'top',
          timeout: 2000,
        })
      }

      // Track the share event using our analytics service
      analytics.shareDataset(currentDatasetId.value)
    }

    const openSaveSearch = () => {
      saveSearchName.value = ''
      showSaveSearchDialog.value = true
    }

    const saveCurrentSearch = async () => {
      if (!saveSearchName.value.trim()) return
      await savedSearchStore.create(saveSearchName.value, activeFilters.value)
      showSaveSearchDialog.value = false
      quasarInstance.notify({ type: 'positive', message: 'Search saved', position: 'top' })
    }

    const shareCurrentSearch = async () => {
      const url = `${window.location.origin}/saved-searches?recipe=${encodeSearchRecipe(activeFilters.value)}`
      await navigator.clipboard.writeText(url)
      quasarInstance.notify({ type: 'positive', message: 'Search recipe copied', position: 'top' })
    }

    const handlePlayerSelected = (player) => {
      playerForDetailView.value = player
      showPlayerDetailDialog.value = true

      // Track player detail view
      analytics.viewPlayerDetails(player.id || player.name, player.name)
    }

    const handleTeamSelected = (teamName) => {
      if (currentDatasetId.value) {
        const url = router.resolve({
          path: '/team-view',
          query: {
            datasetId: currentDatasetId.value,
            team: teamName,
          },
        }).href
        const newWindow = window.open(url, '_blank')
        if (!newWindow) {
        } else {
          // Track team navigation
          analytics.navigateToTeamView(teamName, currentDatasetId.value)
        }
      } else {
      }
    }

    const handleFiltersChanged = (filtersFromChild) => {
      const newTransferRange = filtersFromChild.transferValueRangeLocal
      const oldTransferRange = currentFilters.value.transferValueRangeLocal

      // Track filter usage for analytics
      for (const filterKey of Object.keys(filtersFromChild)) {
        const newValue = filtersFromChild[filterKey]
        const oldValue = currentFilters.value[filterKey]

        // Only track if the value actually changed
        if (JSON.stringify(newValue) !== JSON.stringify(oldValue)) {
          // Track filter changes for analytics
          if (analytics && typeof analytics.trackEvent === 'function') {
            analytics.trackEvent('filter_changed', {
              filter_name: filterKey,
              new_value: typeof newValue === 'object' ? JSON.stringify(newValue) : newValue,
              old_value: typeof oldValue === 'object' ? JSON.stringify(oldValue) : oldValue,
            })
          }
        }
      }

      currentFilters.value = {
        ...currentFilters.value,
        ...filtersFromChild,
      }

      if (
        newTransferRange &&
        oldTransferRange &&
        (newTransferRange.min !== oldTransferRange.min ||
          newTransferRange.max !== oldTransferRange.max)
      ) {
        currentFilters.value.transferValueRangeLocal.userSet = Boolean(newTransferRange.userSet)
      }
    }

    const openUpgradeFinder = () => {
      if (!managedTeam.value) {
        openManagedTeamDialog()
        return
      }
      showUpgradeFinder.value = true
      analytics.trackButtonClick('Upgrade Finder', { feature_type: 'quick_action' })
    }

    const openWonderkids = () => {
      showWonderkids.value = true
      analytics.trackButtonClick('Find Wonderkids', { feature_type: 'quick_action' })
    }

    const openBargainHunter = () => {
      showBargainHunter.value = true
      analytics.trackButtonClick('Bargain Hunter', { feature_type: 'quick_action' })
    }

    const openFreeAgents = () => {
      showFreeAgents.value = true
      analytics.trackButtonClick('Free Agents', { feature_type: 'quick_action' })
    }

    const openExportOptions = () => {
      showExportOptions.value = true
      analytics.trackButtonClick('Export Options', { feature_type: 'export' })
    }

    const explorePlayers = async () => {
      showFilters.value = true
      await nextTick()
      playerFilters.value?.clearAllFilters()
      analytics.trackButtonClick('Explore Players', { feature_type: 'primary_action' })
    }

    const applyStarterPreset = async (presetKey) => {
      showFilters.value = true
      await nextTick()
      playerFilters.value?.applyStarterPreset(presetKey)
      analytics.trackButtonClick(`Starter preset: ${presetKey}`, { feature_type: 'starter_preset' })
    }

    const handleExportWithOptions = async (exportOptions) => {
      try {
        if (!currentDatasetId.value) {
          quasarInstance.notify({
            type: 'negative',
            message: 'No dataset available for export',
            position: 'top',
          })
          return
        }

        // Export with options
        await exportPlayersToCSV(currentDatasetId.value, exportOptions.format)

        // Show success message
        quasarInstance.notify({
          type: 'positive',
          message: `Successfully exported dataset as ${exportOptions.format.toUpperCase()}`,
          position: 'top',
          actions: [
            {
              label: 'Dismiss',
              color: 'white',
            },
          ],
        })

        // Track export event
        analytics.downloadData('dataset', exportOptions.format)
        analytics.trackButtonClick(`Export ${exportOptions.format.toUpperCase()}`, {
          feature_type: 'export',
          dataset_id: currentDatasetId.value,
          preset: exportOptions.preset,
        })

        // Close the dialog
        showExportOptions.value = false
      } catch (error) {
        quasarInstance.notify({
          type: 'negative',
          message: `Export failed: ${error.message}`,
          position: 'top',
        })
      }
    }

    const showFilters = ref(false)
    // What the user has set, without the defaults that mirror this Dataset: the largest salary
    // of one save would filter players out of another that opens the same search.
    const activeFilters = computed(() =>
      Object.fromEntries(
        Object.entries(currentFilters.value || {}).filter(([key, value]) => {
          if (key === 'ageRange')
            return (
              value?.min > AGE_SLIDER_MIN_DEFAULT.value || value?.max < AGE_SLIDER_MAX_DEFAULT.value
            )
          if (key === 'transferValueRangeLocal') return Boolean(value?.userSet)
          if (key === 'maxSalary') return value > 0 && value < salaryRangeForFilters.value.max
          if (Array.isArray(value)) return value.length > 0
          // Hidden-attribute maximums are off at 20; Inf toggles are off when false.
          if (key.startsWith('maxHidden')) return value < 20
          if (value === false) return false
          return (
            value !== null && value !== undefined && value !== '' && value !== 0 && value !== 'all'
          )
        })
      )
    )
    const activeFilterCount = computed(() => Object.keys(activeFilters.value).length)

    let datasetFetchController = null
    onUnmounted(() => datasetFetchController?.abort())

    watch(
      () => route.params.datasetId,
      async (newId, oldId) => {
        if (!newId || newId === oldId) return
        datasetFetchController?.abort()
        datasetFetchController = new AbortController()
        await fetchDataset(newId, datasetFetchController.signal)
        if (!datasetFetchController.signal.aborted && route.params.datasetId === newId)
          await checkManagedTeam(newId)
      }
    )

    watch(
      () => playerStore.initialDatasetTransferValueRange,
      (newRange) => {
        if (newRange && !currentFilters.value.transferValueRangeLocal.userSet) {
          // Check userSet flag
          currentFilters.value.transferValueRangeLocal = {
            min: newRange.min !== undefined ? newRange.min : 0,
            max: newRange.max !== undefined ? newRange.max : 100000000,
            userSet: false, // Keep userSet as false when programmatically updating
          }
        }
      },
      { immediate: true, deep: true }
    )

    watch(
      () => playerStore.salaryRange,
      (newRange) => {
        const currentMaxSalary = currentFilters.value.maxSalary
        const storeMaxSalary = playerStore.salaryRange?.max

        // Only update if maxSalary hasn't been manually set by user OR is still at its initial large default OR matches the current store max
        if (
          newRange &&
          (currentMaxSalary === 1000000 ||
            currentMaxSalary === null ||
            currentMaxSalary === storeMaxSalary ||
            currentMaxSalary === 0)
        ) {
          if (newRange.max !== undefined && newRange.max > 0) {
            currentFilters.value.maxSalary = newRange.max
          } else {
            currentFilters.value.maxSalary = 1000000
          }
        }
      },
      { immediate: true, deep: true }
    )

    const formatNumber = (num) => {
      if (num >= 1000000) {
        return `${(num / 1000000).toFixed(1).replace(/\.0$/, '')}M`
      }
      if (num >= 1000) {
        return `${(num / 1000).toFixed(1).replace(/\.0$/, '')}K`
      }
      return num?.toString() || '0'
    }

    return {
      hiddenAttributesAvailable,
      infAvailable,
      pageLoading,
      pageLoadingError,
      allPlayersData,
      detectedCurrencySymbol,
      currentDatasetId,
      loading,
      uniqueClubs,
      uniqueNationalities,
      uniqueDivisions,
      uniqueMediaHandlings,
      uniquePersonalities,
      transferValueRangeForFilters,
      initialDatasetTransferValueRangeForFilters,
      salaryRangeForFilters,
      allAvailableRoles,
      AGE_SLIDER_MIN_DEFAULT,
      AGE_SLIDER_MAX_DEFAULT,
      isGoalkeeperView,
      filteredPlayers,
      playerFilters,
      playerForDetailView,
      showPlayerDetailDialog,
      showUpgradeFinder,
      showWonderkids,
      showBargainHunter,
      showWhoToSign,
      showManagedTeamDialog,
      managedTeam,
      managedTeamDismissed,
      managedTeamStale,
      openManagedTeamDialog,
      skipManagedTeamDialog,
      onManagedTeamSaved,
      showFreeAgents,
      showExportOptions,
      showComparisonDialog,
      showSaveSearchDialog,
      saveSearchName,
      comparisonStore,
      shareDataset,
      openSaveSearch,
      saveCurrentSearch,
      shareCurrentSearch,
      handlePlayerSelected,
      handleTeamSelected,
      handleFiltersChanged,
      quasarInstance,
      router,
      currentFilters,
      formatNumber,
      openUpgradeFinder,
      openWonderkids,
      openBargainHunter,
      openFreeAgents,
      openExportOptions,
      explorePlayers,
      applyStarterPreset,
      activeFilterCount,
      handleExportWithOptions,
      showFilters,
    }
  },
}
</script>

<style lang="scss" scoped>
.dataset-page {
    height: calc(100vh - 60px) !important;
    min-height: 0 !important;
    display: flex;
    flex-direction: column;
    overflow: hidden;
}

// Top Bar Styles
.top-bar {
    background: var(--surface-card);
    border-bottom: 1px solid var(--surface-border);
    z-index: 10;
    flex-shrink: 0;
}

.top-bar-content {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    padding: 0.5rem 1rem;
    gap: 0.5rem 1rem;
}

.managed-team-banner {
    margin: 0.75rem 1.5rem;
    background: var(--accent-soft);
    border: 1px solid var(--accent-soft-strong);
}

.dataset-info {
    flex: 1 0 auto;
    white-space: nowrap;
    
    .dataset-title {
        font-size: 1.1rem;
        font-weight: 600;
        color: var(--accent);
        display: flex;
        align-items: center;
        line-height: 1.3;
    }

    .dataset-stats {
        font-size: 0.8rem;
        color: var(--text-secondary);
        display: flex;
        align-items: center;
        gap: 0.5rem;

        .stat-item {
            font-weight: 500;
        }

        .stat-separator {
            opacity: 0.5;
        }
    }

    .managed-team-affordance {
        font-size: 0.75rem;
        color: var(--text-secondary);
        display: flex;
        align-items: center;
        gap: 0.35rem;
        margin-top: 0;
        cursor: pointer;
        width: fit-content;

        .change-link {
            text-decoration: underline;
            opacity: 0.7;
        }

        &:hover .change-link {
            opacity: 1;
        }
    }
}

.quick-actions {
    display: flex;
    gap: var(--density-gap);

    .action-btn {
        border-radius: 8px;
        padding: 0 12px;
        height: 32px;
        font-size: 0.8rem;
        font-weight: 500;
        
        @media (max-width: 768px) {
            padding: 0 8px;
            font-size: 0.75rem;
            
            .q-icon {
                font-size: 1rem;
            }
        }
    }
    
    @media (max-width: 1024px) {
        .action-btn .q-btn__content span:not(.q-icon) {
            display: none;
        }
    }
}

.assistant-locked-btn {
    opacity: 0.86;
}

.top-bar-controls {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    
    .share-btn,
    .filter-toggle-btn {
        border-radius: 8px;
        min-width: 36px;
        height: 36px;
    }
}

// Quasar's small buttons use 10px text, which is hard to read on a large monitor.
@media (min-width: 1920px) {
    .quick-actions .action-btn,
    .top-bar-controls .q-btn {
        font-size: 12px !important;
    }
}

.filters-section {
    border-top: 1px solid var(--surface-border);
    padding: 0.5rem 1rem;
    background: var(--surface-raised);
}

.starter-presets {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.3rem 0.5rem;
    margin-bottom: 0.25rem;
}

.starter-presets__label {
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-weight: 600;
}

// Loading, Error, and No Data States
.loading-container,
.error-container,
.no-data-container {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 2rem;
}

.loading-text {
    margin-top: 1rem;
    color: var(--text-secondary);
    font-size: 0.9rem;
}

// Table Container Styles
.table-container {
    flex: 1;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    margin: 0.5rem 1rem 0.75rem;
}

.table-title {
    font-size: 1.1rem;
    font-weight: 600;
    color: var(--accent);
}

.table-wrapper {
    flex: 1;
    overflow: hidden;
}

// Global utility classes
.full-height {
    height: calc(100vh - 60px) !important;
}

// Media queries for responsiveness
@media (max-width: 768px) {
    .top-bar-content {
        padding: 0.5rem 1rem;
        flex-wrap: wrap;
        min-height: auto;
    }
    
    .dataset-info {
        order: 1;
        width: 100%;
        margin-bottom: 0.5rem;
    }
    
    .quick-actions {
        order: 2;
        flex: 1;
    }
    
    .top-bar-controls {
        order: 3;
        margin-left: auto;
    }
    
    .filters-section {
        padding: 0.75rem 1rem;
    }
    
    .table-container {
        margin: 0 0.5rem 0.5rem 0.5rem;
    }
}

@media (max-width: 480px) {
    .quick-actions {
        gap: 0.25rem;
        
        .action-btn {
            padding: 0 6px;
            height: 28px;
            font-size: 0.7rem;
        }
    }
}

.starter-presets .preset-btn {
    color: var(--accent);

    &--on {
        background: var(--accent-soft-strong);
        font-weight: 700;
    }
}

.quick-actions {
    flex-wrap: wrap;

    :deep(.q-btn__content) {
        flex-wrap: nowrap;
        white-space: nowrap;
    }
}

.table-wrapper {
    // The table fills what the page leaves it, however little.
    :deep(.player-q-table) {
        min-height: 0 !important;
    }

    // Room for the floating chat button beside the page count.
    :deep(.q-table__bottom) {
        min-height: 48px;
        padding-right: 84px;
    }

    :deep(.q-pagination__content),
    :deep(.q-pagination__middle) {
        flex-wrap: nowrap;
    }

    @media (max-width: 1024px) {
        :deep(.pagination-info .text-italic),
        :deep(.q-table__bottom-item:not(.pagination-container)),
        :deep(.q-table__select) {
            display: none;
        }
    }

    @media (max-width: 600px) {
        :deep(.pagination-info) {
            display: none;
        }

        :deep(.q-table__bottom) {
            padding: 0 70px 0 0;
        }

        :deep(.q-pagination .q-btn) {
            min-width: 26px !important;
            padding: 2px !important;
        }
    }
}
</style>
