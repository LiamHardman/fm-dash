import { ref, shallowRef } from 'vue'

/**
 * Loads something again whenever asked, keeping only what the latest request gave.
 * @param {Function} fetchValue
 */
export function useLatest(fetchValue) {
  const value = shallowRef(null)
  const error = ref(null)
  const isLoading = ref(false)
  let latest = 0

  async function load({ keepOld = false } = {}) {
    const request = ++latest
    if (!keepOld) value.value = null
    error.value = null
    isLoading.value = true
    try {
      const loaded = await fetchValue()
      if (request === latest) value.value = loaded
    } catch (reason) {
      if (request !== latest) return
      value.value = null
      error.value = reason.message
    } finally {
      if (request === latest) isLoading.value = false
    }
  }
  function clear() {
    latest++
    value.value = null
    error.value = null
    isLoading.value = false
  }
  return { value, error, isLoading, load, clear }
}
