import { Notify } from 'quasar'
import { defineAsyncComponent } from 'vue'
import { useCardExportStore } from '../stores/cardExportStore'

const MAX_ATTEMPTS = 2
const RETRY_DELAY_MS = 1000

/**
 * CardExportBar, downloaded with the card renderer when the first squad card export starts.
 *
 * The bar is what runs the export, so if its code can't be downloaded (typically a tab left open
 * while a new version was deployed, whose old files are gone) the export has to be ended here:
 * otherwise nothing is shown and "Download cards" stays disabled until the page is reloaded.
 */
export function lazyCardExportBar(loader = () => import('../components/CardExportBar.vue')) {
  return defineAsyncComponent({
    loader,
    onError(_error, retry, fail, attempts) {
      if (attempts < MAX_ATTEMPTS) {
        setTimeout(retry, RETRY_DELAY_MS)
        return
      }
      useCardExportStore().clear()
      Notify.create({
        type: 'negative',
        message:
          "The card export couldn't start. FM-Dash may have been updated since you opened this page: reload it and try again.",
        position: 'top',
        timeout: 0,
        actions: [
          { label: 'Reload', color: 'white', handler: () => window.location.reload() },
          { icon: 'close', color: 'white', round: true, 'aria-label': 'Dismiss' },
        ],
      })
      fail()
    },
  })
}
