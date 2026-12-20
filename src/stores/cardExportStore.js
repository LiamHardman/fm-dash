import { defineStore } from 'pinia'
import { computed, shallowRef } from 'vue'

// The squad card export in progress, if any. CardExportBar (mounted once, in App.vue) runs it,
// so it carries on while the user moves around the app.
export const useCardExportStore = defineStore('cardExport', () => {
  // { players, zipName, datasetId, currencySymbol } while an export is running or reporting.
  const job = shallowRef(null)
  const active = computed(() => Boolean(job.value))
  const start = (request) => {
    if (job.value || !request?.players?.length) return false
    job.value = { ...request, players: [...request.players] }
    return true
  }
  const clear = () => {
    job.value = null
  }
  return { job, active, start, clear }
})
