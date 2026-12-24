import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useUiStore } from '../stores/uiStore'
import { tableScale } from '../utils/tableScale'

/**
 * Tracks tableScale() for the element in `elementRef` as it or the window is resized, adjusted
 * by the table size from the settings.
 */
export function useTableScale(elementRef) {
  const uiStore = useUiStore()
  const screenScale = ref(1)
  let observer

  const update = () => {
    const width = elementRef.value?.clientWidth
    // No width while hidden, e.g. in a background tab: keep the last scale.
    if (width) screenScale.value = tableScale(width, window.innerHeight)
  }

  onMounted(() => {
    update()
    window.addEventListener('resize', update)
    if (typeof ResizeObserver === 'undefined') return
    observer = new ResizeObserver(update)
    observer.observe(elementRef.value)
  })
  onBeforeUnmount(() => {
    window.removeEventListener('resize', update)
    observer?.disconnect()
  })

  return computed(() => Number(((screenScale.value * uiStore.playerTableSize) / 100).toFixed(3)))
}
