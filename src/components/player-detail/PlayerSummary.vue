<template>
    <div>
        <div class="summary-card">
            <PlayerCards
                :key="logoVersion"
                ref="card"
                :player="cardPlayer"
                :currency-symbol="currencySymbol"
                :dataset-id="datasetId"
                :edition="cardPlayer.cardEdition"
                :position-override="cardPlayer.totsDisplayPosition"
                class="summary-card__card"
            />
            <div class="row justify-center q-gutter-sm">
                <q-btn
                    outline
                    dense
                    icon="badge"
                    label="Card Generator"
                    color="secondary"
                    @click="$emit('open-card-generator')"
                />
                <q-btn
                    outline
                    dense
                    icon="download"
                    label="Save as PNG"
                    color="secondary"
                    :loading="isSaving"
                    @click="saveCard"
                />
            </div>
            <ClubLogoCheck
                v-if="uiStore.showLogoCorrections && club"
                :club="club"
                @change="$emit('logo-change')"
            />
        </div>

        <ProsCons
            v-if="player.performancePercentiles"
            :player="player"
            :selected-comparison-group="comparisonGroup"
        />
    </div>
</template>

<script setup>
import { useQuasar } from 'quasar'
import { ref } from 'vue'
import { useUiStore } from '../../stores/uiStore'
import { downloadBlob } from '../../utils/downloadBlob'
import PlayerCards from '../PlayerCards.vue'
import ProsCons from '../ProsCons.vue'
import ClubLogoCheck from './ClubLogoCheck.vue'

const props = defineProps({
  player: { type: Object, required: true },
  // The player as on their card, which may be a special edition.
  cardPlayer: { type: Object, required: true },
  club: { type: String, default: '' },
  currencySymbol: { type: String, required: true },
  datasetId: { type: String, default: null },
  comparisonGroup: { type: String, required: true },
  // Changes when the club has another logo.
  logoVersion: { type: Number, required: true },
})
defineEmits(['open-card-generator', 'logo-change'])

const $q = useQuasar()
const uiStore = useUiStore()
const card = ref(null)
const isSaving = ref(false)

async function saveCard() {
  isSaving.value = true
  try {
    const name = props.player.name.replace(/[^a-z0-9-_]+/gi, '_')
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
.summary-card {
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 16px;

    &__card {
        width: 240px;
        margin-bottom: 12px;

        @media (max-width: 768px) {
            width: 218px;
        }

        @media (max-width: 480px) {
            width: 190px;
        }
    }
}
</style>
