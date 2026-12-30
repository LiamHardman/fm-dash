<template>
  <section class="chart" :aria-label="title">
    <h2>{{ title }}</h2>
    <div ref="root" class="chart__plot">
      <p v-if="placed.length === 0">None of them has a fee in the save.</p>
      <template v-else>
        <svg
          :viewBox="`0 0 ${width} ${HEIGHT}`"
          :height="HEIGHT"
          role="img"
          :aria-label="title"
          @pointermove="$emit('hover', nearest($event)?.uid ?? null)"
          @pointerleave="$emit('hover', null)"
          @click="onClick"
        >
          <g v-for="tick in yTicks" :key="`y${tick.value}`">
            <line class="grid" :x1="PAD.left" :x2="width - PAD.right" :y1="tick.at" :y2="tick.at" />
            <text :x="PAD.left - 6" :y="tick.at + 4" text-anchor="end">{{ tick.value }}</text>
          </g>
          <text
            v-for="tick in xTicks"
            :key="`x${tick.value}`"
            :x="tick.at"
            :y="HEIGHT - 8"
            text-anchor="middle"
          >{{ tick.text }}</text>

          <!-- One path, however many players there are. -->
          <path class="dots" :d="dots" />
          <g v-if="base">
            <line class="own" :x1="PAD.left" :x2="width - PAD.right" :y1="baseAt" :y2="baseAt" />
            <text class="own-name" :x="PAD.left + 4" :y="baseAt + (baseAt > HEIGHT - 44 ? -6 : 14)">
              {{ surname(base.player.name) }} {{ base.rating }}
            </text>
          </g>
          <template v-if="chosen">
            <circle class="ring" :cx="chosen.x" :cy="chosen.y" r="8" />
            <text
              class="name"
              :x="chosen.x + (chosen.x > width * 0.6 ? -13 : 13)"
              :y="chosen.y - 6"
              :text-anchor="chosen.x > width * 0.6 ? 'end' : 'start'"
            >{{ surname(chosen.name) }}</text>
          </template>
          <circle v-if="pointed" class="ring" :cx="pointed.x" :cy="pointed.y" r="8" />
        </svg>
        <div v-if="pointed" class="chart__tip" :style="tipStyle">
          <b>{{ pointed.name }}</b>
          <span>{{ pointed.rating }}, age {{ pointed.age || '–' }}, {{ feeOfPoint(pointed) }}</span>
        </div>
      </template>
    </div>
  </section>
</template>

<script>
import { computed, defineComponent, onBeforeUnmount, onMounted, ref } from 'vue'
import { formatCurrency } from '../../../utils/currencyUtils'
import { hasNoClub } from '../../../utils/playerFilter'
import { axisTicks } from '../../performance/ranking'
import { feeOf, surname } from '../need'

const PAD = { top: 12, right: 18, bottom: 28, left: 26 }
const HEIGHT = 236
const HOVER_RADIUS = 20
const TIP_WIDTH = 190

// Fees run from thousands to millions, so their axis is logarithmic.
function feeTicks(low, high) {
  const ticks = []
  for (let unit = 10 ** Math.floor(low); unit <= 10 ** high; unit *= 10) {
    for (const value of high - low > 2 ? [unit] : [unit, 3 * unit]) {
      const at = Math.log10(value)
      if (at >= low && at <= high) ticks.push([at, value])
    }
  }
  return ticks
}

export default defineComponent({
  name: 'ResultsChart',
  props: {
    points: { type: Array, required: true }, // { uid, name, rating, age, fee, isFree, at }
    listed: { type: Array, required: true }, // those the table has, as { player, rating }
    byAge: { type: Boolean, default: false }, // instead of by fee
    base: { type: Object, default: null },
    selected: { type: [Number, String], default: null }, // uids
    hovered: { type: [Number, String], default: null },
    currencySymbol: { type: String, required: true },
  },
  emits: ['select', 'hover'],
  setup(props, { emit }) {
    const root = ref(null)
    const width = ref(320)
    let observer
    onMounted(() => {
      if (typeof ResizeObserver === 'undefined') return
      observer = new ResizeObserver(([entry]) => {
        width.value = Math.max(240, Math.round(entry.contentRect.width))
      })
      observer.observe(root.value)
    })
    onBeforeUnmount(() => observer?.disconnect())

    // Free players go at the left edge.
    const cheapest = computed(() =>
      props.points.reduce((low, { fee }) => (fee > 0 && fee < low ? fee : low), Infinity)
    )
    const positionOf = ({ age, fee }) =>
      props.byAge
        ? age
        : Math.log10(Math.max(cheapest.value === Infinity ? 1 : cheapest.value, fee))
    const values = computed(() =>
      props.points.map((point) => ({ ...point, value: positionOf(point) }))
    )

    const bounds = (key, margin, extra = []) => {
      let low = Math.min(...extra)
      let high = Math.max(...extra)
      for (const point of values.value) {
        low = Math.min(low, point[key])
        high = Math.max(high, point[key])
      }
      return [low - margin, high + margin]
    }
    const xBounds = computed(() => bounds('value', props.byAge ? 0.5 : 0.08))
    const yBounds = computed(() => {
      const extra = props.base ? [props.base.rating] : []
      const [low, high] = bounds('rating', 0, extra)
      const margin = Math.max(1, (high - low) * 0.1)
      return [low - margin, high + margin]
    })
    const xAt = (value) => {
      const [low, high] = xBounds.value
      return PAD.left + ((value - low) / (high - low)) * (width.value - PAD.left - PAD.right)
    }
    const yAt = (rating) => {
      const [low, high] = yBounds.value
      return HEIGHT - PAD.bottom - ((rating - low) / (high - low)) * (HEIGHT - PAD.bottom - PAD.top)
    }

    const place = (point) => ({
      ...point,
      x: Math.round(xAt(point.value)),
      y: Math.round(yAt(point.rating)),
    })
    const placed = computed(() => values.value.map(place))
    const dots = computed(() =>
      [...new Set(placed.value.map(({ x, y }) => `M${x} ${y}h0`))].join('')
    )
    // Of players in the same place only one is a point; the others are looked up in the table.
    const find = (uid) => {
      if (uid === null) return null
      const point = placed.value.find((other) => other.uid === uid)
      if (point) return point
      const listed = props.listed.find(({ player }) => player.uid === uid)
      if (!listed) return null
      const { player, rating } = listed
      const own = { uid, name: player.name, rating, age: player.age, fee: feeOf(player) }
      if (props.byAge ? !(own.age > 0) : own.fee === null) return null
      return place({ ...own, isFree: hasNoClub(player), value: positionOf(own) })
    }
    const pointed = computed(() => find(props.hovered))

    const xTicks = computed(() => {
      const [low, high] = xBounds.value
      if (props.byAge) {
        return axisTicks(low, high, 7)
          .filter(Number.isInteger)
          .map((age) => ({ value: age, at: xAt(age), text: age }))
      }
      return feeTicks(low, high).map(([at, fee]) => ({
        value: fee,
        at: xAt(at),
        text: formatCurrency(fee, props.currencySymbol),
      }))
    })
    const yTicks = computed(() =>
      axisTicks(...yBounds.value)
        .filter(Number.isInteger)
        .map((value) => ({ value, at: yAt(value) }))
    )

    const nearest = (event) => {
      const box = event.currentTarget.getBoundingClientRect()
      const x = ((event.clientX - box.left) * width.value) / box.width
      const y = ((event.clientY - box.top) * HEIGHT) / box.height
      let best = null
      let bestDistance = HOVER_RADIUS ** 2
      for (const point of placed.value) {
        const distance = (point.x - x) ** 2 + (point.y - y) ** 2
        if (distance < bestDistance) {
          best = point
          bestDistance = distance
        }
      }
      return best
    }
    const onClick = (event) => {
      const point = nearest(event)
      if (point) emit('select', point.uid, point.at)
    }

    return {
      PAD,
      HEIGHT,
      root,
      width,
      title: computed(() => (props.byAge ? 'Rating by age' : 'Rating by fee')),
      placed,
      dots,
      chosen: computed(() => find(props.selected)),
      pointed,
      baseAt: computed(() => (props.base ? yAt(props.base.rating) : 0)),
      xTicks,
      yTicks,
      nearest,
      onClick,
      tipStyle: computed(() => ({
        left: `${Math.max(0, Math.min(pointed.value.x + 14, width.value - TIP_WIDTH))}px`,
        top: `${pointed.value.y + 14}px`,
      })),
      surname,
      feeOfPoint: ({ fee, isFree }) => {
        if (isFree) return 'Free'
        return fee === null ? 'Unknown' : formatCurrency(fee, props.currencySymbol)
      },
    }
  },
})
</script>

<style lang="scss" scoped>
.chart {
  padding: 12px 14px 8px;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-md);
  background: var(--surface-card);

  h2 {
    margin: 0 0 4px;
    font-size: 0.875rem;
    font-weight: 700;
    line-height: 1.4;
    color: var(--text-primary);
  }

  p {
    margin: 0;
    padding: 24px 0;
    color: var(--text-secondary);
    font-size: 0.85rem;
  }

  &__plot {
    position: relative;
    min-width: 0;
  }

  &__tip {
    position: absolute;
    z-index: 2;
    display: grid;
    width: 190px;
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
    cursor: pointer;
  }

  text {
    font-size: 11px;
    fill: var(--text-secondary);
  }

  .grid {
    stroke: var(--surface-border);
  }

  .dots {
    fill: none;
    stroke: var(--accent);
    stroke-width: 8;
    stroke-linecap: round;
    opacity: 0.55;
  }

  .own {
    stroke: var(--scout-own);
    stroke-width: 1.5;
    stroke-dasharray: 5 4;
  }

  .own-name,
  .name {
    paint-order: stroke;
    stroke: var(--surface-card);
    stroke-width: 4px;
    stroke-linejoin: round;
    font-weight: 600;
  }

  .own-name {
    fill: var(--scout-own);
  }

  .name {
    fill: var(--text-primary);
  }

  .ring {
    fill: none;
    stroke: var(--text-primary);
    stroke-width: 2;
  }
}
</style>
