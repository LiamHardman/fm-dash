<template>
    <q-page class="dataset-page full-height">
        <!-- Top bar: dataset, actions and filters -->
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
                        label="Scouting"
                        color="primary"
                        :to="`/scouting/${currentDatasetId}`"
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
                    <q-btn
                        unelevated
                        dense
                        icon="download"
                        label="Export results"
                        color="grey-6"
                        outline
                        @click="openExportOptions"
                        :disable="loading || !filteredPlayers?.length"
                        class="action-btn"
                        size="sm"
                    />
                </div>

                <!-- Right section: Searches and share -->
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
                </div>
            </div>

            <PlayerFilterBar
                :filters="filters"
                :has-filters="hasFilters"
                :stats="activeStats"
                :idle-stats="idleStats"
                :show-hidden="uiStore.showHiddenAttributes"
                :stats-open="statsOpen"
                :presets="presets"
                :active-preset="activePreset"
                :options="filterOptions"
                :roles="allAvailableRoles"
                :currency-symbol="detectedCurrencySymbol"
                :inf-available="infAvailable"
                :result-count="filteredPlayers.length"
                :total-count="browsablePlayers.length"
                @update="updateFilters"
                @remove="removeFilter"
                @clear="clearAllFilters"
                @preset="choosePreset"
                @toggle-stats="statsOpen = !statsOpen"
            />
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
                    ref="playerTable"
                    :players="filteredPlayers"
                    :loading="loading"
                    @player-selected="handlePlayerSelected"
                    @team-selected="handleTeamSelected"
                    :is-goalkeeper-view="isGoalkeeperView"
                    :currency-symbol="detectedCurrencySymbol"
                    :dataset-id="currentDatasetId"
                    :match-filters="activeFilters"
                    :stat-columns="statColumns"
                    class="full-screen-table"
                >
                    <template #title><span class="table-title">Players</span></template>
                </PlayerDataTable>
            </div>
            <StatFilterPanel
                v-if="statsOpen && statsFitBeside"
                class="stats-beside"
                :groups="statGroups"
                :filters="filters"
                @set="setStat"
                @reset="clearStats"
                @close="statsOpen = false"
            />
        </div>
        <q-dialog v-if="!statsFitBeside" v-model="statsOpen" position="bottom">
            <StatFilterPanel
                class="stats-sheet"
                :groups="statGroups"
                :filters="filters"
                @set="setStat"
                @reset="clearStats"
                @close="statsOpen = false"
            />
        </q-dialog>

        <!-- Dialogs -->
        <PlayerDetailDialog
            :player="playerForDetailView"
            :open-beside="(step) => $refs.playerTable?.openBeside(playerForDetailView, step)"
            :show="showPlayerDetailDialog"
            @close="showPlayerDetailDialog = false"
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
import ExportOptionsDialog from '../components/ExportOptionsDialog.vue'
import PlayerFilterBar from '../components/filters/PlayerFilterBar.vue'
import StatFilterPanel from '../components/filters/StatFilterPanel.vue'
import EmptyState from '../components/layout/EmptyState.vue'
import ManagedTeamDialog from '../components/ManagedTeamDialog.vue'
import PlayerComparisonDialog from '../components/PlayerComparisonDialog.vue'
import PlayerComparisonTray from '../components/PlayerComparisonTray.vue'
import PlayerDataTable from '../components/PlayerDataTable.vue'
import { useAnalytics } from '../composables/useAnalytics'
import { usePlayerFilters } from '../composables/usePlayerFilters'
import { useComparisonStore } from '../stores/comparisonStore'
import { usePlayerStore } from '../stores/playerStore'
import { useSavedSearchStore } from '../stores/savedSearchStore'
import { useUiStore } from '../stores/uiStore'
import { useWishlistStore } from '../stores/wishlistStore'
import { caLabel, caSourceOf, paAvailableIn } from '../utils/caSource.js'
import { exportPlayersToCSV } from '../utils/csvExport'
import { hasHiddenAttributes } from '../utils/hiddenAttributes.js'
import { infFlagsAvailable } from '../utils/infFlags.js'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '../utils/lazyDialog'
import { createOverallView, createPlayerFilter } from '../utils/playerFilter.js'
import { decodeSearchRecipe, encodeSearchRecipe } from '../utils/savedSearch'
import { isStatIn, statColumn, statGroupsOf } from '../utils/statCatalogue.js'

export default {
  name: 'DatasetPage',
  components: {
    EmptyState,
    PlayerDataTable,
    PlayerDetailDialog,
    PlayerFilterBar,
    StatFilterPanel,
    ManagedTeamDialog,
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
        const res = await fetch(`/api/managed-team/${encodeURIComponent(datasetId)}`)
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

    const showExportOptions = ref(false)
    const showComparisonDialog = ref(false)
    // The Dataset has true potential abilities (save imports).
    const paAvailable = computed(() => paAvailableIn(allPlayersData.value))
    const {
      filters,
      activeFilters,
      activeStats,
      activePreset,
      presets,
      updateFilters,
      setStat,
      clearStats,
      clearFilters,
      setFilters,
      applyPreset,
    } = usePlayerFilters({
      paAvailable,
      highestValue: () => playerStore.initialDatasetTransferValueRange?.max,
    })

    // The stats panel sits beside the table while stats are being filtered by, or on request.
    const statsOpen = ref(false)
    const statsFitBeside = computed(() => quasarInstance.screen.width >= 1100)
    const openStatsInUse = () => {
      statsOpen.value = activeStats.value.length > 0 && statsFitBeside.value
    }
    const choosePreset = (key) => {
      applyPreset(key)
      openStatsInUse()
      analytics.trackButtonClick(`Starter preset: ${key}`, { feature_type: 'starter_preset' })
    }
    const openSearch = (saved) => {
      setFilters(saved)
      openStatsInUse()
    }
    const clearAllFilters = () => {
      clearFilters()
      statsOpen.value = false
    }
    const removeFilter = (key) => {
      const value = filters.value[key]
      if (Array.isArray(value)) updateFilters({ [key]: [] })
      else if (typeof value === 'boolean') updateFilters({ [key]: false })
      else {
        setStat(key, null)
        if (!activeStats.value.length) statsOpen.value = false
      }
    }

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
          updateFilters({ name: search })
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

    const filterOptions = computed(() => ({
      club: uniqueClubs.value,
      nationality: uniqueNationalities.value,
      division: uniqueDivisions.value,
      personality: uniquePersonalities.value || [],
      mediaHandling: uniqueMediaHandlings.value || [],
    }))

    const allAvailableRoles = computed(() => playerStore.allAvailableRoles)
    // Hidden attributes can be filtered by only while the Settings toggle shows them.
    const hiddenAttributesAvailable = computed(
      () => uiStore.showHiddenAttributes && hasHiddenAttributes(allPlayersData.value)
    )
    const infAvailable = computed(() => infFlagsAvailable(allPlayersData.value))

    // Read only while the panel is open: it goes through every player's stats.
    const statGroups = computed(() =>
      statGroupsOf(allPlayersData.value, {
        caLabel: caLabel(caSourceOf(allPlayersData.value)),
        showHidden: uiStore.showHiddenAttributes,
      })
    )
    const statColumns = computed(() =>
      activeStats.value
        .filter(({ key }) => !idleStats.value.includes(key))
        .map((stat) =>
          stat.key === 'minCA'
            ? { ...statColumn(stat), label: caLabel(caSourceOf(allPlayersData.value)) }
            : statColumn(stat)
        )
    )
    // A shared or saved search may ask for stats this Dataset does not have, where nobody would
    // match, or for hidden attributes while Settings hides them: those are left out, and marked in
    // the filter bar.
    const idleStats = computed((previous) => {
      const idle = activeStats.value
        .filter(
          (stat) =>
            (stat.isHidden && !uiStore.showHiddenAttributes) ||
            !isStatIn(stat, allPlayersData.value)
        )
        .map(({ key }) => key)
      return previous?.join() === idle.join() ? previous : idle
    })
    const applicableFilters = computed(() =>
      Object.fromEntries(
        Object.entries(activeFilters.value).filter(([key]) => !idleStats.value.includes(key))
      )
    )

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
        createPlayerFilter(applicableFilters.value, {
          infAvailable: infAvailable.value,
          paAvailable: paAvailable.value,
          hiddenAttributesAvailable: hiddenAttributesAvailable.value,
        })
      )
    )
    const applyOverallView = createOverallView()
    const filteredPlayers = computed(() =>
      applyOverallView(matchingPlayers.value, {
        role: filters.value.role,
        useStatSummary: uiStore.useStatSummaryForOverall,
      })
    )

    const isGoalkeeperView = computed(() => {
      // First check explicit position or role filters
      if (filters.value.position.includes('GK') || filters.value.role?.includes('Goalkeeper')) {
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
          await playerStore.fetchAllAvailableRoles()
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
        if (savedSearch) openSearch(savedSearch.filters)
        const recipe =
          typeof route.query.recipe === 'string' ? decodeSearchRecipe(route.query.recipe) : null
        if (recipe) openSearch(recipe)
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

    watch(activeFilters, (current, previous) => {
      for (const key of new Set([...Object.keys(current), ...Object.keys(previous)])) {
        const [newValue, oldValue] = [current[key], previous[key]].map((value) =>
          typeof value === 'object' ? JSON.stringify(value) : value
        )
        if (newValue === oldValue) continue
        analytics.trackEvent?.('filter_changed', {
          filter_name: key,
          new_value: newValue,
          old_value: oldValue,
        })
      }
    })

    const openExportOptions = () => {
      showExportOptions.value = true
      analytics.trackButtonClick('Export Options', { feature_type: 'export' })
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

    const hasFilters = computed(() => Object.keys(activeFilters.value).length > 0)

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
      infAvailable,
      filters,
      activeFilters,
      activeStats,
      activePreset,
      presets,
      hasFilters,
      filterOptions,
      idleStats,
      uiStore,
      statColumns,
      statGroups,
      statsOpen,
      statsFitBeside,
      updateFilters,
      setStat,
      clearStats,
      clearAllFilters,
      choosePreset,
      removeFilter,
      browsablePlayers,
      pageLoading,
      pageLoadingError,
      allPlayersData,
      detectedCurrencySymbol,
      currentDatasetId,
      loading,
      uniqueClubs,
      uniqueNationalities,
      allAvailableRoles,
      isGoalkeeperView,
      filteredPlayers,
      playerForDetailView,
      showPlayerDetailDialog,
      showManagedTeamDialog,
      managedTeam,
      managedTeamDismissed,
      managedTeamStale,
      openManagedTeamDialog,
      skipManagedTeamDialog,
      onManagedTeamSaved,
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
      quasarInstance,
      router,
      formatNumber,
      openExportOptions,
      handleExportWithOptions,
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
    
    .share-btn {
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
    gap: 0.75rem;
    min-height: 0;
    overflow: hidden;
    margin: 0.5rem 1rem 0.75rem;
}

.stats-beside {
    flex: 0 0 360px;
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-md);
    overflow: hidden;
}

.stats-sheet {
    width: 100%;
    height: 75vh;
    border-radius: var(--radius-lg) var(--radius-lg) 0 0;
}

.table-title {
    font-size: calc(1.1rem * var(--table-scale, 1));
    font-weight: 600;
    color: var(--accent);
}

.table-wrapper {
    flex: 1;
    min-width: 0;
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
        min-height: calc(48px * var(--table-scale, 1));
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
