<template>
    <!-- Career totals from a save import's career history; nothing for other Datasets -->
    <div v-if="seasons && seasons.length" class="col-12">
        <PanelCard
            icon="history"
            title="Career"
            class="career-summary-card"
            role="button"
            tabindex="0"
            :aria-label="`Career history of ${playerName}: open the season-by-season breakdown`"
            @click="showBreakdown = true"
            @keydown.enter.prevent="showBreakdown = true"
            @keydown.space.prevent="showBreakdown = true"
        >
            <template #header-end>
                <div class="career-summary-hint">
                    Season by season
                    <q-icon name="chevron_right" size="xs" />
                </div>
            </template>

                <div class="career-totals">
                    <div class="career-total" data-total="appearances">
                        <div class="career-total-value">
                            {{ summary.club.apps }}<span v-if="summary.club.subs" class="career-total-subs"> ({{ summary.club.subs }})</span>
                        </div>
                        <div class="career-total-label">Apps</div>
                    </div>
                    <div class="career-total" data-total="goals">
                        <div class="career-total-value">{{ summary.club.goals }}</div>
                        <div class="career-total-label">Goals</div>
                    </div>
                    <div class="career-total" data-total="assists">
                        <div class="career-total-value">{{ summary.club.assists }}</div>
                        <div class="career-total-label">Assists</div>
                    </div>
                    <div class="career-total" data-total="rating">
                        <div class="career-total-value">{{ formatRating(summary.club.averageRating) }}</div>
                        <div class="career-total-label">Av Rat</div>
                    </div>
                </div>

                <q-list dense separator class="career-club-list">
                    <q-item v-for="club in shownClubs" :key="club.club" class="career-club-item">
                        <q-item-section>
                            <q-item-label lines="1" class="career-club-name">{{ club.club }}</q-item-label>
                            <q-item-label caption>{{ club.span }}</q-item-label>
                        </q-item-section>
                        <q-item-section side class="career-club-stats">
                            {{ club.appearances }} apps · {{ club.goals }} gls
                        </q-item-section>
                    </q-item>
                </q-list>
                <div v-if="hiddenClubs > 0" class="career-more-clubs">
                    and {{ hiddenClubs }} more {{ hiddenClubs === 1 ? 'club' : 'clubs' }}
                </div>
        </PanelCard>

        <CareerHistoryDialog v-model="showBreakdown" :seasons="seasons" :player-name="playerName" />
    </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { fetchCareerHistory } from '../services/careerHistoryService.js'
import { summariseCareer } from '../utils/careerHistory.js'
import logger from '../utils/logger.js'
// biome-ignore lint/correctness/noUnusedImports: used in template
import CareerHistoryDialog from './CareerHistoryDialog.vue'
// biome-ignore lint/correctness/noUnusedImports: used in template
import PanelCard from './player-detail/PanelCard.vue'

const props = defineProps({
  datasetId: { type: String, default: null },
  playerUid: { type: [String, Number], default: null },
  playerName: { type: String, default: '' },
})

const MAX_CLUBS = 6

const seasons = ref(null)
const showBreakdown = ref(false)

// Newest club first in the pane.
const summary = computed(() => summariseCareer(seasons.value ?? []))
// biome-ignore lint/correctness/noUnusedVariables: used in template
const shownClubs = computed(() => [...summary.value.clubs].reverse().slice(0, MAX_CLUBS))
// biome-ignore lint/correctness/noUnusedVariables: used in template
const hiddenClubs = computed(() => Math.max(0, summary.value.clubs.length - MAX_CLUBS))

// biome-ignore lint/correctness/noUnusedVariables: used in template
const formatRating = (rating) => (rating === null ? '-' : rating.toFixed(2))

let request = 0
watch(
  () => [props.datasetId, props.playerUid],
  async ([datasetId, playerUid]) => {
    const mine = ++request
    seasons.value = null
    showBreakdown.value = false
    try {
      const result = await fetchCareerHistory(datasetId, playerUid)
      if (mine === request) seasons.value = result
    } catch (error) {
      // The pane is optional: a failed request just leaves it out.
      logger.warn('Career history unavailable', error)
    }
  },
  { immediate: true }
)
</script>

<style scoped lang="scss">
.career-summary-card {
    cursor: pointer;
    transition: all 0.3s ease;

    &:hover {
        transform: translateY(-2px);
        box-shadow: var(--shadow-2);
    }

    &:focus-visible {
        outline: 2px solid var(--q-primary);
        outline-offset: 2px;
    }
}

.career-summary-hint {
    color: var(--accent);
    font-size: 0.8rem;
    opacity: 0.75;
    display: flex;
    align-items: center;
}

.career-totals {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 8px;
    text-align: center;
}

.career-total-value {
    font-size: 1.4rem;
    font-weight: 700;
    line-height: 1.2;
}

.career-total-subs {
    font-size: 0.85rem;
    font-weight: 500;
    opacity: 0.75;
}

.career-total-label {
    font-size: 0.75rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    opacity: 0.7;
}

.career-more-clubs {
    margin-top: 8px;
    font-size: 0.85rem;
    opacity: 0.8;
}

.career-club-list {
    margin-top: 12px;
}

.career-club-name {
    font-weight: 600;
}

.career-club-stats {
    font-size: 0.85rem;
    white-space: nowrap;
}

@media (max-width: 599px) {
    .career-totals {
        grid-template-columns: repeat(2, minmax(0, 1fr));
    }
}
</style>
