/** Copies text to the clipboard. */
export async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    // navigator.clipboard is missing on plain HTTP, where the old command still works.
    const textArea = document.createElement('textarea')
    textArea.value = text
    document.body.appendChild(textArea)
    textArea.select()
    document.execCommand('copy')
    textArea.remove()
  }
}
