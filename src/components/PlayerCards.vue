<script setup>
import { computed, nextTick, ref, useId, watch } from 'vue'
// biome-ignore lint/correctness/noUnusedImports: used in template
import PlayerCard from '../cards/PlayerCard.vue'
import { playerFaceUrl as faceUrl } from '../services/playerImageService'
import { fetchFullPlayerStats } from '../services/playerService'
import { usePlayerImageStore } from '../stores/playerImageStore'
import { useUiStore } from '../stores/uiStore'
import { mapPlayerCard, selectPlayerCardEdition } from '../utils/playerCardMapper'

const props = defineProps({
  player: { type: Object, required: true },
  currencySymbol: { type: String, default: '\u00a3' },
  clubImageUrl: { type: String, default: null },
  nationFlagUrl: { type: String, default: null },
  playerFaceUrl: { type: String, default: null },
  datasetId: { type: String, default: null },
  // For a card without datasetId, which would load details and dynamic images.
  faceDatasetId: { type: String, default: null },
  selectedRole: { type: String, default: null },
  positionOverride: { type: String, default: null },
  edition: { type: String, default: null },
  rare: { type: Boolean, default: undefined },
  baseEdition: { type: String, default: null },
  playstylePlus: { type: String, default: undefined },
  portraitMode: { type: String, default: 'cutout' },
  showSupportingInfo: { type: Boolean, default: true },
  interactive: { type: Boolean, default: false },
  exportOnly: { type: Boolean, default: false },
})
// biome-ignore lint/correctness/noUnusedVariables: used in template
const emit = defineEmits(['click', 'loaded', 'error'])
const uiStore = useUiStore()
const imageStore = usePlayerImageStore()
const card = ref(null)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const idPrefix = `fm-card-${useId().replace(/[^a-z0-9_-]/gi, '-')}`
const detail = ref(null)
const clubLogo = ref('')
const pendingData = new Set()
watch(
  () => [props.datasetId, props.player.uid || props.player.UID, props.selectedRole],
  async (_, __, onCleanup) => {
    let active = true
    onCleanup(() => {
      active = false
    })
    detail.value = null
    const uid = props.player.uid || props.player.UID
    if (
      !props.datasetId ||
      !uid ||
      (props.player.nationalityIso &&
        (!props.selectedRole || props.player.roleSpecificOveralls) &&
        (props.playstylePlus != null ||
          props.player.playstylePlus != null ||
          props.player.playstyle_plus != null ||
          [
            props.player.numericAttributes,
            props.player.numeric_attributes,
            props.player.attributes,
          ].some((attributes) => attributes && Object.keys(attributes).length > 0)))
    )
      return
    const request = fetchFullPlayerStats(props.datasetId, uid)
    pendingData.add(request)
    try {
      const result = await request
      if (active) detail.value = result.data?.player || null
    } catch {
      /* The supplied player remains usable if detail loading fails. */
    } finally {
      pendingData.delete(request)
    }
  },
  { immediate: true }
)
watch(
  () => [props.player.club, props.clubImageUrl, uiStore.showLogos],
  async (_, __, onCleanup) => {
    let active = true
    onCleanup(() => {
      active = false
    })
    clubLogo.value = ''
    if (
      props.clubImageUrl ||
      props.player.clubImageUrl ||
      !uiStore.showLogos ||
      !props.player.club ||
      props.player.club === '-'
    )
      return
    const club = props.player.club
    const request = import('../composables/useTeamLogosBackend').then(({ useTeamLogosBackend }) =>
      useTeamLogosBackend().getTeamLogoUrl(club)
    )
    pendingData.add(request)
    try {
      const url = await request
      if (active) clubLogo.value = url || ''
    } catch {
      /* A missing badge uses the club code tile. */
    } finally {
      pendingData.delete(request)
    }
  },
  { immediate: true }
)
// Which players have a dynamic image. Asked once for the whole Dataset, whatever the number of cards.
watch(
  () => props.datasetId,
  async (datasetId) => {
    if (!datasetId) return
    const request = imageStore.load(datasetId)
    pendingData.add(request)
    await request
    pendingData.delete(request)
  },
  { immediate: true }
)
const mappedPlayer = computed(() =>
  mapPlayerCard(
    {
      ...detail.value,
      ...Object.fromEntries(Object.entries(props.player).filter(([, value]) => value != null)),
      roleSpecificOveralls: props.player.roleSpecificOveralls || detail.value?.roleSpecificOveralls,
      attributes: { ...detail.value?.attributes, ...props.player.attributes },
      numeric_attributes: {
        ...detail.value?.numeric_attributes,
        ...props.player.numeric_attributes,
      },
      numericAttributes: { ...detail.value?.numericAttributes, ...props.player.numericAttributes },
    },
    {
      ...props,
      clubImageUrl: props.clubImageUrl || props.player.clubImageUrl || clubLogo.value,
      useStatSummaryForOverall: uiStore.useStatSummaryForOverall,
    }
  )
)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const appearance = computed(() => selectPlayerCardEdition(props.player, mappedPlayer.value, props))
// biome-ignore lint/correctness/noUnusedVariables: used in template
const portrait = computed(() => {
  if (props.playerFaceUrl) return props.playerFaceUrl
  const uid = props.player.UID || props.player.uid
  const dynamicImage = props.datasetId && uid && imageStore.urlOf(props.datasetId, uid)
  if (dynamicImage) return dynamicImage
  if (!uiStore.showFaces) return ''
  return uid ? faceUrl(props.player, props.datasetId || props.faceDatasetId) : ''
})
/** The card as an image Blob, in the format and quality chosen in the settings. */
async function exportCard({ scale = 1 } = {}) {
  await nextTick()
  while (pendingData.size) {
    await Promise.allSettled([...pendingData])
    await nextTick()
  }
  if (!card.value) throw new Error('The card is not ready to export.')
  return card.value.exportCard({
    scale,
    format: uiStore.cardFormat,
    quality: uiStore.cardQuality,
  })
}
defineExpose({ exportCard })
</script>

<template>
  <PlayerCard ref="card" class="fm-player-card" :player="mappedPlayer" v-bind="appearance"
    :id-prefix="idPrefix" :portrait="portrait" :portrait-mode="portraitMode"
    :show-supporting-info="showSupportingInfo" :interactive="interactive"
    :export-only="exportOnly"
    @activate="emit('click', props.player)" @loaded="emit('loaded', $event)" @error="emit('error', $event)" />
</template>

<style scoped>
.fm-player-card { width: 280px; max-width: 100%; flex-shrink: 0; }
</style>
