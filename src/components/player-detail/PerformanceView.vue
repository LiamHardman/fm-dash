<template>
    <div>
        <!-- Without stats, the card has the space to itself. -->
        <slot v-if="hasNoMinutes || !hasStats" name="card" />
        <div v-if="hasNoMinutes" class="detail-empty">
            <b>No minutes this season</b>
            {{ player.name }} has not played in the current season, so there is nothing to compare.
        </div>
        <div v-else-if="!hasStats" class="detail-empty">
            <b>No performance stats</b>
            This import has none for {{ player.name }}.
        </div>
        <template v-else>
            <p v-if="noteNow" class="detail-note stat-note">
                {{ details.seasonShown ? `${details.seasonShown} season` : noteNow }}
            </p>
            <div class="stat-columns" :class="{ 'stat-columns--compact': compact }">
                <div v-for="(categories, index) in columns" :key="index">
                    <slot v-if="index === 0" name="card" />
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
                            <!-- Empty for an earlier year, which has nothing to compare with. -->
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
                            <InfoTooltip
                                :title="`${stat.name} ${formatStat(stat.key, stat.value)}`"
                                :text="hintsFor(stat)"
                                :scale="scaleFor(stat)"
                                :format="(value) => formatStat(stat.key, value)"
                            />
                        </div>
                    </section>
                </div>
            </div>
            <p v-if="!compact" class="detail-note">Longer bars are better. Goals, shots, passes and the like are per 90 minutes.</p>
        </template>
    </div>
</template>

<script setup>
import { computed, useSlots } from 'vue'
import { formatStat, getPerformanceColumns, getStat } from '../../utils/performanceStats'
import { SEASON_STAT_KEYS } from '../../utils/playerYears'
import InfoTooltip from './InfoTooltip.vue'

const props = defineProps({
  // What usePlayerDetails gives.
  details: { type: Object, required: true },
  // Two narrow columns, the first of which starts with the player's card if there is one.
  compact: { type: Boolean, default: false },
  // The player can be shown in earlier years. The same stats are then listed in each, with or
  // without a value.
  hasYears: { type: Boolean, default: false },
})

const player = computed(() => props.details.player)
const opponent = computed(() => props.details.opponent)
const minutesNow = computed(() => getStat(props.details.playerNow, 'Mins'))
const hasNoMinutes = computed(() => minutesNow.value === 0 && !props.hasYears)
// About the current season. An earlier one has a note of its own in the same place.
const noteNow = computed(() => {
  const { minMinutes } = props.details
  if (props.hasYears && !minutesNow.value) return 'No minutes this season'
  if (!minutesNow.value || minutesNow.value >= minMinutes) return ''
  return `Only ${formatStat('Mins', minutesNow.value)} minutes: bars need ${minMinutes}.`
})

// The categories of both compact columns, about as long as each other.
const COMPACT = {
  outfield: [
    ['Attacking', 'Creating', 'On the ball'],
    ['General', 'Defending'],
  ],
  outfieldWithCard: [
    ['Attacking', 'On the ball'],
    ['General', 'Creating', 'Defending'],
  ],
  goalkeeper: [['Shot stopping', 'General'], ['Passing']],
  goalkeeperWithCard: [['General'], ['Shot stopping', 'Passing']],
}
const slots = useSlots()
const isListed = (key) =>
  (props.hasYears && SEASON_STAT_KEYS.has(key)) || getStat(props.details.playerNow, key) !== null
const wideColumns = computed(() =>
  getPerformanceColumns(player.value, props.details.isGoalkeeper, isListed)
)
const hasStats = computed(() => wideColumns.value.length > 0)
const columns = computed(() => {
  if (!props.compact) return wideColumns.value
  const kind = props.details.isGoalkeeper ? 'goalkeeper' : 'outfield'
  const categories = wideColumns.value.flat()
  return COMPACT[slots.card ? `${kind}WithCard` : kind].map((names) =>
    names.map((name) => categories.find((c) => c.name === name)).filter(Boolean)
  )
})

// The scale is that of the group, and as wide as it takes for both players.
function scaleFor({ key, value }) {
  const range = props.details.statRange(key)
  if (!range) return null
  const versusValue = opponent.value && getStat(opponent.value, key)
  const shown = [value, versusValue].filter((shownValue) => shownValue !== null)
  return {
    ...range,
    min: Math.min(range.min, ...shown),
    max: Math.max(range.max, ...shown),
    value,
    versusValue,
  }
}

function hintsFor({ key, lowerIsBetter }) {
  const percentile = props.details.statPercentile(key)
  const theirs = opponent.value && props.details.opponentPercentile(key)
  const lines = []
  if (percentile !== null)
    lines.push(`Better than ${Math.min(99, percentile)}% of ${props.details.against}`)
  const range = props.details.statRange(key)
  if (range) {
    const [low, high] = [range.low, range.high].map((end) => formatStat(key, end))
    const whom = percentile === null ? ` for ${props.details.against}` : ''
    lines.push(`Typical range ${low} to ${high}${whom}`)
  }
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
.stat-note {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.stat-columns {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(250px, 100%), 1fr));
    gap: 0 34px;

    &__category {
        margin-bottom: 16px;
    }

    &--compact {
        grid-template-columns: repeat(2, minmax(0, 1fr));
        gap: 0 20px;
        font-size: 0.7813rem;
    }

    &--compact &__category {
        margin-bottom: 8px;
    }
}

.stat {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 50px minmax(60px, 100px);
    align-items: center;
    gap: 8px;
    height: 30px;
    border-radius: 6px;

    &--versus {
        grid-template-columns: minmax(0, 1fr) 50px 60px 48px;
    }

    .stat-columns--compact & {
        grid-template-columns: minmax(0, 1fr) 36px 44px;
        gap: 6px;
        height: var(--stat-row);

        &--versus {
            grid-template-columns: minmax(0, 1fr) 36px 28px 36px;
            gap: 5px;
        }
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
