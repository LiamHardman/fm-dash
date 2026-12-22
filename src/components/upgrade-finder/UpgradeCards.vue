<template>
    <SectionCard :title="`Potential Upgrades (${finder.upgrades.length} players found)`" icon="sports_soccer">
        <div class="upgrade-cards">
            <PlayerCards
                v-for="player in finder.pageUpgrades"
                :key="player.uid"
                interactive
                :player="player"
                :currency-symbol="currencySymbol"
                :nation-flag-url="getFlagUrl(player.nationalityIso || player.nationality_fifa_code)"
                :dataset-id="datasetId"
                :selected-role="finder.role"
                @click="$emit('select', player)"
            />
        </div>

        <div v-if="finder.pageCount > 1" class="row justify-center items-center q-gutter-sm q-mt-md">
            <q-btn
                color="primary"
                icon="chevron_left"
                aria-label="Previous page"
                outline
                size="sm"
                :disable="finder.page === 1"
                @click="finder.page--"
            />
            <span class="text-caption q-px-md">Page {{ finder.page }} of {{ finder.pageCount }}</span>
            <q-btn
                color="primary"
                icon="chevron_right"
                aria-label="Next page"
                outline
                size="sm"
                :disable="finder.page === finder.pageCount"
                @click="finder.page++"
            />
        </div>
    </SectionCard>
</template>

<script setup>
import { getFlagUrl } from '../../utils/flagUrl'
import SectionCard from '../layout/SectionCard.vue'
import PlayerCards from '../PlayerCards.vue'

defineProps({
  // The reactive state of useUpgradeFinder.
  finder: { type: Object, required: true },
  currencySymbol: { type: String, required: true },
  datasetId: { type: String, default: null },
})
defineEmits(['select'])
</script>

<style lang="scss" scoped>
.upgrade-cards {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
    place-items: center;
    gap: 1.5rem;
    padding: 1rem;

    @media (max-width: 768px) {
        grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
        gap: 1rem;
    }
}
</style>
