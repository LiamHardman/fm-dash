<template>
    <div>
        <div class="row q-col-gutter-sm q-mb-md">
            <div class="col-6">
                <q-select
                    v-model="comparisonGroup"
                    :options="comparisonOptions"
                    label="Compare Position"
                    v-bind="selectStyle"
                    emit-value
                    map-options
                />
            </div>
            <div class="col-6">
                <q-select
                    v-model="divisionFilter"
                    :options="DIVISION_OPTIONS"
                    label="Compare Division"
                    v-bind="selectStyle"
                    emit-value
                    map-options
                />
            </div>
        </div>

        <PanelCard icon="analytics" title="Performance Analysis">
            <div v-if="failed" class="performance-message">
                <div class="text-subtitle1">Performance data unavailable</div>
                Could not load the performance percentiles.
                <q-btn flat color="primary" label="Try Again" @click="$emit('retry')" />
            </div>
            <div v-else-if="!percentiles" class="performance-message">
                <q-spinner-dots color="primary" size="2em" />
                Calculating Performance Percentiles...
            </div>
            <div v-else-if="categories.length === 0" class="performance-message">
                <div class="text-subtitle1">Performance data unavailable</div>
                This player has no performance stats.
            </div>
            <template v-for="(category, index) in categories" v-else :key="category.name">
                <q-separator v-if="index > 0" class="q-my-md" />
                <h3 class="performance-category">{{ category.name }}</h3>
                <q-list separator dense>
                    <q-item v-for="stat in category.stats" :key="stat.key" class="performance-stat">
                        <q-item-section class="performance-stat__name">
                            <q-item-label lines="1" :title="stat.name">{{ stat.name }}</q-item-label>
                        </q-item-section>
                        <q-item-section>
                            <div class="row no-wrap items-center">
                                <div class="performance-stat__track">
                                    <div
                                        class="performance-stat__bar"
                                        :style="{
                                            width: `${stat.percentile ?? 0}%`,
                                            backgroundColor: getBarColour(stat.percentile),
                                        }"
                                    />
                                </div>
                                <span class="performance-stat__percentile">
                                    {{ stat.percentile === null ? 'N/A' : Math.round(stat.percentile) }}
                                </span>
                            </div>
                        </q-item-section>
                        <q-item-section side class="performance-stat__value">{{ stat.value }}</q-item-section>
                    </q-item>
                </q-list>
            </template>
        </PanelCard>
    </div>
</template>

<script setup>
import { computed } from 'vue'
import { useSelectStyle } from '../../composables/useSelectStyle'
import { getPerformanceCategories } from '../../utils/performanceStats'
import PanelCard from './PanelCard.vue'

const comparisonGroup = defineModel('comparisonGroup', { type: String, required: true })
const divisionFilter = defineModel('divisionFilter', { type: String, required: true })
const props = defineProps({
  player: { type: Object, required: true },
  isGoalkeeper: { type: Boolean, required: true },
  comparisonOptions: { type: Array, required: true },
  // Percentile per stat, per comparison group; null while loading.
  percentiles: { type: Object, default: null },
  failed: { type: Boolean, required: true },
})
defineEmits(['retry'])

const DIVISION_OPTIONS = [
  { label: 'All', value: 'all' },
  { label: 'Same', value: 'same' },
  { label: 'Top 5', value: 'top5' },
]

const BAR_COLOURS = [
  [10, '#d32f2f'],
  [30, '#ef6c00'],
  [45, '#fdd835'],
  [55, '#bdbdbd'],
  [70, '#aed581'],
  [90, '#66bb6a'],
  [100, '#388e3c'],
]
const getBarColour = (percentile) => BAR_COLOURS.find(([max]) => percentile <= max)?.[1]

const selectStyle = useSelectStyle()

const categories = computed(() =>
  getPerformanceCategories(
    props.player.attributes,
    props.percentiles?.[comparisonGroup.value],
    props.isGoalkeeper
  )
)
</script>

<style lang="scss" scoped>
.performance-message {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.75rem;
    padding: 2rem 1rem;
    text-align: center;
    color: var(--text-secondary);
}

.performance-category {
    margin: 0 0 8px;
    font-size: 0.9rem;
    font-weight: 600;
    line-height: 1.5;
    letter-spacing: 0.5px;
    text-transform: uppercase;
    color: var(--text-secondary);
}

.performance-stat {
    margin: 2px 0;
    padding: 8px 12px;
    border-radius: 6px;
    font-size: 0.8rem;
    font-weight: 500;
    color: var(--text-primary);

    &:hover {
        background: var(--accent-soft);
    }

    &__name {
        flex: 0 0 45%;
    }

    &__track {
        flex-grow: 1;
        height: 10px;
        overflow: hidden;
        border-radius: 5px;
        background-color: var(--surface-border-strong);
    }

    &__bar {
        height: 100%;
        transition: width 0.3s ease;
    }

    &__percentile {
        min-width: 32px;
        font-size: 0.7rem;
        font-weight: 600;
        text-align: right;
        color: var(--text-secondary);
    }

    &__value {
        flex: 0 0 18%;
        font-weight: 600;
        color: var(--text-primary);
    }
}
</style>
