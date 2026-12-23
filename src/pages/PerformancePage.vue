<template>
    <q-page class="performance-page">
        <div class="page-container">
            <!-- Loading State -->
            <div v-if="pageLoading" class="loading-state">
                <q-spinner-orbit color="primary" size="4em" />
                <div class="loading-text">Loading player database...</div>
            </div>

            <!-- Error State -->
            <EmptyState
                v-else-if="pageLoadingError"
                icon="error"
                title="Couldn't load performance data"
                :description="pageLoadingError"
            >
                <template #actions>
                    <q-btn unelevated color="primary" label="Import a save" @click="router.push('/save-import')" />
                </template>
            </EmptyState>

            <!-- No Data State -->
            <EmptyState
                v-else-if="!currentDatasetId || allPlayers.length === 0"
                icon="warning"
                title="No player data found"
                description="Please upload a dataset first."
            >
                <template #actions>
                    <q-btn unelevated color="primary" label="Import a save" @click="router.push('/save-import')" />
                </template>
            </EmptyState>

            <!-- Main Content -->
            <div v-else>
                <PageHeader
                    title="Performance"
                    :subtitle="`${formatNumber(filteredPlayers.length)} of ${formatNumber(allPlayers.length)} players shown`"
                >
                    <template #actions>
                        <SegmentedControl v-model="view" :options="viewOptions" label="View" />
                        <q-btn flat no-caps icon="share" label="Share" @click="shareDataset" />
                        <q-btn flat no-caps icon="download" label="Export" @click="showExportOptions = true">
                            <q-tooltip>Export the whole dataset</q-tooltip>
                        </q-btn>
                    </template>
                </PageHeader>

                <q-tabs
                    v-model="categoryId"
                    dense
                    no-caps
                    inline-label
                    align="left"
                    class="performance-tabs"
                >
                    <q-tab v-for="{ id, label } in CATEGORIES" :key="id" :name="id" :label="label" />
                </q-tabs>

                <PerformanceFilters
                    v-model:positions="selectedPositions"
                    v-model:divisions="selectedDivisions"
                    :show-positions="category.id !== 'goalkeeping'"
                    :available-divisions="availableDivisions"
                    :minutes="sliderValue"
                    :max-minutes="maxMinutes"
                    :overall="overallSliderValue"
                    :max-overall="maxOverall"
                    class="performance-filter-bar"
                    @update:minutes="setMinutes"
                    @update:overall="setOverall"
                />

                <EmptyState
                    v-if="filteredPlayers.length === 0"
                    icon="filter_list_off"
                    title="No players match these filters"
                    description="Lower the minimum minutes or overall, or pick other leagues or positions."
                />
                <component
                    :is="view === 'table' ? 'StatTableView' : 'ExplorerView'"
                    v-else
                    :players="filteredPlayers"
                    :category="category"
                    :selected="selectedPlayer"
                    :own-club="ownClub"
                    @select="selectedPlayer = $event"
                    @open="openPlayerDetail"
                />
            </div>
        </div>

        <!-- Player Detail Dialog -->
        <DynamicPlayerDetailDialog
            :player="playerForDetailView"
            :show="showPlayerDetailDialog"
            @close="showPlayerDetailDialog = false"
            :currency-symbol="detectedCurrencySymbol"
            :dataset-id="currentDatasetId"
        />

        <!-- Export Options Dialog -->
        <DynamicExportOptionsDialog
            :show="showExportOptions"
            :player-count="allPlayers.length"
            export-type="csv"
            @close="showExportOptions = false"
            @export="exportDataset"
        />
    </q-page>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed, defineComponent, onMounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import EmptyState from '../components/layout/EmptyState.vue'
import PageHeader from '../components/layout/PageHeader.vue'
import { useDynamicComponents } from '../composables/useDynamicComponents.js'
import { usePlayerStore } from '../stores/playerStore'
import { apiUrl } from '../utils/apiEndpoint'
import { exportPlayersToCSV } from '../utils/csvExport.js'
import { formatNumber } from '../utils/currencyUtils.js'
import { getPlayerDivision } from '../utils/playerUtils'
import ExplorerView from './performance/components/ExplorerView.vue'
import SegmentedControl from './performance/components/SegmentedControl.vue'
import StatTableView from './performance/components/StatTableView.vue'
import { useFiltering } from './performance/composables/useFiltering'
import { usePerformanceFilters } from './performance/composables/usePerformanceFilters'
import { useThresholds } from './performance/composables/useThresholds'
import { CATEGORIES } from './performance/config/categories'
import PerformanceFilters from './performance/PerformanceFilters.vue'

const VIEW_KEY = 'performanceView'
// Enough players for percentiles to mean something, without the ones who barely played.
const DEFAULT_TARGETS = { overall: 1000, minutes: 400 }

const { DynamicPlayerDetailDialog, DynamicExportOptionsDialog, initializePreloading } =
  useDynamicComponents()

export default defineComponent({
  name: 'PerformancePage',
  components: {
    DynamicExportOptionsDialog,
    DynamicPlayerDetailDialog,
    EmptyState,
    ExplorerView,
    PageHeader,
    PerformanceFilters,
    SegmentedControl,
    StatTableView,
  },
  setup() {
    const router = useRouter()
    const route = useRoute()
    const $q = useQuasar()
    const playerStore = usePlayerStore()
    initializePreloading(route)

    const pageLoading = ref(true)
    const pageLoadingError = ref('')
    const allPlayers = computed(() => playerStore.allPlayers)
    const currentDatasetId = computed(() => playerStore.currentDatasetId)
    const detectedCurrencySymbol = computed(() => playerStore.detectedCurrencySymbol)

    const view = ref(localStorage.getItem(VIEW_KEY) === 'table' ? 'table' : 'explorer')
    watch(view, (value) => localStorage.setItem(VIEW_KEY, value))

    const categoryId = ref(CATEGORIES[0].id)
    const category = computed(() => CATEGORIES.find(({ id }) => id === categoryId.value))
    const selectedPlayer = shallowRef(null)

    const filters = usePerformanceFilters(allPlayers)
    const { filteredPlayers } = useFiltering(allPlayers, { ...filters, getPlayerDivision })
    const { calculateThresholds } = useThresholds(
      allPlayers,
      filters,
      getPlayerDivision,
      DEFAULT_TARGETS
    )

    // The minimums follow the leagues and positions until the user sets one.
    let minimumsSet = false
    const applyDefaultMinimums = () => {
      if (minimumsSet || allPlayers.value.length === 0) return
      const { minutes, overall } = calculateThresholds()
      filters.sliderValue.value = minutes
      filters.selectedMinutes.value = minutes
      filters.overallSliderValue.value = overall
      filters.selectedOverall.value = overall
    }
    const setMinutes = (value) => {
      minimumsSet = true
      filters.sliderValue.value = value
    }
    const setOverall = (value) => {
      minimumsSet = true
      filters.overallSliderValue.value = value
    }
    filters.selectedPositions.value = category.value.positions
    watch(category, ({ positions }) => {
      filters.selectedPositions.value = positions
      selectedPlayer.value = null
    })
    watch([filters.selectedDivisions, filters.selectedPositions], applyDefaultMinimums)

    const ownClub = ref('')
    const loadOwnClub = async (datasetId) => {
      ownClub.value = ''
      try {
        const response = await fetch(apiUrl(`/api/managed-team/${encodeURIComponent(datasetId)}`))
        const team = response.ok ? await response.json() : null
        if (currentDatasetId.value === datasetId) ownClub.value = team?.club || ''
      } catch {
        // Only the highlight of the user's own club depends on it.
      }
    }

    const loadDataset = async (datasetId) => {
      pageLoading.value = true
      pageLoadingError.value = ''
      selectedPlayer.value = null
      try {
        // The shared player list has every stat this page shows. The player dialog loads
        // percentiles itself.
        await playerStore.ensurePlayers(datasetId)
        loadOwnClub(datasetId)
        minimumsSet = false
        filters.selectedDivisions.value = []
        applyDefaultMinimums()
      } catch (err) {
        pageLoadingError.value = `Failed to load performance data: ${err.message || 'Unknown server error'}. Please try uploading again.`
      } finally {
        pageLoading.value = false
      }
    }

    let requestedDatasetId = null
    const openDataset = async (datasetId) => {
      if (datasetId === requestedDatasetId) return
      requestedDatasetId = datasetId
      sessionStorage.setItem('currentDatasetId', datasetId)
      await loadDataset(datasetId)
    }
    watch(
      () => route.query.datasetId,
      (datasetId) => {
        if (datasetId) openDataset(datasetId)
      }
    )
    onMounted(async () => {
      const datasetId =
        route.params.datasetId ||
        route.query.datasetId ||
        sessionStorage.getItem('currentDatasetId')
      if (!datasetId) {
        pageLoadingError.value = 'No dataset available. Please upload a dataset first.'
        pageLoading.value = false
        return
      }
      const loading = openDataset(datasetId)
      // Keep the address in step, so that it can be bookmarked.
      if (!route.query.datasetId) router.replace({ query: { datasetId } })
      await loading
    })

    const showPlayerDetailDialog = ref(false)
    const playerForDetailView = shallowRef(null)
    const openPlayerDetail = (player) => {
      playerForDetailView.value = player
      showPlayerDetailDialog.value = true
    }

    const showExportOptions = ref(false)
    const exportDataset = async ({ format }) => {
      try {
        await exportPlayersToCSV(currentDatasetId.value, format)
        $q.notify({
          type: 'positive',
          message: `Successfully exported dataset as ${format.toUpperCase()}`,
          position: 'top',
          actions: [{ label: 'Dismiss', color: 'white' }],
        })
        showExportOptions.value = false
      } catch (error) {
        $q.notify({ type: 'negative', message: `Export failed: ${error.message}`, position: 'top' })
      }
    }

    const shareDataset = async () => {
      await navigator.clipboard.writeText(
        `${window.location.origin}/performance/${currentDatasetId.value}`
      )
      $q.notify({
        message: 'Link copied to clipboard!',
        color: 'positive',
        icon: 'content_copy',
        position: 'top',
      })
    }

    return {
      CATEGORIES,
      viewOptions: [
        { value: 'explorer', label: 'Explorer', icon: 'scatter_plot' },
        { value: 'table', label: 'Table', icon: 'table_rows' },
      ],
      router,
      pageLoading,
      pageLoadingError,
      allPlayers,
      currentDatasetId,
      detectedCurrencySymbol,
      view,
      categoryId,
      category,
      selectedPlayer,
      ...filters,
      filteredPlayers,
      setMinutes,
      setOverall,
      ownClub,
      showPlayerDetailDialog,
      playerForDetailView,
      openPlayerDetail,
      showExportOptions,
      exportDataset,
      shareDataset,
      formatNumber,
    }
  },
})
</script>

<style lang="scss" scoped>
.performance-page {
    // Colours of the charts and the table, used by the views below.
    --perf-own: #c2500f;
    --perf-crowd: #b3bdcc;
    --perf-heat: #12808a;
    --perf-heat-max: 45%;

    min-height: 100vh;
}

.body--dark .performance-page {
    --perf-own: #f08a45;
    --perf-crowd: #51617b;
    --perf-heat-max: 90%;
}

.page-container {
    max-width: 1600px;
    margin: 0 auto;
    padding: var(--page-gutter);

    @media (max-width: 1200px) {
        padding: 1.5rem;
    }

    @media (max-width: 768px) {
        padding: var(--page-gutter-sm);
    }

    // Room to scroll the end of the page clear of the floating chat button.
    & {
        padding-bottom: 96px;
    }
}

.loading-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    min-height: 50vh;
    gap: 1rem;

    .loading-text {
        font-size: 1.2rem;
        color: var(--text-secondary);
    }
}

.performance-tabs {
    border-bottom: 1px solid var(--surface-border-strong);
    color: var(--text-secondary);

    // The accent token, which users can pick, rather than Quasar's static $primary.
    :deep(.q-tab--active) {
        color: var(--accent);
    }
}

.performance-filter-bar {
    margin: 16px 0;
}
</style>
