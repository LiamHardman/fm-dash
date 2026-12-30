<template>
  <!-- One value is a dot: a line would show a trend that isn't known. -->
  <span v-if="values?.length" class="trend-sparkline" role="img" :aria-label="summary">
    <svg :viewBox="`0 0 ${WIDTH} ${HEIGHT}`" aria-hidden="true">
      <polyline v-if="points.length > 1" :points="line" />
      <circle v-for="point in points" :key="point.x" :cx="point.x" :cy="point.y" r="2.75" />
    </svg>
    <q-tooltip>{{ summary }}</q-tooltip>
  </span>
</template>

<script>
import { computed } from 'vue'
import { trendSummary } from '../../utils/overallTrend'

const WIDTH = 95
const HEIGHT = 28
const MARGIN = 4 // room for the dots at the ends
const MONTHS = 6 // the most there are: overallTrendMonths in src/api/career_trends.go

export default {
  name: 'TrendSparkline',
  props: {
    // One a month, oldest first.
    values: { type: Array, default: null },
    // The month of the last one, YYYY-MM.
    end: { type: String, default: '' },
  },
  setup(props) {
    const summary = computed(() => trendSummary(props.values, props.end))

    // Each player's line fills the height, whatever its range. Fewer months keep the spacing and
    // end at the right, so that a month is in the same place in every row.
    const points = computed(() => {
      const low = Math.min(...props.values)
      const range = Math.max(...props.values) - low
      const step = (WIDTH - 2 * MARGIN) / (MONTHS - 1)
      return props.values.map((value, i) => {
        const height = range ? (value - low) / range : 0.5
        return {
          x: Number((WIDTH - MARGIN - (props.values.length - 1 - i) * step).toFixed(1)),
          y: Number((HEIGHT - MARGIN - height * (HEIGHT - 2 * MARGIN)).toFixed(1)),
        }
      })
    })
    const line = computed(() => points.value.map(({ x, y }) => `${x},${y}`).join(' '))

    return { WIDTH, HEIGHT, summary, points, line }
  },
}
</script>

<style lang="scss" scoped>
.trend-sparkline {
  display: flex;
  align-items: center;

  svg {
    display: block;
    width: calc(95px * var(--table-scale, 1));
    max-width: 100%;
    height: auto;
  }

  polyline {
    fill: none;
    stroke: var(--text-primary);
    stroke-width: 1.25;
    stroke-linejoin: round;
    stroke-linecap: round;
  }

  circle {
    fill: var(--trend-point);
  }
}
</style>
