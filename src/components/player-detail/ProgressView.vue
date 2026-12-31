<template>
    <div class="progress">
        <div class="progress__head">
            <SegmentedControl
                v-if="periods.length > 1"
                :model-value="period"
                :options="periods"
                label="Period"
                @update:model-value="chosenPeriod = $event"
            />
            <span class="detail-note">
                {{ summary }}
            </span>
        </div>

        <section>
            <h3 class="detail-heading">{{ ATTRIBUTE_NAMES[selected] }}</h3>
            <div class="progress__chart">
                <AttributeTrendChart
                    v-if="selected"
                    :name="ATTRIBUTE_NAMES[selected]"
                    :months="months"
                    :values="valuesOf(selected)"
                />
            </div>
        </section>

        <div class="progress__columns">
            <div v-for="column in columns" :key="column.name">
                <section v-for="group in column.groups" :key="group.name" class="progress__group">
                    <h3 class="detail-heading">{{ group.name }}</h3>
                    <button
                        v-for="row in group.rows"
                        :key="row.key"
                        type="button"
                        class="trend"
                        :class="{ 'trend--key': details.isKeyAttribute(row.key) }"
                        :aria-pressed="row.key === selected"
                        :data-progress="row.key"
                        @click="chosen = row.key"
                    >
                        <span class="trend__name">{{ row.name }}</span>
                        <svg class="trend__line" viewBox="0 0 100 20" preserveAspectRatio="none" aria-hidden="true">
                            <polyline :points="row.line" />
                        </svg>
                        <span class="trend__values">{{ row.from }} → <b>{{ row.to }}</b></span>
                        <span class="trend__change" :class="{ 'trend__change--none': row.change === 0 }">
                            {{ changeText(row.change) }}
                        </span>
                    </button>
                </section>
            </div>
        </div>
        <p class="detail-note">
            From the save, which keeps the attributes of your own players at the start of each month since
            they joined. Changes include the decimals that the game rounds off.
        </p>
    </div>
</template>

<script setup>
import { computed, defineAsyncComponent, ref } from 'vue'
import SegmentedControl from '../../pages/performance/components/SegmentedControl.vue'
import { ATTRIBUTE_NAMES, attributeColumns } from '../../utils/attributeInfo'
import { plural } from '../../utils/playerFacts'
import {
  changeOf,
  changeText,
  inPeriod,
  progressPeriods,
  progressSeries,
} from '../../utils/playerProgress'

// Chart.js is large, and most dialogs never get here.
const AttributeTrendChart = defineAsyncComponent(() => import('./AttributeTrendChart.vue'))

const props = defineProps({
  // What usePlayerDetails gives.
  details: { type: Object, required: true },
  // What usePlayerProgress gives, once it has something.
  progress: { type: Object, required: true },
})

const series = computed(() => progressSeries(props.progress))
const periods = computed(() => progressPeriods(series.value.months))
const chosenPeriod = ref('all')
// Another player may have been here for less time.
const period = computed(() =>
  periods.value.some(({ value }) => value === chosenPeriod.value) ? chosenPeriod.value : 'all'
)
const months = computed(() => inPeriod(series.value.months, period.value))
const valuesOf = (key) => inPeriod(series.value.values[key], period.value)

const columns = computed(() =>
  attributeColumns(props.details.isGoalkeeper).map(({ name, groups }) => ({
    name,
    groups: groups
      .map((group) => ({ name: group.name, rows: rowsOf(group.keys) }))
      // Only the first group of a column stays without rows.
      .filter(({ rows }, i) => i === 0 || rows.length > 0),
  }))
)
const rowsOf = (keys) =>
  keys
    .filter((key) => series.value.values[key])
    .map((key) => {
      const values = valuesOf(key)
      return {
        key,
        name: ATTRIBUTE_NAMES[key].replace(' (Tendency)', ''),
        line: linePoints(values),
        ...changeOf(values),
      }
    })
const rows = computed(() =>
  columns.value.flatMap(({ groups }) => groups.flatMap(({ rows }) => rows))
)

// The chart opens on what changed most since the start.
const chosen = ref(null)
const mostChanged = computed(
  () =>
    rows.value.reduce(
      (most, row) => (Math.abs(row.change) > Math.abs(most?.change ?? -1) ? row : most),
      null
    )?.key
)
const selected = computed(() =>
  rows.value.some(({ key }) => key === chosen.value) ? chosen.value : mostChanged.value
)

const summary = computed(() => {
  const up = rows.value.filter(({ change }) => change > 0).length
  const down = rows.value.filter(({ change }) => change < 0).length
  const span =
    months.value.length > 1 ? `${months.value[0]} to ${months.value.at(-1)}` : months.value[0]
  return `${span}: ${plural(up, 'attribute')} up, ${down} down`
})

// Every line has room for at least this change, so that a small one doesn't look large.
const MIN_RANGE = 20 // 4 points of the 1-20 scale
function linePoints(values) {
  const low = Math.min(...values)
  const high = Math.max(...values)
  const range = Math.max(MIN_RANGE, high - low)
  const bottom = (low + high - range) / 2
  const at = (value, i) => {
    const x = values.length > 1 ? (100 * i) / (values.length - 1) : 0
    return `${x.toFixed(1)},${(18 - (16 * (value - bottom)) / range).toFixed(1)}`
  }
  // One month is a flat line.
  return (
    values.length > 1 ? values.map(at) : [at(values[0], 0), at(values[0], 0).replace('0.0', '100')]
  ).join(' ')
}
</script>

<style lang="scss" scoped>
.progress {
    display: grid;
    // Lets the chart shrink with the dialog.
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;

    &__head {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 6px 16px;
    }

    &__chart {
        height: clamp(170px, 26vh, 260px);
    }

    &__columns {
        display: grid;
        grid-template-columns: repeat(auto-fit, minmax(min(320px, 100%), 1fr));
        gap: 16px 32px;
    }

    &__group + &__group {
        margin-top: 14px;
    }
}

.trend {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 84px 62px 40px;
    align-items: center;
    gap: 10px;
    width: 100%;
    height: var(--row);
    padding: 0 6px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text-primary);
    font: inherit;
    text-align: left;
    cursor: pointer;

    &:hover {
        background: var(--accent-soft);
    }

    &[aria-pressed='true'] {
        background: var(--accent-soft-strong);
    }

    &:focus-visible {
        outline: 2px solid var(--accent);
        outline-offset: -2px;
    }

    &__name {
        overflow: hidden;
        color: var(--text-secondary);
        text-overflow: ellipsis;
        white-space: nowrap;

        .trend--key & {
            color: var(--text-primary);
            font-weight: 650;
        }
    }

    &__line {
        width: 100%;
        height: 20px;

        polyline {
            fill: none;
            stroke: var(--accent);
            stroke-width: 1.5;
            stroke-linejoin: round;
            vector-effect: non-scaling-stroke;
        }
    }

    &__values,
    &__change {
        text-align: right;
        white-space: nowrap;
    }

    &__change {
        font-weight: 650;

        &--none {
            color: var(--text-muted);
            font-weight: 400;
        }
    }
}
</style>
