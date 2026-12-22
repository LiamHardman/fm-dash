import { useQuasar } from 'quasar'
import { computed } from 'vue'

/** The props that give a q-select the look of the app in the current theme. */
export function useSelectStyle() {
  const $q = useQuasar()
  return computed(() => ({
    outlined: true,
    dense: true,
    labelColor: $q.dark.isActive ? 'grey-4' : '',
    popupContentClass: $q.dark.isActive ? 'bg-grey-8 text-white' : 'bg-white text-dark',
  }))
}
