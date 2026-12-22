import { defineAsyncComponent, defineComponent, h, ref } from 'vue'

/**
 * A dialog whose code is downloaded the first time it opens. Use it in place of the component:
 * props, listeners and slots are passed through.
 *
 * @param {string} name - Name of the wrapped component (used by devtools and test stubs)
 * @param {() => Promise} loader - `() => import('./Dialog.vue')`
 * @param {string} openProp - The prop that opens the dialog
 */
export function lazyDialog(name, loader, openProp = 'show') {
  const Dialog = defineAsyncComponent(loader)
  return defineComponent({
    name,
    inheritAttrs: false,
    setup(_props, { attrs, slots }) {
      const opened = ref(false)
      return () => {
        const open = attrs[openProp]
        if (open || open === '') opened.value = true
        // Once opened it stays mounted, so that it can animate shut and keep its state.
        return opened.value ? h(Dialog, attrs, slots) : null
      }
    },
  })
}

export const LazyPlayerDetailDialog = lazyDialog(
  'PlayerDetailDialog',
  () => import('../components/PlayerDetailDialog.vue')
)
