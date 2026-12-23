<template>
    <button type="button" class="card-thumbnail" aria-label="Player card, card tools and club logo">
        <PlayerCards :key="logoVersion" v-bind="cardProps" :show-supporting-info="false" class="card-thumbnail__card" aria-hidden="true" />
        <q-menu v-model="isOpen" class="card-menu" :offset="[0, 6]">
            <div class="card-menu__content">
                <PlayerCards :key="logoVersion" ref="card" v-bind="cardProps" class="card-menu__card" />
                <button type="button" class="detail-button" @click="openCardGenerator">Card generator</button>
                <button type="button" class="detail-button" :disabled="isSaving" @click="saveCard">
                    {{ isSaving ? 'Saving…' : 'Save as PNG' }}
                </button>
                <ClubLogoCheck
                    v-if="uiStore.showLogoCorrections && club"
                    :club="club"
                    @change="$emit('logo-change')"
                />
            </div>
        </q-menu>
    </button>
</template>

<script setup>
import { useQuasar } from 'quasar'
import { computed, ref } from 'vue'
import { useUiStore } from '../../stores/uiStore'
import { downloadBlob } from '../../utils/downloadBlob'
import PlayerCards from '../PlayerCards.vue'
import ClubLogoCheck from './ClubLogoCheck.vue'

const props = defineProps({
  // The player as on their card, which may be a special edition.
  cardPlayer: { type: Object, required: true },
  club: { type: String, default: '' },
  currency: { type: String, required: true },
  datasetId: { type: String, default: null },
  // Changes when the club has another logo.
  logoVersion: { type: Number, required: true },
})
const emit = defineEmits(['open-card-generator', 'logo-change'])

const $q = useQuasar()
const uiStore = useUiStore()
const isOpen = ref(false)
const card = ref(null)
const isSaving = ref(false)

const cardProps = computed(() => ({
  player: props.cardPlayer,
  currencySymbol: props.currency,
  datasetId: props.datasetId,
  edition: props.cardPlayer.cardEdition,
  positionOverride: props.cardPlayer.totsDisplayPosition,
}))

function openCardGenerator() {
  isOpen.value = false
  emit('open-card-generator')
}

async function saveCard() {
  isSaving.value = true
  try {
    const name = props.cardPlayer.name.replace(/[^a-z0-9-_]+/gi, '_')
    downloadBlob(await card.value.exportPng(), `${name}.png`)
  } catch (error) {
    console.error('Error saving the card:', error)
    $q.notify({
      type: 'negative',
      message: error.message || 'Unable to save this card as PNG.',
      timeout: 2500,
    })
  } finally {
    isSaving.value = false
  }
}
</script>

<style lang="scss" scoped>
.card-thumbnail {
    flex: none;
    width: 58px;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: none;
    cursor: pointer;

    &:focus-visible {
        outline: 2px solid var(--accent);
        outline-offset: 2px;
    }

    &__card {
        width: 58px;
        pointer-events: none;
    }
}

.card-menu__content {
    display: grid;
    gap: 6px;
    width: 250px;
    padding: 16px;
    background: var(--surface-card);
    color: var(--text-primary);
}

.card-menu__card {
    width: 190px;
    margin: 0 auto 8px;
}
</style>
