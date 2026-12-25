<template>
    <div class="trend-chart" role="img" :aria-label="label">
        <Line :data="data" :options="options" :plugins="[crosshair]" />
    </div>
</template>

<script setup>
import {
  CategoryScale,
  Chart as ChartJS,
  LinearScale,
  LineElement,
  PointElement,
  Tooltip,
} from 'chart.js'
import { useQuasar } from 'quasar'
import { computed } from 'vue'
import { Line } from 'vue-chartjs'
import { fineValue } from '../../utils/playerProgress'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip)

const props = defineProps({
  name: { type: String, required: true },
  months: { type: Array, required: true },
  // As stored, 1-100. Shown on the 1-20 scale.
  values: { type: Array, required: true },
})

const $q = useQuasar()
// A canvas can't use the tokens, so they are read again when the theme changes.
const colours = computed(() => {
  const style = getComputedStyle($q.dark.isActive ? document.body : document.documentElement)
  const read = (name) => style.getPropertyValue(name).trim()
  return {
    line: read('--accent'),
    text: read('--text-secondary'),
    grid: read('--surface-border'),
    surface: read('--surface-card'),
    guide: read('--text-muted'),
  }
})

const points = computed(() => props.values.map(fineValue))
const label = computed(
  () =>
    `${props.name} from ${points.value[0].toFixed(1)} in ${props.months[0]} to ${points.value.at(-1).toFixed(1)} in ${props.months.at(-1)}`
)

// Around the values, not from 0: a change of one point has to show. On whole steps.
const scale = computed(() => {
  const low = Math.max(0, Math.floor(Math.min(...points.value)) - 1)
  const high = Math.min(20, Math.ceil(Math.max(...points.value)) + 1)
  const step = high - low > 7 ? 2 : 1
  return { min: low - (low % step), max: high + (high % step), step }
})

const data = computed(() => ({
  labels: props.months,
  datasets: [
    {
      data: points.value,
      borderColor: colours.value.line,
      backgroundColor: colours.value.line,
      borderWidth: 2,
      borderJoinStyle: 'round',
      // A single month is no line.
      pointRadius: points.value.length === 1 ? 4 : 0,
      pointHoverRadius: 5,
      pointHoverBorderWidth: 2,
      pointHoverBorderColor: colours.value.surface,
    },
  ],
}))

const options = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  animation: false,
  interaction: { mode: 'index', intersect: false },
  plugins: {
    legend: { display: false },
    tooltip: {
      displayColors: false,
      callbacks: { label: ({ parsed }) => `${props.name} ${parsed.y.toFixed(1)}` },
    },
  },
  scales: {
    x: {
      grid: { display: false },
      border: { color: colours.value.grid },
      ticks: { color: colours.value.text, maxRotation: 0, autoSkipPadding: 28 },
    },
    y: {
      min: scale.value.min,
      max: scale.value.max,
      border: { display: false },
      grid: { color: colours.value.grid },
      ticks: { color: colours.value.text, stepSize: scale.value.step },
    },
  },
}))

const crosshair = {
  id: 'crosshair',
  beforeDatasetsDraw({ ctx, chartArea, tooltip }) {
    if (!tooltip?.opacity) return
    ctx.save()
    ctx.strokeStyle = colours.value.guide
    ctx.lineWidth = 1
    ctx.beginPath()
    ctx.moveTo(tooltip.caretX, chartArea.top)
    ctx.lineTo(tooltip.caretX, chartArea.bottom)
    ctx.stroke()
    ctx.restore()
  },
}
</script>

<style lang="scss" scoped>
.trend-chart {
    position: relative;
    height: 100%;
}
</style>
