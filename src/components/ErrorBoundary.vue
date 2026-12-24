<template>
  <div v-if="error" class="error-boundary">
    <div class="error-boundary__container">
      <q-icon 
        name="error_outline" 
        size="48px" 
        color="negative"
        class="error-boundary__icon"
      />
      <h3 class="error-boundary__title">
        {{ title }}
      </h3>
      <p class="error-boundary__message">
        {{ message }}
      </p>
      <p class="error-boundary__context">{{ contextSummary }}</p>
      <div class="error-boundary__actions">
        <q-btn
          v-if="needsReload"
          @click="reloadPage"
          color="primary"
          outline
          label="Reload"
          icon="refresh"
        />
        <q-btn
          v-else
          @click="handleRetry"
          color="primary"
          outline
          label="Try Again"
          icon="refresh"
        />
        <q-btn @click="goToRecovery" color="secondary" outline label="Back to upload" icon="upload_file" />
        <q-btn
          v-if="showDetails && error"
          @click="showErrorDetails = !showErrorDetails"
          color="grey"
          flat
          :label="showErrorDetails ? 'Hide Details' : 'Show Details'"
          :icon="showErrorDetails ? 'expand_less' : 'expand_more'"
        />
      </div>
      <div v-if="showErrorDetails && error" class="error-boundary__details">
        <q-expansion-item
          label="Error Details"
          icon="bug_report"
          header-class="text-negative"
        >
          <div class="error-boundary__error-content">
            <pre>{{ errorDetails }}</pre>
          </div>
        </q-expansion-item>
      </div>
    </div>
  </div>
  <div v-else :key="retryKey"><slot /></div>
</template>

<script setup>
import { computed, onErrorCaptured, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { isChunkLoadError } from '../utils/chunkLoadError'

const route = useRoute()
const router = useRouter()
const error = ref(null)
const showErrorDetails = ref(false)
const retryKey = ref(0)
// Trying again would only ask for the same missing file.
const needsReload = computed(() => isChunkLoadError(error.value))
// biome-ignore lint/correctness/noUnusedVariables: used in template
const title = computed(() => 'This view needs a refresh')
const message = computed(() =>
  needsReload.value
    ? "This feature couldn't be downloaded. FM-Dash may have been updated since you opened this page: reload it and try again."
    : error.value?.message || 'Something went wrong while loading this feature.'
)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const showDetails = computed(() => import.meta.env.DEV)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const contextSummary = computed(
  () => `Feature: ${String(route.name || 'page')} · Route: ${route.fullPath}`
)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const errorDetails = computed(() =>
  JSON.stringify(
    {
      feature: route.name || 'page',
      route: route.fullPath,
      datasetSize: document.querySelectorAll('[data-player-row]').length || 'unknown',
      message: error.value?.message || message.value,
    },
    null,
    2
  )
)
// biome-ignore lint/correctness/noUnusedVariables: used in template
function handleRetry() {
  error.value = null
  showErrorDetails.value = false
  retryKey.value += 1
}
// biome-ignore lint/correctness/noUnusedVariables: used in template
function reloadPage() {
  window.location.reload()
}
// biome-ignore lint/correctness/noUnusedVariables: used in template
function goToRecovery() {
  error.value = null
  router.push('/save-import')
}
onErrorCaptured((caught) => {
  error.value = caught
  return false
})
</script>

<style scoped>
.error-boundary {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 2rem;
  min-height: 200px;
}

.error-boundary__container {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1rem;
  max-width: 500px;
  text-align: center;
}

.error-boundary__icon {
  opacity: 0.7;
}

.error-boundary__title {
  margin: 0;
  font-size: 1.25rem;
  font-weight: 600;
  color: var(--q-color-negative);
}

.error-boundary__message {
  margin: 0;
  color: var(--q-color-grey-7);
  line-height: 1.5;
}

.error-boundary__actions {
  display: flex;
  gap: 0.5rem;
  flex-wrap: wrap;
  justify-content: center;
}

.error-boundary__details {
  width: 100%;
  margin-top: 1rem;
}

.error-boundary__error-content {
  background: var(--q-color-grey-1);
  border-radius: 4px;
  padding: 1rem;
  font-family: monospace;
  font-size: 0.75rem;
  text-align: left;
  overflow-x: auto;
  max-height: 300px;
  overflow-y: auto;
}

.error-boundary__error-content pre {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
}
</style>
