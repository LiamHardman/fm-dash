<template>
    <div ref="containerRef" class="player-data-table-container" :style="{ '--table-scale': scale }">
        <div class="row items-center table-controls-header">
            <div class="col"><slot name="title" /></div>
            <q-btn
                flat
                dense
                round
                icon="view_column"
                class="customize-columns-btn"
                @click="showColumnCustomizeDialog = true"
            >
                <q-tooltip>Customize columns</q-tooltip>
            </q-btn>
        </div>

        <q-card
            v-if="players.length === 0 && !loading"
            class="q-pa-md text-center no-players-card"
            flat
            bordered
        >
            <p class="no-players-text">
                No players match your search criteria.
            </p>
        </q-card>
        <q-card
            v-else-if="
                sortedPlayers.length === 0 && players.length > 0 && !loading
            "
            class="q-pa-md text-center no-players-card"
            flat
            bordered
        >
            <p class="no-players-text">
                No players to display with current sort (possibly all filtered
                out before slicing).
            </p>
        </q-card>

        <div v-else class="relative-position">
            <q-table
                :key="currentDatasetId || 'no-dataset'"
                ref="tableRef"
                :rows="sortedPlayers"
                :columns="displayedColumns"
                :loading="loading"
                :row-key="(row) => row.uid ?? row.UID ?? row.name"
                :pagination="pagination"
                @update:pagination="onPaginationUpdate"
                :rows-per-page-options="rowsPerPageOptions"
                @request="onRequest"
                :sort-method="customSort"
                binary-state-sort
                flat
                bordered
                class="player-q-table"
                :class="qInstance.dark.isActive ? 'q-table--dark' : ''"
                table-header-class="player-table-header"
                virtual-scroll
                :virtual-scroll-item-size="virtualScrollItemSize"
                :virtual-scroll-sticky-size-start="48 * scale"
                :virtual-scroll-sticky-size-end="55 * scale"
                style="height: 100%; min-height: 500px;"
                separator="horizontal"
                no-data-label="No players to display"
            >
            <template v-slot:header="props">
                <PlayerTableHeader 
                    :props="props"
                    :sort-field="sortField"
                    :sort-direction="sortDirection"
                    :currency-symbol="currencySymbol"
                    @sort-table="sortTable"
                />
            </template>

            <template v-slot:body="props">
                <!-- Keyed by player: rows still matching after a filter change stay mounted. -->
                <PlayerTableRow
                    :key="props.key"
                    :props="props"
                    :columns="displayedColumns"
                    :get-display-value="getDisplayValue"
                    :get-unified-rating-class="getUnifiedRatingClass"
                    :get-total-stats-rating-class="getTotalStatsRatingClass"
                    :get-value-score-class="getValueScoreClass"
                    :get-money-class="getMoneyClass"
                    :format-display-currency="formatDisplayCurrency"
                    :on-flag-error="onFlagError"
                    :column-max-values="columnMaxValues"
                    @row-click="onRowClick"
                    @right-click="onRightClick"
                    @club-click="onClubClick"
                    @division-click="onDivisionClick"
                />
            </template>

            <template v-slot:loading>
                <q-inner-loading showing color="primary">
                    <q-spinner size="50px" color="primary" />
                </q-inner-loading>
            </template>

            <template v-slot:pagination="scope">
                <PlayerTablePagination
                    :scope="scope"
                    :pages-number="pagesNumber"
                    :max-pages-to-show="maxPagesToShow"
                    :pagination-start-row="paginationStartRow"
                    :pagination-end-row="paginationEndRow"
                    :pagination-total-rows="paginationTotalRows"
                    :total-sorted-count="totalSortedCount"
                    :is-sliced="isSliced"
                    @page-change="onPageChange"
                />
            </template>
        </q-table>

        <PlayerTableContextMenu
            ref="contextMenu"
            :context-menu-player="contextMenuPlayer"
            :is-player-in-shortlist="contextMenuPlayer ? isPlayerInShortlist(contextMenuPlayer) : false"
            :is-player-in-comparison="contextMenuPlayer ? comparisonStore.isInComparison(currentDatasetId, contextMenuPlayer) : false"
            :has-match-filters="Object.keys(matchFilters || {}).length > 0"
            @add-to-shortlist="handleAddToShortlist"
            @remove-from-shortlist="handleRemoveFromShortlist"
            @player-details="handlePlayerDetails"
            @add-to-comparison="handleAddToComparison"
            @remove-from-comparison="handleRemoveFromComparison"
            @why-this-player="handleWhyThisPlayer"
        />

        <CustomizeListDialog
            v-model="showColumnCustomizeDialog"
            title="Customize columns"
            hint="Reorder or hide player table columns. The Name column always stays first and can't be hidden."
            :items="columnPickerItems"
            :hidden-ids="effectiveHiddenColumnIds"
            :order-ids="uiStore.playerTableColumnOrder"
            @update:hidden="updateHiddenColumns"
            @update:order="uiStore.setPlayerTableColumnOrder"
            @reset="resetColumnCustomization"
        />
    </div>
    </div>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { usePlayerSorting } from '../composables/usePlayerSorting'
import { usePlayerTableCells } from '../composables/usePlayerTableCells'
import { usePlayerTableColumns } from '../composables/usePlayerTableColumns'
import { useTableScale } from '../composables/useTableScale'
import { useComparisonStore } from '../stores/comparisonStore'
import { usePlayerStore } from '../stores/playerStore'
import { useShortlistStore } from '../stores/shortlistStore'
import { useUiStore } from '../stores/uiStore'
import { caSourceOf } from '../utils/caSource.js'
import { fillColumnWidths } from '../utils/columnWidths'
import { hasHiddenAttributes } from '../utils/hiddenAttributes.js'
import { infFlagsAvailable } from '../utils/infFlags.js'
import { trendChange } from '../utils/overallTrend'
import { uidOf } from '../utils/playerFacts'
import { explainPlayerMatch } from '../utils/savedSearch'
import { statForColumn } from '../utils/statCatalogue.js'
import CustomizeListDialog from './layout/CustomizeListDialog.vue'
import PlayerTableContextMenu from './player-table/PlayerTableContextMenu.vue'
import PlayerTableHeader from './player-table/PlayerTableHeader.vue'
import PlayerTablePagination from './player-table/PlayerTablePagination.vue'
import PlayerTableRow from './player-table/PlayerTableRow.vue'

const MAX_DISPLAY_PLAYERS = 1000

export default {
  name: 'PlayerDataTable',
  components: {
    PlayerTableHeader,
    PlayerTableRow,
    PlayerTablePagination,
    PlayerTableContextMenu,
    CustomizeListDialog,
  },
  props: {
    players: { type: Array, required: true },
    loading: { type: Boolean, default: false },
    isGoalkeeperView: { type: Boolean, default: false },
    currencySymbol: { type: String, default: '$' },
    filteredPlayerCount: { type: Number, default: 0 },
    showWishlistActions: { type: Boolean, default: false },
    datasetId: { type: String, default: null },
    matchFilters: { type: Object, default: () => ({}) },
    showValueScore: { type: Boolean, default: false },
    defaultSortField: { type: String, default: 'Overall' },
    defaultSortDirection: { type: String, default: 'desc' },
    // Column names to leave out entirely, e.g. ['club'] for a single club's squad. They are
    // left out of the column picker too.
    excludeColumns: { type: Array, default: () => [] },
    // Adds the Loan ends column, for a list of loaned-out players.
    showLoanEnd: { type: Boolean, default: false },
    // How each player's Overall moved (see fetchOverallTrends). Adds the Progress column, which
    // is empty for players without.
    trends: { type: Object, default: null },
    // For players that the server sorted and cut to the first of many: { total, maxTotalStats,
    // summary }, the last being the Dataset's (see fetchDatasetSummary). The page then answers
    // update:sort with new players.
    served: { type: Object, default: null },
    // Columns of the stats being filtered by (see statColumn()). They follow the name, where
    // they stay in view beside the stats panel.
    statColumns: { type: Array, default: () => [] },
  },
  emits: [
    'update:sort',
    'player-selected',
    'update:pagination',
    'team-selected',
    'remove-from-wishlist',
  ],

  setup(props, { emit }) {
    const $q = useQuasar()
    const playerStore = usePlayerStore()
    const shortlistStore = useShortlistStore()
    const comparisonStore = useComparisonStore()
    const router = useRouter()
    const uiStore = useUiStore()

    // Reactive CA display preference from settings
    const showCA = computed(() => uiStore.showCA)
    const showPA = computed(() => uiStore.showPA)

    // Enlarges the whole table on high-resolution screens, through the --table-scale
    // custom property that the table's styles multiply their sizes by.
    const containerRef = ref(null)
    const scale = useTableScale(containerRef)

    // Estimated row height (px) fed to q-table's virtual scroller. This is a
    // rendering-correctness companion to the CSS --density-row-height/
    // --density-cell-padding tokens (see PlayerTableRow.vue/PlayerTableHeader.vue):
    // virtual-scroll-item-size is a plain number prop, not a CSS var, so it has to
    // be kept in sync with density and scale here or the virtual scroller's row-position
    // math drifts from the actual (density-aware) rendered row height once rows
    // shrink in compact mode.
    const virtualScrollItemSize = computed(
      () => (uiStore.density === 'compact' ? 37 : 48) * scale.value
    )

    // Initialize composables
    // 'save' when the Dataset carries true CA (save import), else 'estimated'.
    const caSource = computed(() =>
      props.served
        ? props.served.summary.saveCa
          ? 'save'
          : 'estimated'
        : caSourceOf(props.players)
    )
    // Hidden-attribute columns exist only with the Settings toggle on and a save Dataset.
    const hiddenAttributesAvailable = computed(
      () =>
        uiStore.showHiddenAttributes &&
        (props.served
          ? props.served.summary.hiddenAttributes.length > 0
          : hasHiddenAttributes(props.players))
    )
    // The Inf chip column appears only for a save import where some player carries flags.
    const infAvailable = computed(
      () => infFlagsAvailable(props.players) || Boolean(playerStore.summary?.inf)
    )
    const interestAvailable = computed(() => props.players.some(({ interest }) => interest))
    const contractsAvailable = computed(() => props.players.some(({ contractEnd }) => contractEnd))
    // Apart, so that new trends don't make the columns anew.
    const showTrend = computed(() => Boolean(props.trends))
    const {
      currentColumns: allColumns,
      getColumnLabel,
      getSortFieldKey: getOwnSortFieldKey,
    } = usePlayerTableColumns(
      () => props.isGoalkeeperView,
      () => props.showValueScore,
      showCA,
      caSource,
      hiddenAttributesAvailable,
      infAvailable,
      showPA,
      () => props.showLoanEnd,
      showTrend,
      interestAvailable,
      contractsAvailable
    )
    const getSortFieldKey = (name) =>
      allColumns.value.some((c) => c.name === name)
        ? getOwnSortFieldKey(name)
        : statForColumn(name)?.field || name
    const currentColumns = computed(() => {
      if (!props.excludeColumns.length) return allColumns.value
      const excluded = new Set(props.excludeColumns)
      return allColumns.value.filter((c) => !excluded.has(c.name))
    })

    // Column visibility/order customization (ticket 11 of the UI redesign map).
    // 'name' is never hideable/orderable -- it's excluded from the picker and
    // always forced first in displayedColumns regardless of stored order.
    // "Pinning" a column is just moving it to the front of the order list.
    const showColumnCustomizeDialog = ref(false)

    const columnPickerItems = computed(() =>
      currentColumns.value
        .filter((c) => c.name !== 'name')
        .map((c) => ({
          id: c.name,
          label: c.pickerLabel || c.label,
          icon: c.pickerIcon || 'view_column',
        }))
    )

    // Optional columns (hidden attributes) start hidden: they are visible only when listed
    // in playerTableShownOptionalColumns. Other columns are visible unless hidden.
    const optionalColumnIds = computed(() =>
      currentColumns.value.filter((c) => c.optional).map((c) => c.name)
    )
    const effectiveHiddenColumnIds = computed(() => {
      const shown = new Set(uiStore.playerTableShownOptionalColumns)
      return [
        ...uiStore.playerTableHiddenColumns,
        ...optionalColumnIds.value.filter((id) => !shown.has(id)),
      ]
    })
    const updateHiddenColumns = (ids) => {
      const hidden = new Set(ids)
      const optional = new Set(optionalColumnIds.value)
      uiStore.setPlayerTableHiddenColumns(ids.filter((id) => !optional.has(id)))
      // Keep opt-ins for optional columns not currently listed (e.g. another Dataset's).
      const keep = uiStore.playerTableShownOptionalColumns.filter((id) => !optional.has(id))
      uiStore.setPlayerTableShownOptionalColumns([
        ...keep,
        ...optionalColumnIds.value.filter((id) => !hidden.has(id)),
      ])
    }

    const displayedColumns = computed(() => {
      const nameCol = currentColumns.value.find((c) => c.name === 'name')
      const hidden = new Set(effectiveHiddenColumnIds.value)
      let trendCol = currentColumns.value.find((c) => c.isTrend && !hidden.has(c.name))
      const rest = currentColumns.value.filter((c) => c.name !== 'name' && !c.isTrend)
      const order = uiStore.playerTableColumnOrder

      let visible = rest.filter((c) => !hidden.has(c.name))
      if (order.length) {
        visible = [...visible].sort((a, b) => {
          const ai = order.indexOf(a.name)
          const bi = order.indexOf(b.name)
          return (
            (ai === -1 ? Number.POSITIVE_INFINITY : ai) -
            (bi === -1 ? Number.POSITIVE_INFINITY : bi)
          )
        })
      } else if ($q.screen.lt.sm) {
        // On a phone only the first columns are in view, so lead with the rating.
        visible = [...visible].sort((a, b) => (b.name === 'Overall') - (a.name === 'Overall'))
      }

      if (props.statColumns.length) {
        const filtered = new Set(props.statColumns.map((c) => c.name))
        const leading = props.statColumns.map((c) => ({
          ...(visible.find(({ name }) => name === c.name) || c),
          classes: 'filtered-stat',
          headerClasses: 'filtered-stat',
        }))
        visible = [...leading, ...visible.filter((c) => !filtered.has(c.name))]
      }

      // On a phone it leaves room for the rating.
      if (trendCol && $q.screen.lt.sm) trendCol = { ...trendCol, label: 'Trend', width: 60 }
      return fillColumnWidths([trendCol, nameCol, ...visible].filter(Boolean))
    })

    const resetColumnCustomization = () => {
      uiStore.setPlayerTableHiddenColumns([])
      uiStore.setPlayerTableShownOptionalColumns([])
      uiStore.setPlayerTableColumnOrder([])
    }

    const {
      getUnifiedRatingClass,
      getTotalStatsRatingClass,
      getMoneyClass,
      getValueScoreClass,
      onFlagError,
      formatDisplayCurrency,
      getDisplayValue: getOwnDisplayValue,
    } = usePlayerTableCells(
      () => props.isGoalkeeperView,
      () => props.currencySymbol
    )

    // The same object until the trends change, for the rows not to be drawn again.
    const trendByUid = computed(() => {
      const { end, players = {} } = props.trends ?? {}
      return new Map(Object.entries(players).map(([uid, values]) => [uid, { values, end }]))
    })
    const trendOf = (player) => trendByUid.value.get(String(uidOf(player)))
    const getDisplayValue = (player, column) =>
      column.isTrend ? trendOf(player) : getOwnDisplayValue(player, column)

    const contextMenu = ref(null)
    const sortField = ref(props.defaultSortField)
    const sortDirection = ref(props.defaultSortDirection)
    const rowsPerPageOptions = ref([10, 15, 20, 50, 0]) // Keep for internal logic, but selector is removed
    const maxPagesToShow = 7
    const pagination = ref({
      sortBy: props.defaultSortField,
      descending: props.defaultSortDirection === 'desc',
      page: 1,
      rowsPerPage: 50, // Default rows per page, even if selector is hidden
    })

    // Get current dataset ID - use prop first, then fallback to store
    const currentDatasetId = computed(() => props.datasetId || playerStore.currentDatasetId)

    watch(
      () => props.players,
      (_newPlayers, _oldPlayers) => {
        pagination.value.page = 1 // Reset to first page when player list changes
      },
      { deep: false }
    )

    const onPaginationUpdate = (newPagination) => {
      pagination.value = newPagination
    }

    // Apart, so that a column that comes or goes doesn't sort the players again.
    const sortKey = computed(() => getSortFieldKey(sortField.value || 'Overall'))
    const sortSpecification = computed(() => ({
      field: sortKey.value,
      direction: sortDirection.value,
      goalkeeper: props.isGoalkeeperView,
      ...(sortKey.value === 'trend' && { read: (player) => trendChange(trendOf(player)?.values) }),
    }))
    const {
      sortedPlayers: sortedHere,
      totalSortedCount: countHere,
      isSliced: isSlicedHere,
    } = usePlayerSorting(
      () => (props.served ? [] : props.players || []),
      sortSpecification,
      MAX_DISPLAY_PLAYERS
    )
    const sortedPlayers = computed(() => (props.served ? props.players : sortedHere.value))
    const isSliced = computed(() =>
      props.served ? props.served.total > props.players.length : isSlicedHere.value
    )
    const totalSortedCount = computed(() => props.served?.total ?? countHere.value)

    const pagesNumber = computed(() => {
      if (
        !sortedPlayers.value ||
        sortedPlayers.value.length === 0 ||
        pagination.value.rowsPerPage === 0
      ) {
        return 1
      }
      return Math.ceil(sortedPlayers.value.length / pagination.value.rowsPerPage)
    })

    const paginationTotalRows = computed(() => sortedPlayers.value.length)
    const paginationStartRow = computed(() => {
      if (paginationTotalRows.value === 0) return 0
      return (pagination.value.page - 1) * pagination.value.rowsPerPage + 1
    })
    const paginationEndRow = computed(() => {
      if (paginationTotalRows.value === 0) return 0
      if (pagination.value.rowsPerPage === 0) return paginationTotalRows.value
      return Math.min(
        pagination.value.page * pagination.value.rowsPerPage,
        paginationTotalRows.value
      )
    })

    onMounted(() => {
      if (sortField.value) {
        emit('update:sort', {
          key: getSortFieldKey(sortField.value),
          direction: sortDirection.value,
          isFifaStat: currentColumns.value.find((c) => c.name === sortField.value)?.isFifaStat,
          isOverallStat: currentColumns.value.find((c) => c.name === sortField.value)
            ?.isOverallStat,
          isValueScore: currentColumns.value.find((c) => c.name === sortField.value)?.isValueScore,
          displayField: sortField.value,
        })
      }
    })

    const onRequest = (requestProp) => {
      const { page, sortBy, descending } = requestProp.pagination
      pagination.value.page = page

      if (
        sortBy &&
        (sortField.value !== sortBy || sortDirection.value !== (descending ? 'desc' : 'asc'))
      ) {
        sortField.value = sortBy
        sortDirection.value = descending ? 'desc' : 'asc'
        pagination.value.sortBy = sortBy
        pagination.value.descending = descending

        emit('update:sort', {
          key: getSortFieldKey(sortField.value),
          direction: sortDirection.value,
          isFifaStat: currentColumns.value.find((c) => c.name === sortBy)?.isFifaStat,
          isOverallStat: currentColumns.value.find((c) => c.name === sortBy)?.isOverallStat,
          isValueScore: currentColumns.value.find((c) => c.name === sortBy)?.isValueScore,
          displayField: sortBy,
        })
      }
      emit('update:pagination', { ...pagination.value })
    }

    const onPageChange = (newPage) => {
      pagination.value.page = newPage
    }

    const onRowsPerPageChange = (newRowsPerPage) => {
      pagination.value.rowsPerPage = newRowsPerPage
      pagination.value.page = 1
    }

    const customSort = (rows) => {
      // The actual sorting is now done in the `sortedPlayers` computed property.
      // QTable's `sort-method` is still needed, but we just return the rows as they are
      // because our computed property `sortedPlayers` (bound to :rows) already handles it.
      return rows
    }

    const sortTable = (fieldName) => {
      const actualSortKey = getSortFieldKey(fieldName)
      let newDirection
      if (sortField.value === fieldName) {
        newDirection = sortDirection.value === 'asc' ? 'desc' : 'asc'
      } else {
        const colDef = currentColumns.value.find((c) => c.name === fieldName)
        if (
          colDef &&
          (colDef.isOverallStat || colDef.isFifaStat || colDef.isValueScore || colDef.isTrend)
        ) {
          newDirection = 'desc'
        } else {
          newDirection = 'asc'
        }
      }
      sortField.value = fieldName
      sortDirection.value = newDirection

      pagination.value.sortBy = fieldName
      pagination.value.descending = newDirection === 'desc'
      pagination.value.page = 1

      emit('update:sort', {
        key: actualSortKey,
        direction: newDirection,
        isFifaStat: currentColumns.value.find((c) => c.name === fieldName)?.isFifaStat,
        isOverallStat: currentColumns.value.find((c) => c.name === fieldName)?.isOverallStat,
        isValueScore: currentColumns.value.find((c) => c.name === fieldName)?.isValueScore,
        displayField: fieldName,
      })
    }

    const onRowClick = (player) => {
      emit('player-selected', player)
    }

    const onClubClick = (player) => {
      if (player.club && player.club.trim() !== '') {
        emit('team-selected', player.club)
      }
    }

    const onDivisionClick = (division) => {
      if (division && division.trim() !== '') {
        router.push({
          name: 'leagues',
          query: { league: division, datasetId: currentDatasetId.value },
        })
      }
    }

    const contextMenuPlayer = ref(null)

    const isPlayerInShortlist = (player) => {
      if (!player || !currentDatasetId.value) return false
      return shortlistStore.activeList?.items?.some(
        (item) =>
          item.playerRef.datasetId === currentDatasetId.value &&
          Number(item.playerRef.playerUid) === Number(player.uid ?? player.UID)
      )
    }

    const handleAddToShortlist = async () => {
      if (contextMenuPlayer.value && currentDatasetId.value) {
        const success = await shortlistStore.addPlayer(
          currentDatasetId.value,
          contextMenuPlayer.value,
          props.currencySymbol
        )
        if (success) {
          $q.notify({
            type: 'positive',
            message: `${contextMenuPlayer.value.name} added to Shortlist`,
            position: 'top',
            timeout: 2000,
          })
        } else {
          $q.notify({
            type: 'warning',
            message: `${contextMenuPlayer.value.name} is already in this Shortlist`,
            position: 'top',
            timeout: 2000,
          })
        }
      }
    }

    const handleRemoveFromShortlist = async () => {
      if (contextMenuPlayer.value && currentDatasetId.value && shortlistStore.activeList) {
        const item = shortlistStore.activeList.items.find(
          (candidate) =>
            candidate.playerRef.datasetId === currentDatasetId.value &&
            Number(candidate.playerRef.playerUid) ===
              Number(contextMenuPlayer.value.uid ?? contextMenuPlayer.value.UID)
        )
        if (item) {
          await shortlistStore.removeItem(item)
          $q.notify({
            type: 'positive',
            message: `${contextMenuPlayer.value.name} removed from Shortlist`,
            position: 'top',
            timeout: 2000,
          })
          if (props.showWishlistActions) {
            emit('remove-from-wishlist', contextMenuPlayer.value)
          }
        }
      }
    }

    const handlePlayerDetails = () => {
      if (contextMenuPlayer.value) {
        emit('player-selected', contextMenuPlayer.value)
      }
    }

    const handleWhyThisPlayer = () => {
      if (!contextMenuPlayer.value) return
      $q.notify({
        type: 'info',
        icon: 'help_outline',
        message: `${contextMenuPlayer.value.name}: ${explainPlayerMatch(props.matchFilters, contextMenuPlayer.value).join(' · ')}`,
        timeout: 7000,
        multiLine: true,
      })
    }

    const handleAddToComparison = () => {
      if (!contextMenuPlayer.value || !currentDatasetId.value) return
      const added = comparisonStore.addToComparison(currentDatasetId.value, contextMenuPlayer.value)
      if (added) {
        $q.notify({
          type: 'positive',
          message: `${contextMenuPlayer.value.name} added to comparison`,
          timeout: 1500,
        })
      } else if (
        comparisonStore.getCount(currentDatasetId.value) >= comparisonStore.MAX_COMPARISON_PLAYERS
      ) {
        $q.notify({ type: 'warning', message: 'Comparison is full (max 4 players)', timeout: 1500 })
      }
    }

    const handleRemoveFromComparison = () => {
      if (!contextMenuPlayer.value || !currentDatasetId.value) return
      comparisonStore.removeFromComparison(currentDatasetId.value, contextMenuPlayer.value)
      $q.notify({
        type: 'info',
        message: `${contextMenuPlayer.value.name} removed from comparison`,
        timeout: 1500,
      })
    }

    const onRightClick = (event, player) => {
      event.preventDefault()
      contextMenuPlayer.value = player
    }

    // The table stays mounted across filter and sort changes, so return it to the top itself.
    const tableRef = ref(null)
    watch(sortedPlayers, () => tableRef.value?.scrollTo(0), { flush: 'post' })

    // Selects the player that many rows further on (or back), and brings their row into view.
    // Pages call it for the arrow keys of the player dialog.
    const openBeside = async (player, step) => {
      const uid = String(uidOf(player))
      const index = sortedPlayers.value.findIndex((other) => String(uidOf(other)) === uid)
      const beside = index === -1 ? null : sortedPlayers.value[index + step]
      if (!beside) return
      emit('player-selected', beside)

      const { rowsPerPage } = pagination.value
      const page = rowsPerPage ? Math.floor((index + step) / rowsPerPage) + 1 : 1
      if (pagination.value.page !== page) pagination.value.page = page
      await nextTick()
      tableRef.value?.scrollTo(index + step - (page - 1) * rowsPerPage)
    }

    // When its row height changes, QTable scrolls to line up the first visible row and so hides
    // the header. Put the same place back in view once it has, which takes it a frame.
    let keptPlace = null // scroll position at a scale of 1, while a resize is settling
    let settleFrame
    watch(scale, (newScale, oldScale) => {
      const scroller = containerRef.value?.querySelector('.q-table__middle')
      if (!scroller) return
      keptPlace ??= scroller.scrollTop / oldScale
      cancelAnimationFrame(settleFrame)
      settleFrame = requestAnimationFrame(() => {
        settleFrame = requestAnimationFrame(() => {
          scroller.scrollTop = keptPlace * newScale
          keptPlace = null
        })
      })
    })
    onBeforeUnmount(() => cancelAnimationFrame(settleFrame))

    // Dynamic max values for gauge columns where the scale is data-relative (e.g. TotalStats)
    const maxTotalStats = computed(() => {
      if (props.served) return props.served.maxTotalStats || 1
      let max = 0
      for (const { totalStats } of props.players || []) {
        if (typeof totalStats === 'number' && totalStats > max) max = totalStats
      }
      return max || 1
    })
    // Depends only on the number, so every cell isn't re-rendered when it hasn't changed.
    const columnMaxValues = computed(() => ({ TotalStats: maxTotalStats.value }))

    return {
      qInstance: $q,
      containerRef,
      scale,
      tableRef,
      currentDatasetId,
      sortField,
      sortDirection,
      pagination,
      onPaginationUpdate,
      pagesNumber,
      rowsPerPageOptions,
      maxPagesToShow,
      currentColumns,
      sortedPlayers,
      getColumnLabel,
      getUnifiedRatingClass,
      getTotalStatsRatingClass,
      getMoneyClass,
      getValueScoreClass,
      onFlagError,
      onRequest,
      onPageChange,
      onRowsPerPageChange,
      customSort,
      sortTable,
      onRowClick,
      openBeside,
      onClubClick,
      formatDisplayCurrency,
      getDisplayValue,
      MAX_DISPLAY_PLAYERS,
      totalSortedCount,
      isSliced,
      paginationTotalRows,
      paginationStartRow,
      paginationEndRow,
      contextMenu,
      contextMenuPlayer,
      comparisonStore,
      isPlayerInShortlist,
      handleAddToShortlist,
      handleRemoveFromShortlist,
      handlePlayerDetails,
      handleWhyThisPlayer,
      handleAddToComparison,
      handleRemoveFromComparison,
      onRightClick,
      onDivisionClick,
      columnMaxValues,
      uiStore,
      virtualScrollItemSize,
      displayedColumns,
      showColumnCustomizeDialog,
      effectiveHiddenColumnIds,
      updateHiddenColumns,
      columnPickerItems,
      resetColumnCustomization,
    }
  },
}
</script>

<style lang="scss" scoped>
.player-data-table-container {
    background: transparent;
    
    // Ensure card sections have proper backgrounds
    .body--dark & {
        :deep(.q-card-section) {
            background: transparent !important;
            color: rgba(255, 255, 255, 0.9) !important;
        }
        
        :deep(.q-card-actions) {
            background: transparent !important;
            border-top: 1px solid rgba(255, 255, 255, 0.1) !important;
        }
    }
}

// Column widths are worked out from this container's width (utils/columnWidths.js).
:deep(.q-table__middle) {
    container-type: inline-size;
}

.table-controls-header {
    margin-bottom: 0.25rem;
    
    .sort-info-chip {
        background: var(--accent-soft);
        color: var(--accent);
        font-weight: 600;
        padding: 0.5rem 1rem;
        border-radius: 8px;
        border: 1px solid var(--accent-soft-strong);
    }
}

.player-q-table {
    background: var(--surface-card);
    border-radius: 12px;
    box-shadow: 0 4px 6px rgba(0, 0, 0, 0.07), 0 1px 3px rgba(0, 0, 0, 0.06);
    border: 1px solid rgba(0, 0, 0, 0.06);
    overflow: hidden;

    .body--dark & {
        border: 1px solid rgba(255, 255, 255, 0.1);
        box-shadow: 0 2px 12px rgba(0, 0, 0, 0.3);
    }
    
    .q-table__top {
        background: rgba(46, 116, 181, 0.03);
        border-bottom: 1px solid rgba(0, 0, 0, 0.06);
        
        .body--dark & {
            background: rgba(96, 165, 250, 0.05);
            border-bottom: 1px solid rgba(255, 255, 255, 0.1);
        }
    }
    
    .q-table__bottom {
        background: rgba(46, 116, 181, 0.02);
        border-top: 1px solid rgba(0, 0, 0, 0.06);
        
        .body--dark & {
            background: rgba(96, 165, 250, 0.03);
            border-top: 1px solid rgba(255, 255, 255, 0.1);
        }
    }
}

.no-players-card {
    background: var(--surface-card) !important;
    border: 1px solid var(--accent-soft-strong) !important;
    border-radius: 12px !important;
    box-shadow: 0 4px 6px rgba(0, 0, 0, 0.07), 0 1px 3px rgba(0, 0, 0, 0.06) !important;

    .body--dark & {
        border: 1px solid rgba(255, 255, 255, 0.1) !important;
        box-shadow: 0 2px 12px rgba(0, 0, 0, 0.3) !important;
    }

    .no-players-text {
        color: var(--text-secondary) !important;
        font-size: 1.1rem;
        font-weight: 500;
        margin: 0;
        
        .body--dark & {
            color: rgba(255, 255, 255, 0.7) !important;
        }
    }
}



@keyframes sortProgress {
    0% {
        transform: translateX(-100%);
    }
    100% {
        transform: translateX(100%);
    }
}

@keyframes gentlePulse {
    0%, 100% {
        transform: scale(1);
        opacity: 1;
    }
    50% {
        transform: scale(1.02);
        opacity: 0.9;
    }
}

@keyframes subtleGlow {
    0%, 100% {
        opacity: 1;
    }
    50% {
        opacity: 0.8;
    }
}

@keyframes shimmer {
    0% {
        transform: translateX(-100%);
    }
    100% {
        transform: translateX(100%);
    }
}

// The footer: Quasar sizes the page buttons and the rows-per-page menu in px.
:deep(.q-table__bottom) {
    min-height: calc(50px * var(--table-scale, 1));
    font-size: calc(12px * var(--table-scale, 1));

    .q-table__bottom-item,
    .q-field__native,
    .pagination-info {
        font-size: inherit;
    }

    .q-field__marginal {
        font-size: calc(24px * var(--table-scale, 1));
    }

    .q-pagination .q-btn {
        font-size: calc(14px * var(--table-scale, 1));
    }
}

:deep(.q-table__bottom .q-select .q-field__native),
:deep(.q-table__bottom .q-select .q-field__input) {
    .body--dark & {
        color: rgba(255, 255, 255, 0.9);
    }
}

/* Fixed table layout for consistent column widths */
.fixed-table {
    table-layout: fixed;
    width: 100%;
}

.fixed-table .q-table__top {
    border-bottom: 1px solid rgba(0, 0, 0, 0.12);
}

.body--dark .fixed-table .q-table__top {
    border-color: rgba(255, 255, 255, 0.12);
}

// Full-screen table enhancements
.full-screen-table {
    height: 100% !important;
    
    .q-table {
        height: 100% !important;
        display: flex;
        flex-direction: column;
    }
    
    .q-table__container {
        flex: 1 !important;
        height: 100% !important;
        overflow: hidden;
    }
    
    .q-table__middle {
        flex: 1 !important;
        height: 100% !important;
        overflow: hidden;
    }
    
    .q-virtual-scroll {
        height: 100% !important;
    }
}

.player-data-table-container {
    height: 100%;
    display: flex;
    flex-direction: column;
    
    .relative-position {
        flex: 1;
        height: 100%;
        overflow: hidden;
    }
}
</style>
