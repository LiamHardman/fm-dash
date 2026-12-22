import { useQuasar } from 'quasar'

// navigator.clipboard is missing on plain HTTP, where the old command still works.
async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    const textArea = document.createElement('textarea')
    textArea.value = text
    document.body.appendChild(textArea)
    textArea.select()
    document.execCommand('copy')
    textArea.remove()
  }
}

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
