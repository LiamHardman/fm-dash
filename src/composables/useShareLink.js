import { useQuasar } from 'quasar'
import { copyText } from '../utils/copyText'

/** Returns a function that copies a link to `path` on this site and tells the user so. */
export function useShareLink() {
  const $q = useQuasar()
  return async (path, message = 'Link copied to clipboard!') => {
    await copyText(`${window.location.origin}${path}`)
    $q.notify({
      message,
      color: 'positive',
      icon: 'check_circle',
      position: 'top',
      timeout: 2000,
    })
  }
}
