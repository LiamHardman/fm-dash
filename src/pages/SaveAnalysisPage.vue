<template>
    <q-page class="save-analysis-page">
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
                title="Couldn't load save analysis"
                :description="pageLoadingError"
            >
                <template #actions>
                    <q-btn unelevated color="primary" label="Import a save" @click="router.push('/save-import')" />
                </template>
            </EmptyState>

            <!-- Main Content -->
            <div v-else>
                <PageHeader
                    title="Save Analysis"
                    :subtitle="`${caLabelText} vs. Overall across ${formatNumber(charts?.total ?? 0)} of ${formatNumber(playerStore.summary.playerCount)} players`"
                    icon="insights"
                >
                    <template #actions>
                        <q-select
                            v-model="selectedPosition"
                            :options="positionOptions"
                            label="Position"
                            dense
                            outlined
                            style="min-width: 180px"
                        />
                        <q-input
                            v-model.number="minOverall"
                            type="number"
                            label="Min Overall"
                            dense
                            outlined
                            clearable
                            style="width: 130px"
                        />
                        <q-input
                            v-model.number="maxOverall"
                            type="number"
                            label="Max Overall"
                            dense
                            outlined
                            clearable
                            style="width: 130px"
                        />
                    </template>
                </PageHeader>

                <EmptyState
                    v-if="queryError"
                    icon="error"
                    title="Couldn't load the players"
                    :description="queryError"
                >
                    <template #actions>
                        <q-btn unelevated color="primary" label="Try again" @click="tryAgain" />
                    </template>
                </EmptyState>
                <SectionCard v-if="charts" class="q-mb-md">
                    <SaveAnalysisScatter
                        :points="charts.points"
                        :ca-label="caLabelText"
                        :is-dark-mode="isDarkMode"
                        @player-click="openPlayerDetail"
                    />
                </SectionCard>

                <div v-if="charts" class="row q-col-gutter-md q-mb-md">
                    <div class="col-12 col-md-6">
                        <SectionCard title="Rating Outliers" icon="swap_vert" class="full-height">
                            <div class="text-caption text-grey q-mb-sm">
                                CA rescaled to Overall's 0-99 scale, then compared. Click a tab to see which direction.
                            </div>
                            <q-tabs v-model="outlierTab" dense align="justify" class="text-grey" active-color="primary" indicator-color="primary">
                                <q-tab name="overrated" label="Overall > CA" />
                                <q-tab name="underrated" label="CA > Overall" />
                            </q-tabs>
                            <q-separator />
                            <q-table
                                :rows="charts[outlierTab]"
                                :columns="outlierColumns"
                                row-key="uid"
                                flat
                                dense
                                hide-pagination
                                :rows-per-page-options="[0]"
                                @row-click="(_evt, row) => openPlayerDetail(row)"
                                class="save-analysis-table"
                            />
                        </SectionCard>
                    </div>
                    <div class="col-12 col-md-6">
                        <SectionCard title="Best Role Distribution" icon="workspaces" class="full-height">
                            <div class="text-caption text-grey q-mb-sm">
                                How many filtered players have each role as their single best role.
                            </div>
                            <q-separator />
                            <q-table
                                :rows="roleDistribution"
                                :columns="roleDistributionColumns"
                                row-key="role"
                                flat
                                dense
                                :pagination="{ rowsPerPage: 10, sortBy: 'count', descending: true }"
                                class="save-analysis-table"
                            />
                        </SectionCard>
                    </div>
                </div>

                <SectionCard title="All filtered players" icon="table_rows">
                    <q-table
                        :rows="table?.rows ?? []"
                        :columns="tableColumns"
                        row-key="uid"
                        flat
                        dense
                        binary-state-sort
                        :loading="isTableSlow"
                        :rows-per-page-options="[10, 20, 50, 100]"
                        :pagination="{ ...pagination, rowsNumber: table?.total ?? 0 }"
                        @request="({ pagination: { page, rowsPerPage, sortBy, descending } }) => (pagination = { page, rowsPerPage, sortBy, descending })"
                        @row-click="(_evt, row) => openPlayerDetail(row)"
                        class="save-analysis-table"
                    />
                </SectionCard>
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
    </q-page>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
// biome-ignore lint/correctness/noUnusedImports: used in template
import EmptyState from '../components/layout/EmptyState.vue'
// biome-ignore lint/correctness/noUnusedImports: used in template
import PageHeader from '../components/layout/PageHeader.vue'
// biome-ignore lint/correctness/noUnusedImports: used in template
import SectionCard from '../components/layout/SectionCard.vue'
// biome-ignore lint/correctness/noUnusedImports: used in template
import SaveAnalysisScatter from '../components/SaveAnalysisScatter.vue'
import { useDynamicComponents } from '../composables/useDynamicComponents.js'
import { usePlayerQuery } from '../composables/usePlayerQuery'
import { fetchSaveAnalysis } from '../services/datasetPlayers'
import { usePlayerStore } from '../stores/playerStore'
import { useUiStore } from '../stores/uiStore'
import { caLabel } from '../utils/caSource.js'
// biome-ignore lint/correctness/noUnusedImports: used in template
import { formatNumber } from '../utils/currencyUtils.js'
import { roleLabel } from '../utils/playerRoles'

// biome-ignore lint/correctness/noUnusedVariables: used in template
const router = useRouter()
const route = useRoute()
const playerStore = usePlayerStore()
const uiStore = useUiStore()

const {
  // biome-ignore lint/correctness/noUnusedVariables: used in template
  DynamicPlayerDetailDialog,
} = useDynamicComponents()

// biome-ignore lint/correctness/noUnusedVariables: used in template
const isDarkMode = computed(() => uiStore.isDarkModeActive)

const pageLoading = ref(true)
const pageLoadingError = ref('')
const showPlayerDetailDialog = ref(false)
const playerForDetailView = ref(null)

// biome-ignore lint/correctness/noUnusedVariables: used in template
const detectedCurrencySymbol = computed(() => playerStore.detectedCurrencySymbol)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const currentDatasetId = computed(() => playerStore.currentDatasetId)

const POSITION_ORDER = [
  'GK',
  'DC',
  'DL',
  'DR',
  'WBL',
  'WBR',
  'DM',
  'MC',
  'ML',
  'MR',
  'AMC',
  'AML',
  'AMR',
  'ST',
]

const selectedPosition = ref('All')
const minOverall = ref(null)
const maxOverall = ref(null)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const outlierTab = ref('overrated')

// biome-ignore lint/correctness/noUnusedVariables: used in template
const positionOptions = computed(() => {
  const present = new Set(charts.value?.positions)
  return ['All', ...POSITION_ORDER.filter((pos) => present.has(pos))]
})

// ── What the server works out ───────────────────────────────────────────────
const pagination = ref({ page: 1, rowsPerPage: 20, sortBy: 'overall', descending: true })
const isReady = ref(false)
const isBoundSet = (v) => Number.isInteger(v)
const filters = computed(() => ({
  position: selectedPosition.value === 'All' ? '' : selectedPosition.value,
  minOverall: isBoundSet(minOverall.value) ? minOverall.value : null,
  maxOverall: isBoundSet(maxOverall.value) ? maxOverall.value : null,
}))
watch(
  filters,
  () => {
    pagination.value = { ...pagination.value, page: 1 }
  },
  { flush: 'sync' }
)
const ask = (part, params) => () =>
  isReady.value
    ? {
        datasetId: playerStore.currentDatasetId,
        revision: playerStore.revision,
        part,
        params: { ...filters.value, ...params() },
      }
    : null
const load = ({ datasetId, part, params }, options) =>
  fetchSaveAnalysis(datasetId, part, params, options)

const {
  result: charts,
  error: chartsError,
  reload: reloadCharts,
} = usePlayerQuery(
  ask('charts', () => ({})),
  load
)
const {
  // biome-ignore lint/correctness/noUnusedVariables: used in template
  result: table,
  error: tableError,
  // biome-ignore lint/correctness/noUnusedVariables: used in template
  isSlow: isTableSlow,
  reload: reloadTable,
} = usePlayerQuery(
  ask('table', () => ({
    page: pagination.value.page,
    rows: pagination.value.rowsPerPage,
    sort: pagination.value.sortBy || 'overall',
    direction: pagination.value.descending ? 'desc' : 'asc',
  })),
  load
)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const queryError = computed(() => chartsError.value || tableError.value)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const tryAgain = () => {
  if (chartsError.value) reloadCharts()
  if (tableError.value) reloadTable()
}

// biome-ignore lint/correctness/noUnusedVariables: used in template
const roleDistribution = computed(() => {
  const { roles, total } = charts.value
  return roles.map(({ role, count }) => ({
    role: roleLabel(role) || 'Unknown',
    count,
    share: total ? Math.round((count / total) * 1000) / 10 : 0,
  }))
})

// 'CA' for save imports (true CA), 'Est. CA' for CSV/HTML imports.
const caLabelText = computed(() => caLabel(playerStore.summary?.saveCa ? 'save' : 'estimated'))

const baseTableColumns = [
  { name: 'name', label: 'Name', field: 'name', align: 'left', sortable: true },
  { name: 'club', label: 'Club', field: 'club', align: 'left', sortable: true },
  {
    name: 'positions',
    label: 'Positions',
    field: (row) => row.shortPositions.join(', '),
    align: 'left',
    sortable: true,
  },
  {
    name: 'bestRoleOverall',
    label: 'Best Role',
    field: (row) => roleLabel(row.bestRoleOverall) || '—',
    align: 'left',
    sortable: true,
  },
  {
    name: 'ca',
    label: 'CA',
    field: 'ca',
    align: 'right',
    sortable: true,
  },
  {
    name: 'overall',
    label: 'Overall',
    field: 'overall',
    align: 'right',
    sortable: true,
  },
  {
    name: 'caScaled',
    label: 'CA → 99',
    field: 'caScaled',
    align: 'right',
    sortable: true,
  },
  {
    name: 'ratingDiff',
    label: 'Δ (Ovr−CA)',
    field: 'ratingDiff',
    align: 'right',
    sortable: true,
  },
]

const baseOutlierColumns = [
  { name: 'name', label: 'Name', field: 'name', align: 'left', sortable: true },
  {
    name: 'positions',
    label: 'Pos',
    field: (row) => row.shortPositions.join(', '),
    align: 'left',
  },
  { name: 'ca', label: 'CA', field: 'ca', align: 'right', sortable: true },
  { name: 'overall', label: 'Overall', field: 'overall', align: 'right', sortable: true },
  { name: 'ratingDiff', label: 'Δ', field: 'ratingDiff', align: 'right', sortable: true },
]

const withCaLabel = (columns) =>
  computed(() =>
    columns.map((column) =>
      column.name === 'ca' ? { ...column, label: caLabelText.value } : column
    )
  )
// biome-ignore lint/correctness/noUnusedVariables: used in template
const tableColumns = withCaLabel(baseTableColumns)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const outlierColumns = withCaLabel(baseOutlierColumns)

// biome-ignore lint/correctness/noUnusedVariables: used in template
const roleDistributionColumns = [
  { name: 'role', label: 'Best Role', field: 'role', align: 'left', sortable: true },
  { name: 'count', label: 'Count', field: 'count', align: 'right', sortable: true },
  {
    name: 'share',
    label: '% of filtered',
    field: 'share',
    align: 'right',
    sortable: true,
    format: (v) => `${v}%`,
  },
]

// biome-ignore lint/correctness/noUnusedVariables: used in template
const openPlayerDetail = (player) => {
  playerForDetailView.value = player
  showPlayerDetailDialog.value = true
}

const fetchPlayers = async (datasetId) => {
  isReady.value = false
  pageLoading.value = true
  pageLoadingError.value = ''
  try {
    await playerStore.openDataset(datasetId)
    isReady.value = true
  } catch (err) {
    pageLoadingError.value = `Failed to load save data: ${err.message || 'Unknown server error'}.`
  } finally {
    pageLoading.value = false
  }
}

onMounted(async () => {
  const datasetId =
    route.params.datasetId || route.query.datasetId || sessionStorage.getItem('currentDatasetId')

  if (!datasetId) {
    pageLoadingError.value = 'No dataset available. Please upload a save first.'
    pageLoading.value = false
    return
  }

  await fetchPlayers(datasetId)
})
</script>

<style scoped>
.page-container {
    max-width: var(--content-max-width);
    margin: 0 auto;
    padding: var(--page-gutter);
}

.loading-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    min-height: 300px;
    gap: 1rem;
}

.save-analysis-table :deep(tbody tr) {
    cursor: pointer;
}

@media (max-width: 768px) {
    .page-container {
        padding: var(--page-gutter-sm);
    }
}
</style>
