<template>
  <div ref="root" class="scatter">
    <div v-if="points.length < 5" class="scatter__empty">
      Too few players have these stats. Lower the minimums or pick another chart.
    </div>
    <template v-else>
      <svg
        :viewBox="`0 0 ${width} ${height}`"
        :height="height"
        role="img"
        :aria-label="chart.title"
        @pointermove="onMove"
        @pointerleave="hovered = null"
        @click="onClick"
      >
        <g v-for="tick in yTicks" :key="`y${tick.value}`">
          <line :x1="PAD.left" :x2="width - PAD.right" :y1="tick.at" :y2="tick.at" class="grid" />
          <text :x="PAD.left - 6" :y="tick.at + 4" text-anchor="end">{{ tick.text }}</text>
        </g>
        <text
          v-for="tick in xTicks"
          :key="`x${tick.value}`"
          :x="tick.at"
          :y="height - PAD.bottom + 16"
          text-anchor="middle"
        >{{ tick.text }}</text>
        <text :x="PAD.left" y="11">{{ axisName(chart.y) }}</text>
        <text :x="width - PAD.right" :y="height - 3" text-anchor="end">{{ axisName(chart.x) }}</text>

        <!-- One path, however many players there are. -->
        <path :d="crowdPath" class="crowd" />
        <line :x1="averages.x" :x2="averages.x" :y1="PAD.top" :y2="height - PAD.bottom" class="mean" />
        <line :x1="PAD.left" :x2="width - PAD.right" :y1="averages.y" :y2="averages.y" class="mean" />
        <circle
          v-for="point in marked"
          :key="point.key"
          :cx="point.x"
          :cy="point.y"
          r="5"
          :class="point.own ? 'own' : 'leader'"
        />

        <text class="corner" :x="PAD.left + 6" :y="PAD.top - 7">{{ chart.corners.topLeft }}</text>
        <text class="corner" :x="width - PAD.right - 4" :y="PAD.top - 7" text-anchor="end">{{ chart.corners.topRight }}</text>
        <text class="corner" :x="PAD.left + 6" :y="height - PAD.bottom - 8">{{ chart.corners.bottomLeft }}</text>
        <text class="corner" :x="width - PAD.right - 4" :y="height - PAD.bottom - 8" text-anchor="end">{{ chart.corners.bottomRight }}</text>

        <text
          v-for="label in labels"
          :key="label.key"
          class="name"
          :x="label.x"
          :y="label.y + 4"
        >{{ label.text }}</text>
        <circle v-if="ring" class="ring" :cx="ring.x" :cy="ring.y" r="9" />
      </svg>
      <div v-if="hovered" class="scatter__tip" :style="tipStyle">
        <b>{{ hovered.player.name }}</b>
        <span>{{ hovered.player.club }}</span>
        <span><b>{{ formatStat(chart.x, hovered.xValue) }}</b> {{ chart.x.name }}</span>
        <span><b>{{ formatStat(chart.y, hovered.yValue) }}</b> {{ chart.y.name }}</span>
      </div>
    </template>
  </div>
</template>

<script>
import { computed, defineComponent, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { axisTicks, formatStat, readStat } from '../ranking'

const PAD = { top: 40, right: 8, bottom: 34, left: 40 }
const MAX_LABELS = 6
const HOVER_RADIUS = 20
const TIP_WIDTH = 190

const bounds = (points, key) => {
  let low = Number.POSITIVE_INFINITY
  let high = Number.NEGATIVE_INFINITY
  for (const point of points) {
    low = Math.min(low, point[key])
    high = Math.max(high, point[key])
  }
  const margin = (high - low) * 0.05 || 1
  return [low >= 0 ? Math.max(0, low - margin) : low - margin, high + margin]
}

const mean = (points, key) => points.reduce((sum, p) => sum + p[key], 0) / points.length

const surname = (name) => name.split(' ').slice(1).join(' ') || name

export default defineComponent({
  name: 'PerformanceScatter',
  props: {
    players: { type: Array, required: true },
    chart: { type: Object, required: true },
    leaders: { type: Array, required: true }, // players to highlight and name
    selected: { type: Object, default: null }, // player to ring
    ownClub: { type: String, default: '' },
  },
  emits: ['select'],
  setup(props, { emit }) {
    const root = ref(null)
    const width = ref(600)
    const height = computed(() => Math.round(Math.min(460, Math.max(300, width.value * 0.85))))
    const hovered = shallowRef(null)

    let observer
    onMounted(() => {
      if (typeof ResizeObserver === 'undefined') return
      observer = new ResizeObserver(([entry]) => {
        width.value = Math.max(260, Math.round(entry.contentRect.width))
      })
      observer.observe(root.value)
    })
    onBeforeUnmount(() => observer?.disconnect())

    const values = computed(() =>
      props.players
        .map((player) => ({
          player,
          xValue: readStat(player, props.chart.x.key),
          yValue: readStat(player, props.chart.y.key),
        }))
        .filter((point) => point.xValue !== null && point.yValue !== null)
    )

    // Better is always right and up, so a stat that is better when lower runs backwards.
    const scale = (key, stat, from, to) => {
      const [low, high] = bounds(values.value, key)
      const [start, end] = stat.lowerIsBetter ? [to, from] : [from, to]
      const at = (value) => start + ((value - low) / (high - low)) * (end - start)
      at.ticks = axisTicks(low, high).map((value) => ({
        value,
        at: at(value),
        text: stat.unit === '%' ? `${value}%` : String(value),
      }))
      return at
    }
    const scaleX = computed(() => scale('xValue', props.chart.x, PAD.left, width.value - PAD.right))
    const scaleY = computed(() =>
      scale('yValue', props.chart.y, height.value - PAD.bottom, PAD.top)
    )

    const points = computed(() => {
      if (values.value.length === 0) return []
      const leaders = new Set(props.leaders)
      return values.value.map((point, key) => ({
        ...point,
        key,
        x: Math.round(scaleX.value(point.xValue) * 10) / 10,
        y: Math.round(scaleY.value(point.yValue) * 10) / 10,
        own: Boolean(props.ownClub) && point.player.club === props.ownClub,
        leader: leaders.has(point.player),
      }))
    })
    const marked = computed(() =>
      points.value.filter((p) => p.own || p.leader).sort((a, b) => a.own - b.own)
    )
    const crowdPath = computed(() => {
      const spots = new Set()
      for (const p of points.value) {
        if (!p.own && !p.leader) spots.add(`M${Math.round(p.x)} ${Math.round(p.y)}h0`)
      }
      return [...spots].join('')
    })
    const averages = computed(() => ({
      x: scaleX.value(mean(values.value, 'xValue')),
      y: scaleY.value(mean(values.value, 'yValue')),
    }))

    // Names go beside a leader's dot, on whichever side is clear of other dots and names.
    const labels = computed(() => {
      const placed = []
      const candidates = marked.value
        .filter((p) => p.leader)
        .sort((a, b) => (b.player === props.selected) - (a.player === props.selected) || a.y - b.y)
      for (const point of candidates) {
        if (placed.length === MAX_LABELS) break
        const text = surname(point.player.name)
        const size = text.length * 6.8
        const x = [point.x + 13, point.x - 13 - size].find(
          (left) =>
            left >= PAD.left &&
            left + size <= width.value &&
            !marked.value.some(
              (p) =>
                p !== point &&
                Math.abs(p.y - point.y) < 11 &&
                p.x > left - 6 &&
                p.x < left + size + 6
            ) &&
            !placed.some(
              (l) => Math.abs(l.y - point.y) < 14 && left < l.x + l.size && left + size > l.x
            )
        )
        if (x !== undefined) placed.push({ key: point.key, text, x, y: point.y, size })
      }
      return placed
    })

    const ring = computed(
      () => hovered.value ?? points.value.find((p) => p.player === props.selected)
    )

    const nearest = (event) => {
      const box = event.currentTarget.getBoundingClientRect()
      const x = ((event.clientX - box.left) * width.value) / box.width
      const y = ((event.clientY - box.top) * height.value) / box.height
      let best = null
      let bestDistance = HOVER_RADIUS ** 2
      for (const point of points.value) {
        const distance = (point.x - x) ** 2 + (point.y - y) ** 2
        if (distance < bestDistance) {
          best = point
          bestDistance = distance
        }
      }
      return best
    }
    const onMove = (event) => {
      hovered.value = nearest(event)
    }
    const onClick = (event) => {
      const point = nearest(event)
      if (point) emit('select', point.player)
    }
    const tipStyle = computed(() => ({
      left: `${Math.max(0, Math.min(hovered.value.x + 14, width.value - TIP_WIDTH))}px`,
      top: `${hovered.value.y + 14}px`,
      width: `${TIP_WIDTH}px`,
    }))

    const axisName = (stat) =>
      `${stat.name} ${stat.unit}${stat.lowerIsBetter ? ' (fewer is better)' : ''}`

    return {
      PAD,
      root,
      width,
      height,
      hovered,
      points,
      marked,
      crowdPath,
      averages,
      labels,
      ring,
      xTicks: computed(() => scaleX.value.ticks),
      yTicks: computed(() => scaleY.value.ticks),
      onMove,
      onClick,
      tipStyle,
      axisName,
      formatStat,
    }
  },
})
</script>

<style lang="scss" scoped>
.scatter {
  position: relative;
  min-width: 0;

  &__empty {
    padding: 80px 16px;
    text-align: center;
    color: var(--text-secondary);
  }

  &__tip {
    position: absolute;
    z-index: 2;
    display: grid;
    padding: 8px 10px;
    border: 1px solid var(--surface-border-strong);
    border-radius: 6px;
    background: var(--surface-overlay);
    box-shadow: var(--shadow-2);
    color: var(--text-secondary);
    font-size: 0.8rem;
    pointer-events: none;

    b {
      color: var(--text-primary);
    }
  }

  svg {
    display: block;
    width: 100%;
    cursor: crosshair;
  }

  text {
    font-size: 11px;
    fill: var(--text-secondary);
  }

  .grid {
    stroke: var(--surface-border);
  }

  .mean {
    stroke: var(--text-secondary);
    stroke-width: 1.5;
    stroke-dasharray: 6 4;
    opacity: 0.6;
  }

  .crowd {
    fill: none;
    stroke: var(--perf-crowd);
    stroke-width: 7;
    stroke-linecap: round;
  }

  .leader,
  .own {
    fill: var(--accent);
    stroke: var(--surface-card);
    stroke-width: 1.5;
  }

  .own {
    fill: var(--perf-own);
  }

  .corner,
  .name {
    paint-order: stroke;
    stroke: var(--surface-card);
    stroke-width: 4px;
    font-size: 12px;
  }

  .name {
    font-weight: 600;
    fill: var(--text-primary);
  }

  .ring {
    fill: none;
    stroke: var(--text-primary);
    stroke-width: 2;
  }
}
</style>
