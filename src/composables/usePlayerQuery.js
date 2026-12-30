import { onScopeDispose, ref, shallowRef, toValue, watch } from 'vue'

// Long enough to skip the steps in between while a slider moves.
const PAUSE = 80
// Most answers are sooner, and a spinner that comes and goes would only flicker.
const PATIENCE = 250

/**
 * The answer to a request that changes, such as the players for the current filters. The last
 * answer stays until the next one, and only the answer to the last request counts.
 * @param {Function} request getter: what to ask, as plain data; null for nothing
 * @param {(request: Object, options: { signal: AbortSignal }) => Promise} ask
 * @returns `result` null until the first answer; `isSlow` while it is worth telling the user
 *   to wait; `error` the message of a failed last request
 */
export function usePlayerQuery(request, ask) {
  const result = shallowRef(null)
  const error = ref('')
  const isSlow = ref(false)
  let controller = null
  let pause
  let patience

  function stop() {
    controller?.abort()
    controller = null
    clearTimeout(pause)
    clearTimeout(patience)
    isSlow.value = false
  }

  async function load() {
    stop()
    const own = new AbortController()
    controller = own
    error.value = ''
    patience = setTimeout(() => {
      isSlow.value = true
    }, PATIENCE)
    try {
      const answer = await ask(toValue(request), { signal: own.signal })
      if (controller === own) result.value = answer
    } catch (reason) {
      if (controller === own) error.value = reason.message || 'Unknown server error'
    } finally {
      if (controller === own) stop()
    }
  }

  watch(
    () => JSON.stringify(toValue(request)),
    (text) => {
      stop()
      if (text === 'null') {
        result.value = null
        error.value = ''
      } else if (result.value) pause = setTimeout(load, PAUSE)
      else load()
    },
    { immediate: true }
  )
  onScopeDispose(stop)

  return { result, error, isSlow, reload: load }
}
