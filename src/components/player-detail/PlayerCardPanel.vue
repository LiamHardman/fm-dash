<template>
    <div class="card-panel">
        <PlayerCards :key="logoVersion" ref="card" v-bind="cardProps" class="card-panel__card" />
        <div class="card-panel__tools">
            <button type="button" class="detail-button" @click="$emit('open-card-generator')">Card generator</button>
            <button type="button" class="detail-button" :disabled="isSaving" @click="saveCard">
                {{ isSaving ? 'Saving…' : 'Download Card' }}
            </button>
        </div>
        <button v-if="canGenerateImage" type="button" class="detail-button card-panel__generate" @click="$emit('generate-image')">
            Generate Dynamic Image
        </button>
        <ClubLogoCheck
            v-if="uiStore.showLogoCorrections && club"
            :club="club"
            :class="{ 'card-panel__hidden': hidesLogoCheck }"
            @change="$emit('logo-change')"
        />
    </div>
</template>

<script setup>
import { useQuasar } from 'quasar'
import { ref } from 'vue'
import { cardExtension } from '../../cards/image-format.mjs'
import { useUiStore } from '../../stores/uiStore'
import { downloadBlob } from '../../utils/downloadBlob'
import PlayerCards from '../PlayerCards.vue'
import ClubLogoCheck from './ClubLogoCheck.vue'

const props = defineProps({
  // The props of PlayerCards.
  cardProps: { type: Object, required: true },
  club: { type: String, default: '' },
  // Leaves its room empty.
  hidesLogoCheck: { type: Boolean, default: false },
  // Changes when the club has another logo.
  logoVersion: { type: Number, required: true },
  // Dynamic images belong to a player of a Dataset.
  canGenerateImage: { type: Boolean, default: false },
})
defineEmits(['open-card-generator', 'generate-image', 'logo-change'])

const $q = useQuasar()
const uiStore = useUiStore()
const card = ref(null)
const isSaving = ref(false)

async function saveCard() {
  isSaving.value = true
  try {
    const name = props.cardProps.player.name.replace(/[^a-z0-9-_]+/gi, '_')
    const blob = await card.value.exportCard()
    downloadBlob(blob, `${name}.${cardExtension(blob)}`)
  } catch (error) {
    console.error('Error downloading the card:', error)
    $q.notify({
      type: 'negative',
      message: error.message || 'Unable to download this card.',
      timeout: 2500,
    })
  } finally {
    isSaving.value = false
  }
}
</script>

<style lang="scss" scoped>
.card-panel {
    display: grid;
    justify-items: center;
    gap: 6px;

    &__card {
        width: var(--card-width, 190px);
    }

    &__generate.detail-button {
        padding: 4px 8px;
        font-size: 0.75rem;
    }

    &__hidden {
        visibility: hidden;
    }

    &__tools {
        display: flex;
        gap: 6px;

        .detail-button {
            padding: 4px 8px;
            font-size: 0.75rem;
        }
    }
}
</style>
