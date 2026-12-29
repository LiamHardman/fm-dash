// The dynamic image of the player a dialog is showing. Reading it is automatic; generating one
// happens only through generate().

import { computed, ref, watch } from 'vue'
import {
  fetchPlayerImage,
  generatePlayerImage,
  playerImageUrl,
} from '../services/playerImageService'
import { usePlayerImageStore } from '../stores/playerImageStore'
import { useUiStore } from '../stores/uiStore'
import { llmRequestHeaders } from '../utils/llmHeaders'

/**
 * @param {() => string|null} datasetId
 * @param {() => string|number|undefined} uid
 */
export function usePlayerImage(datasetId, uid) {
  const uiStore = useUiStore()
  const imageStore = usePlayerImageStore()
  const info = ref(null) // the server's answer: image, nationality, appearance, poses
  const loadError = ref('')
  const generateError = ref('')
  const generatingKey = ref('')

  const key = computed(() => (datasetId() && uid() ? `${datasetId()}/${uid()}` : ''))
  const image = computed(() => info.value?.image ?? null)
  const imageUrl = computed(() => playerImageUrl(image.value))
  const isGenerating = computed(() => !!key.value && generatingKey.value === key.value)

  async function load() {
    const wanted = key.value
    loadError.value = ''
    if (!wanted) return
    try {
      const dataset = datasetId()
      const result = await fetchPlayerImage(dataset, uid())
      imageStore.add(dataset, result.image)
      if (wanted === key.value) info.value = result
    } catch (error) {
      if (wanted === key.value) loadError.value = error.message
    }
  }

  watch(
    key,
    () => {
      info.value = null
      generateError.value = ''
      load()
    },
    { immediate: true }
  )

  /** @returns {Promise<boolean>} whether the player now has a new image */
  async function generate(options) {
    const wanted = key.value
    if (!wanted || generatingKey.value) return false
    generatingKey.value = wanted
    generateError.value = ''
    try {
      const dataset = datasetId()
      const result = await generatePlayerImage(dataset, uid(), options, llmRequestHeaders(uiStore))
      // Every card of the player shows it, not only this dialog's.
      imageStore.add(dataset, result.image)
      // The user may have moved on to another player, whose image this is not.
      if (wanted === key.value) info.value = result
      return true
    } catch (error) {
      if (wanted === key.value) {
        generateError.value = error.message
        // Made elsewhere since this page loaded: show it, and ask before replacing it.
        if (error.code === 'player_image_exists') await load()
      }
      return false
    } finally {
      generatingKey.value = ''
    }
  }

  return { info, image, imageUrl, loadError, generateError, isGenerating, load, generate }
}
