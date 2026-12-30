<template>
    <div class="save-analysis-scatter">
        <div
            v-if="hasNoData"
            class="flex flex-center text-caption text-grey-5 no-data-placeholder"
        >
            No players match the current filters.
        </div>
        <div v-else class="scatter-canvas-wrapper">
            <Scatter
                :data="chartData"
                :options="chartOptions"
            />
        </div>
    </div>
</template>

<script setup>
import { Chart as ChartJS, Legend, LinearScale, PointElement, Title, Tooltip } from 'chart.js'
import { computed } from 'vue'
// biome-ignore lint/correctness/noUnusedImports: used in template
import { Scatter } from 'vue-chartjs'
import { roleLabel } from '../utils/playerRoles'

ChartJS.register(Title, Tooltip, Legend, PointElement, LinearScale)

const props = defineProps({
  // The first player in each place, as columns (analysisPoints in src/api/save_analysis.go).
  points: { type: Object, required: true },
  isDarkMode: { type: Boolean, default: false },
  // 'CA' (true CA, save imports) or 'Est. CA' (CSV/HTML estimate)
  caLabel: { type: String, default: 'Est. CA' },
})

const emit = defineEmits(['player-click'])

// In the order of the server's analysisGroups.
const GROUP_STYLES = [
  { label: 'GK', light: 'rgba(245,158,11,0.75)', dark: 'rgba(252,211,77,0.8)' },
  { label: 'DEF', light: 'rgba(59,130,246,0.75)', dark: 'rgba(147,197,253,0.8)' },
  { label: 'WB', light: 'rgba(20,184,166,0.75)', dark: 'rgba(94,234,212,0.8)' },
  { label: 'MID', light: 'rgba(34,197,94,0.75)', dark: 'rgba(134,239,172,0.8)' },
  { label: 'ATT', light: 'rgba(239,68,68,0.75)', dark: 'rgba(252,165,165,0.8)' },
]

const chartData = computed(() => {
  const { groups, ca, overall, uids, names, clubs, roles, counts } = props.points
  const buckets = GROUP_STYLES.map(() => [])
  groups.forEach((group, i) => {
    const player = { uid: uids[i], name: names[i], club: clubs[i], role: roles[i] }
    buckets[group].push({ x: ca[i], y: overall[i], player, others: counts[i] - 1 })
  })

  const colorKey = props.isDarkMode ? 'dark' : 'light'
  return {
    datasets: GROUP_STYLES.map((style, group) => ({
      label: style.label,
      data: buckets[group],
      backgroundColor: style[colorKey],
      borderColor: style[colorKey].replace('0.75', '1').replace('0.8', '1'),
      borderWidth: 1,
      pointRadius: 4,
      pointHoverRadius: 7,
    })).filter(({ data }) => data.length > 0),
  }
})

// biome-ignore lint/correctness/noUnusedVariables: used in template
const hasNoData = computed(() => chartData.value.datasets.length === 0)

const theme = computed(() =>
  props.isDarkMode
    ? {
        text: 'rgba(255,255,255,0.85)',
        muted: 'rgba(255,255,255,0.5)',
        grid: 'rgba(255,255,255,0.07)',
      }
    : { text: '#374151', muted: '#9ca3af', grid: 'rgba(0,0,0,0.07)' }
)

// biome-ignore lint/correctness/noUnusedVariables: used in template
const chartOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  layout: { padding: { top: 4, right: 12, bottom: 4, left: 4 } },
  scales: {
    x: {
      title: {
        display: true,
        text:
          props.caLabel === 'CA' ? 'CA (Current Ability)' : 'Est. CA (estimated Current Ability)',
        color: theme.value.text,
        font: { size: 12, weight: 'bold' },
      },
      min: 0,
      max: 200,
      ticks: { color: theme.value.muted, font: { size: 10 } },
      grid: { color: theme.value.grid },
      border: { color: theme.value.muted },
    },
    y: {
      title: {
        display: true,
        text: 'Overall',
        color: theme.value.text,
        font: { size: 12, weight: 'bold' },
      },
      min: 0,
      max: 99,
      ticks: { color: theme.value.muted, font: { size: 10 } },
      grid: { color: theme.value.grid },
      border: { color: theme.value.muted },
    },
  },
  plugins: {
    legend: {
      display: true,
      position: 'top',
      align: 'end',
      labels: {
        color: theme.value.text,
        usePointStyle: true,
        pointStyle: 'circle',
        font: { size: 11 },
        padding: 10,
        boxWidth: 10,
      },
    },
    tooltip: {
      callbacks: {
        title: () => '',
        label: (ctx) => {
          const { player: p, others } = ctx.raw
          return [
            others ? `${p.name} and ${others.toLocaleString()} more` : p.name,
            `${p.club || '—'}  •  Best role: ${roleLabel(p.role) || 'Unknown'}`,
            `CA: ${ctx.raw.x}  •  Overall: ${ctx.raw.y}`,
          ]
        },
      },
    },
  },
  onClick: (_event, elements) => {
    if (elements?.length > 0) {
      const { datasetIndex, index } = elements[0]
      const player = chartData.value.datasets[datasetIndex].data[index].player
      emit('player-click', player)
    }
  },
}))
</script>

<style scoped>
.save-analysis-scatter {
    padding: 0.25rem 0;
}
.scatter-canvas-wrapper {
    position: relative;
    height: 520px;
}
.no-data-placeholder {
    height: 200px;
}
</style>
