<template>
  <q-page class="shortlists-page">
    <div class="page-container">
      <PageHeader
        title="Shortlists"
        subtitle="The players you are after, and what you plan to pay for them."
        icon="playlist_add_check"
      >
        <template #actions>
          <ProfileBackupDialog />
          <q-btn flat icon="download" label="Export" @click="exportList" />
          <q-btn unelevated color="primary" icon="add" label="New shortlist" @click="openCreateDialog" />
        </template>
      </PageHeader>
      <ProfileSyncStatus :store="shortlistStore" />

      <q-card flat bordered class="list-toolbar q-mb-md">
        <q-select
          v-model="shortlistStore.activeListId"
          class="list-toolbar__list"
          :options="listOptions"
          emit-value
          map-options
          outlined
          dense
          label="Shortlist"
        />
        <q-select
          class="list-toolbar__unit"
          outlined
          dense
          label="Currency"
          :model-value="currency"
          :options="['USD', 'GBP', 'EUR', 'AUD', 'CAD', 'JPY', 'BRL', 'CHF']"
          @update:model-value="shortlistStore.updatePlanning({ currency: $event })"
        >
          <q-tooltip>Target amounts are in this currency. Changing it does not convert them.</q-tooltip>
        </q-select>
        <q-select
          class="list-toolbar__unit"
          outlined
          dense
          label="Wages per"
          :model-value="wagePeriod"
          :options="['week', 'month', 'year']"
          @update:model-value="shortlistStore.updatePlanning({ wagePeriod: $event })"
        >
          <q-tooltip>Target wages are for this period. Changing it does not convert them.</q-tooltip>
        </q-select>
        <div class="list-toolbar__actions">
          <q-btn flat round dense icon="edit" aria-label="Rename shortlist" @click="openRenameDialog">
            <q-tooltip>Rename</q-tooltip>
          </q-btn>
          <q-btn
            flat
            round
            dense
            icon="delete_outline"
            aria-label="Delete shortlist"
            :disable="shortlistStore.document.lists.length === 1"
            @click="confirmDelete"
          >
            <q-tooltip>Delete</q-tooltip>
          </q-btn>
        </div>
      </q-card>

      <EmptyState
        v-if="!activeItems.length"
        icon="playlist_add"
        title="This shortlist is empty"
        description="Right-click a player in a table, or press S while their details are open, to add them."
      >
        <template #actions>
          <q-btn
            unelevated
            color="primary"
            icon="search"
            label="Browse players"
            :to="currentDatasetId ? `/dataset/${currentDatasetId}` : '/save-import'"
          />
        </template>
      </EmptyState>

      <template v-else>
        <div class="summary-grid q-mb-md">
          <StatTile icon="groups" label="Targets" :value="activeItems.length" />
          <StatTile icon="account_balance_wallet" label="Target fees" :value="formatMoney(targetFeeTotal)" />
          <StatTile icon="payments" :label="`Target wages / ${wagePeriod}`" :value="formatMoney(targetWageTotal)" />
        </div>

        <div v-if="unavailable.length" class="notice" role="status">
          <q-icon name="warning_amber" size="sm" color="warning" />
          <span>
            {{ unavailable.length === 1 ? '1 player' : `${unavailable.length} players` }} could not be found. Your
            plans for them are kept.
          </span>
          <q-btn flat dense no-caps color="primary" label="Try again" @click="refreshReferences" />
        </div>
        <div v-if="fillable.length" class="notice">
          <q-icon name="payments" size="sm" color="primary" />
          <span>
            {{ fillable.length === 1 ? '1 target has' : `${fillable.length} targets have` }} no planned fee or wage.
          </span>
          <q-btn
            flat
            dense
            no-caps
            color="primary"
            label="Use current values"
            @click="shortlistStore.fillAmounts(fillable)"
          />
        </div>

        <section v-for="group in groupedItems" :key="group.value" class="status-section">
          <h2>{{ group.label }} <span>{{ group.items.length }}</span></h2>
          <q-card flat bordered class="status-section__targets">
            <ShortlistTarget
              v-for="entry in group.items"
              :key="entry.key"
              :entry="entry"
              :statuses="statusOptions"
              :currency="currency"
              :wage-period="wagePeriod"
              @open="openPlayer(entry)"
              @update="shortlistStore.updateItem(entry.item, $event)"
              @remove="shortlistStore.removeItem(entry.item)"
            />
          </q-card>
        </section>

        <div v-if="coverage.length" class="coverage">
          <span>Positions covered</span>
          <q-chip v-for="entry in coverage" :key="entry.position" dense outline color="primary">
            {{ entry.position }}: {{ entry.count }}
          </q-chip>
        </div>
      </template>

      <RecruitmentScenarios v-if="shortlistStore.loaded" :store="shortlistStore" :entries="entries" />
    </div>

    <PlayerDetailDialog
      :player="opened?.player ?? null"
      :show="showPlayer"
      :dataset-id="opened?.item.playerRef.datasetId"
      :currency-symbol="opened?.currencySymbol || '£'"
      :open-beside="openBeside"
      @close="showPlayer = false"
    />

    <q-dialog v-model="showListDialog">
      <q-card style="min-width: 320px">
        <q-card-section><div class="text-h6">{{ listDialogMode === 'create' ? 'New shortlist' : 'Rename shortlist' }}</div></q-card-section>
        <q-card-section class="q-pt-none"><q-input v-model="listName" outlined autofocus label="Name" @keyup.enter="submitListDialog" /></q-card-section>
        <q-card-actions align="right"><q-btn flat label="Cancel" v-close-popup /><q-btn unelevated color="primary" label="Save" :disable="!listName.trim()" @click="submitListDialog" /></q-card-actions>
      </q-card>
    </q-dialog>

    <q-dialog v-model="showDeleteDialog">
      <q-card style="min-width: 320px">
        <q-card-section><div class="text-h6">Delete shortlist?</div></q-card-section>
        <q-card-section class="q-pt-none">This removes the list and its recruitment planning metadata. It cannot be undone.</q-card-section>
        <q-card-actions align="right"><q-btn flat label="Cancel" v-close-popup /><q-btn flat color="negative" label="Delete" @click="deleteList" /></q-card-actions>
      </q-card>
    </q-dialog>
  </q-page>
</template>

<script>
import { computed, defineComponent, onMounted, ref, shallowRef } from 'vue'
import EmptyState from '../components/layout/EmptyState.vue'
import PageHeader from '../components/layout/PageHeader.vue'
import StatTile from '../components/layout/StatTile.vue'
import ProfileBackupDialog from '../components/ProfileBackupDialog.vue'
import ProfileSyncStatus from '../components/ProfileSyncStatus.vue'
import RecruitmentScenarios from '../components/RecruitmentScenarios.vue'
import ShortlistTarget from '../components/shortlist/ShortlistTarget.vue'
import { playerReferenceKey, usePlayerReferences } from '../composables/usePlayerReferences'
import { usePlayerStore } from '../stores/playerStore'
import { useShortlistStore } from '../stores/shortlistStore'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '../utils/lazyDialog'
import { adoptCurrency, currentAmounts } from '../utils/shortlistAmounts'

const statusOptions = [
  { label: 'Watching', value: 'watching' },
  { label: 'Scouting', value: 'scouting' },
  { label: 'Bid planned', value: 'bid_planned' },
  { label: 'Signed', value: 'signed' },
  { label: 'Not pursuing', value: 'not_pursuing' },
]
const PRIORITY_ORDER = ['high', 'medium', 'low']
const includedInBudget = new Set(['watching', 'scouting', 'bid_planned'])

export default defineComponent({
  name: 'ShortlistsPage',
  components: {
    ProfileSyncStatus,
    RecruitmentScenarios,
    ProfileBackupDialog,
    EmptyState,
    PageHeader,
    PlayerDetailDialog,
    ShortlistTarget,
    StatTile,
  },
  setup() {
    const playerStore = usePlayerStore()
    const shortlistStore = useShortlistStore()
    const showListDialog = ref(false)
    const showDeleteDialog = ref(false)
    const listDialogMode = ref('create')
    const listName = ref('')
    const currentDatasetId = computed(() => playerStore.currentDatasetId)
    const activeItems = computed(() => shortlistStore.activeList?.items || [])
    const { resolved, refresh: refreshReferences } = usePlayerReferences(() =>
      activeItems.value.map((item) => item.playerRef)
    )
    const entries = computed(() =>
      activeItems.value.map((item) => {
        const key = playerReferenceKey(item.playerRef)
        const live = resolved.value.get(key)
        return {
          item,
          key,
          state: live?.state || 'loading',
          player: live?.player || null,
          currencySymbol: live?.currencySymbol || '',
        }
      })
    )
    const groupedItems = computed(() =>
      statusOptions
        .map((status) => ({
          ...status,
          items: entries.value
            .filter((entry) => entry.item.status === status.value)
            .sort(
              (a, b) =>
                PRIORITY_ORDER.indexOf(a.item.priority) - PRIORITY_ORDER.indexOf(b.item.priority)
            ),
        }))
        .filter((group) => group.items.length)
    )
    const unavailable = computed(() =>
      entries.value.filter((entry) => !entry.player && entry.state !== 'loading')
    )
    const currency = computed(() => shortlistStore.activeList?.currency || 'USD')
    const wagePeriod = computed(() => shortlistStore.activeList?.wagePeriod || 'week')
    // Targets without any amounts that the save has a value or wage for, in the list's currency.
    const fillable = computed(() =>
      entries.value.filter(({ item, player, currencySymbol }) => {
        if (!player || !includedInBudget.has(item.status)) return false
        if (item.targetFee || item.targetWage) return false
        const list = { ...shortlistStore.activeList }
        adoptCurrency(list, currencySymbol)
        const now = currentAmounts(player, currencySymbol, list)
        return now.targetFee > 0 || now.targetWage > 0
      })
    )
    const budgetItems = computed(() =>
      activeItems.value.filter((item) => includedInBudget.has(item.status))
    )
    const targetFeeTotal = computed(() =>
      budgetItems.value.reduce((total, item) => total + Number(item.targetFee || 0), 0)
    )
    const targetWageTotal = computed(() =>
      budgetItems.value.reduce((total, item) => total + Number(item.targetWage || 0), 0)
    )
    const coverage = computed(() => {
      const counts = new Map()
      for (const entry of entries.value) {
        if (!entry.player || !includedInBudget.has(entry.item.status)) continue
        for (const position of new Set(entry.player.parsedPositions || []))
          counts.set(position, (counts.get(position) || 0) + 1)
      }
      return [...counts.entries()].map(([position, count]) => ({ position, count }))
    })
    const listOptions = computed(() =>
      shortlistStore.document.lists.map((list) => ({ label: list.name, value: list.id }))
    )

    onMounted(() => shortlistStore.load().catch(() => {}))

    const openedKey = shallowRef('')
    const showPlayer = ref(false)
    const opened = computed(() => entries.value.find((entry) => entry.key === openedKey.value))
    const openPlayer = (entry) => {
      openedKey.value = entry.key
      showPlayer.value = true
    }
    // The arrow keys go through the players in the order on the page.
    const openBeside = (step) => {
      const shown = groupedItems.value.flatMap((group) => group.items).filter((e) => e.player)
      const beside = shown[shown.findIndex((entry) => entry.key === openedKey.value) + step]
      if (beside) openedKey.value = beside.key
    }
    const openCreateDialog = () => {
      listDialogMode.value = 'create'
      listName.value = ''
      showListDialog.value = true
    }
    const openRenameDialog = () => {
      listDialogMode.value = 'rename'
      listName.value = shortlistStore.activeList?.name || ''
      showListDialog.value = true
    }
    const submitListDialog = async () => {
      if (listDialogMode.value === 'create') await shortlistStore.createList(listName.value)
      else await shortlistStore.renameActiveList(listName.value)
      showListDialog.value = false
    }
    const confirmDelete = () => {
      showDeleteDialog.value = true
    }
    const deleteList = async () => {
      await shortlistStore.deleteActiveList()
      showDeleteDialog.value = false
    }
    const formatMoney = (value) =>
      new Intl.NumberFormat(undefined, {
        style: 'currency',
        currency: currency.value,
        maximumFractionDigits: 0,
      }).format(value || 0)
    const csvCell = (value) => `"${String(value ?? '').replaceAll('"', '""')}"`
    const exportList = () => {
      const rows = [
        [
          'Player',
          'Status',
          'Priority',
          'Target fee',
          'Target wage',
          'Currency',
          'Wage period',
          'Tags',
          'Notes',
        ],
      ]
      for (const entry of entries.value) {
        rows.push([
          entry.player?.name || 'Player unavailable',
          entry.item.status,
          entry.item.priority,
          entry.item.targetFee,
          entry.item.targetWage,
          currency.value,
          wagePeriod.value,
          entry.item.tags.join(', '),
          entry.item.notes,
        ])
      }
      const link = document.createElement('a')
      link.href = URL.createObjectURL(
        new Blob([rows.map((row) => row.map(csvCell).join(',')).join('\n')], { type: 'text/csv' })
      )
      link.download = `${shortlistStore.activeList?.name || 'shortlist'}.csv`
      link.click()
      URL.revokeObjectURL(link.href)
    }

    return {
      shortlistStore,
      entries,
      refreshReferences,
      currentDatasetId,
      activeItems,
      groupedItems,
      unavailable,
      fillable,
      currency,
      wagePeriod,
      opened,
      showPlayer,
      openPlayer,
      openBeside,
      targetFeeTotal,
      targetWageTotal,
      coverage,
      listOptions,
      statusOptions,
      showListDialog,
      showDeleteDialog,
      listDialogMode,
      listName,
      openCreateDialog,
      openRenameDialog,
      submitListDialog,
      confirmDelete,
      deleteList,
      formatMoney,
      exportList,
    }
  },
})
</script>

<style lang="scss" scoped>
.shortlists-page { min-height: 100vh; }
.page-container { max-width: var(--content-max-width); margin: 0 auto; padding: var(--page-gutter); }
.list-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 0.75rem; padding: 0.75rem; background: var(--surface-card); }
.list-toolbar__list { flex: 1 1 220px; }
.list-toolbar__unit { flex: 0 1 130px; }
.list-toolbar__actions { display: flex; }
.summary-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: var(--section-gap); }
.notice {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  margin-bottom: 0.5rem;
  padding: 0.4rem 0.75rem;
  border: 1px solid var(--surface-border-strong);
  border-radius: var(--radius-sm);
  background: var(--surface-card);
  color: var(--text-primary);
}
.status-section { margin-top: 1.25rem; }
.status-section h2 { margin: 0 0 0.4rem; font-size: 1rem; font-weight: 600; line-height: 1.5; color: var(--text-primary); }
.status-section h2 span { color: var(--text-secondary); font-weight: 400; }
.status-section__targets { background: var(--surface-card); }
.coverage { display: flex; flex-wrap: wrap; align-items: center; gap: 0.25rem; margin-top: 1rem; color: var(--text-secondary); }
@media (max-width: 600px) { .page-container { padding: var(--page-gutter-sm); } }
</style>
