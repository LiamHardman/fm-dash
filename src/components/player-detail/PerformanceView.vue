<template>
    <div>
        <ComparisonLegend :player="player" :opponent="opponent" :currency="currency">
            <span v-if="details.standingError" role="alert">
                Could not load how these compare.
                <button type="button" class="detail-link" @click="details.loadStanding()">Try again</button>
            </span>
            <span v-else-if="minutes && minutes < details.minMinutes">
                Only {{ minutesText }}: bars need {{ details.minMinutes }}
            </span>
            <span v-else-if="minutes !== 0 && columns.length > 0 && !details.isStandingLoading">
                Longer is better, against {{ details.against }}{{ details.minMinutes ? ` with ${details.minMinutes}+ minutes` : '' }}
            </span>
        </ComparisonLegend>

        <div v-if="minutes === 0" class="detail-empty">
            <b>No minutes this season</b>
            {{ player.name }} has not played in the current season, so there is nothing to compare.
        </div>
        <div v-else-if="columns.length === 0" class="detail-empty">
            <b>No performance stats</b>
            This import has none for {{ player.name }}.
        </div>
        <template v-else>
            <div class="stat-columns" :class="{ 'stat-columns--three': columns.length < 4 }">
                <div v-for="(categories, index) in columns" :key="index">
                    <section v-for="category in categories" :key="category.name" class="stat-columns__category">
                        <h3 class="detail-heading">{{ category.name }}</h3>
                        <div
                            v-for="stat in category.stats"
                            :key="stat.key"
                            class="stat"
                            :class="{ 'stat--versus': opponent }"
                            :data-stat="stat.key"
                        >
                            <span class="stat__name">{{ stat.name }}</span>
                            <span class="stat__value">{{ formatStat(stat.key, stat.value) }}</span>
                            <span class="stat__track" aria-hidden="true">
                                <i
                                    v-if="details.statPercentile(stat.key) !== null"
                                    class="stat__bar"
                                    :style="{ width: `${details.statPercentile(stat.key)}%` }"
                                />
                                <i
                                    v-if="opponent && details.opponentPercentile(stat.key) !== null"
                                    class="stat__versus-mark"
                                    :style="{ left: `${details.opponentPercentile(stat.key)}%` }"
                                />
                            </span>
                            <span v-if="opponent" class="stat__versus">
                                {{ formatStat(stat.key, getStat(opponent, stat.key)) }}
                            </span>
                            <InfoTooltip :title="`${stat.name} ${formatStat(stat.key, stat.value)}`" :text="hintsFor(stat)" />
                        </div>
                    </section>
                </div>
            </div>
            <p class="detail-note">Goals, shots, passes and the like are per 90 minutes.</p>
        </template>
    </div>
</template>

<script setup>
import { computed } from 'vue'
import { formatStat, getPerformanceColumns, getStat } from '../../utils/performanceStats'
import ComparisonLegend from './ComparisonLegend.vue'
import InfoTooltip from './InfoTooltip.vue'

const props = defineProps({
  // What usePlayerDetails gives.
  details: { type: Object, required: true },
  currency: { type: String, required: true },
})

const player = computed(() => props.details.player)
const opponent = computed(() => props.details.opponent)
const minutes = computed(() => getStat(player.value, 'Mins'))
const minutesText = computed(() => `${formatStat('Mins', minutes.value)} minutes`)
const columns = computed(() => getPerformanceColumns(player.value, props.details.isGoalkeeper))

function hintsFor({ key, lowerIsBetter }) {
  const percentile = props.details.statPercentile(key)
  const theirs = opponent.value && props.details.opponentPercentile(key)
  const lines = []
  if (percentile !== null)
    lines.push(`Better than ${Math.min(99, percentile)}% of ${props.details.against}`)
  if (opponent.value) {
    const value = formatStat(key, getStat(opponent.value, key))
    const better = theirs === null ? '' : `, better than ${Math.min(99, theirs)}%`
    lines.push(`${opponent.value.name}: ${value}${better}`)
  }
  if (lowerIsBetter) lines.push('Fewer is better, so a longer bar means fewer')
  return lines.length ? lines : ['Nothing to compare with']
}
</script>

<style lang="scss" scoped>
.stat-columns {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 0 34px;

    &--three {
        grid-template-columns: repeat(3, minmax(0, 1fr));
    }

    &__category {
        margin-bottom: 18px;
    }

    @media (max-width: 1180px) {
        grid-template-columns: repeat(2, minmax(0, 1fr));
    }

    @media (max-width: 600px) {
        grid-template-columns: minmax(0, 1fr);
    }
}

.stat {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 50px minmax(60px, 100px);
    align-items: center;
    gap: 8px;
    height: 33px;
    border-radius: 6px;

    &--versus {
        grid-template-columns: minmax(0, 1fr) 50px 60px 48px;
    }

    &:hover {
        background: var(--accent-soft);
    }

    &__name {
        overflow: hidden;
        color: var(--text-secondary);
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__value,
    &__versus {
        font-weight: 700;
        text-align: right;
    }

    &__versus {
        color: var(--versus);
        font-weight: 600;
    }

    &__track {
        position: relative;
        height: 6px;
        border-radius: 3px;
        background: var(--track);
    }

    &__bar {
        display: block;
        height: 100%;
        border-radius: 3px;
        background: var(--accent);
    }

    &__versus-mark {
        position: absolute;
        top: -4px;
        width: 3px;
        height: 14px;
        margin-left: -1.5px;
        border-radius: 2px;
        background: var(--versus);
    }
}
</style>
