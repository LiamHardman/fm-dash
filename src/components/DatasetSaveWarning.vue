<template>
    <div v-if="visible" class="dataset-save-warning" role="alert">
        <q-icon name="warning" size="20px" />
        <span class="dataset-save-warning__text">
            This save could not be stored on the server. You can keep using it for now, but it will
            be lost when the server restarts. Download a copy, or import it again later.
        </span>
        <q-btn
            flat
            dense
            no-caps
            label="Download CSV"
            :loading="downloading"
            class="dataset-save-warning__download"
            @click="download"
        />
        <q-btn
            flat
            dense
            round
            icon="close"
            aria-label="Dismiss"
            class="dataset-save-warning__dismiss"
            @click="dismissedId = datasetId"
        />
    </div>
</template>

<script setup>
import { Notify } from 'quasar'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { usePlayerStore } from '../stores/playerStore'
import { useSaveImportStore } from '../stores/saveImportStore'
import { apiUrl } from '../utils/apiEndpoint'
import { exportPlayersToCSV } from '../utils/csvExport'

// An upload is answered before the server has stored it (src/api/dataset_saves.go). This
// follows the current dataset's save and warns when it fails.
const POLL_MS = 3000
const MAX_POLLS = 200

const playerStore = usePlayerStore()
const saveImport = useSaveImportStore()

const datasetId = computed(() => playerStore.currentDatasetId)
const failedId = ref(null)
const dismissedId = ref(null)
const downloading = ref(false)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const visible = computed(
  () =>
    !!datasetId.value && failedId.value === datasetId.value && dismissedId.value !== failedId.value
)

let timer = null
let generation = 0

async function fetchStatus(id) {
  try {
    const response = await fetch(apiUrl(`/api/dataset-status/${encodeURIComponent(id)}`))
    if (response.ok) return (await response.json()).status
    return response.status >= 500 ? 'pending' : 'unknown'
  } catch (_e) {
    return 'pending' // the network may come back
  }
}

async function poll(id, run, remaining) {
  const status = await fetchStatus(id)
  if (run !== generation) return
  failedId.value = status === 'failed' ? id : null
  if (status === 'pending' && remaining > 0) {
    timer = setTimeout(() => poll(id, run, remaining - 1), POLL_MS)
  }
}

function stop() {
  generation++
  clearTimeout(timer)
}

// completedVersion: a save import's full table replaces the squad under the same id.
watch(
  [datasetId, () => saveImport.completedVersion],
  ([id]) => {
    stop()
    failedId.value = null
    dismissedId.value = null
    if (id) poll(id, generation, MAX_POLLS)
  },
  { immediate: true }
)
onBeforeUnmount(stop)

// biome-ignore lint/correctness/noUnusedVariables: used in template
async function download() {
  downloading.value = true
  try {
    await exportPlayersToCSV(datasetId.value, 'csv')
  } catch (_e) {
    Notify.create({ type: 'negative', message: 'The download failed. Please try again.' })
  } finally {
    downloading.value = false
  }
}
</script>

<style lang="scss" scoped>
.dataset-save-warning {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 16px;
    background: #7a3e00;
    color: #fff;
    font-size: 0.875rem;
}

.dataset-save-warning__text {
    flex: 1;
}

.dataset-save-warning__download {
    white-space: nowrap;
}
</style>
