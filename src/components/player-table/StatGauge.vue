<template>
  <div class="stat-gauge-wrap">
    <svg :style="{ '--gauge-size': `${size}px` }" :viewBox="`0 0 ${size} ${size}`">
      <!-- Track ring -->
      <circle
        :cx="center"
        :cy="center"
        :r="radius"
        fill="none"
        :stroke="isDark ? 'rgba(255,255,255,0.12)' : 'rgba(0,0,0,0.1)'"
        :stroke-width="strokeWidth"
      />
      <!-- Progress arc -->
      <circle
        v-if="hasValue"
        :cx="center"
        :cy="center"
        :r="radius"
        fill="none"
        :stroke="gaugeColor"
        :stroke-opacity="quiet && fraction < 0.8 ? 0.45 : 1"
        :stroke-width="strokeWidth"
        stroke-linecap="round"
        :stroke-dasharray="circumference"
        :stroke-dashoffset="dashOffset"
        :transform="`rotate(-90 ${center} ${center})`"
      />
      <!-- Value label -->
      <text
        :x="center"
        :y="center"
        text-anchor="middle"
        dominant-baseline="central"
        :font-size="textSize"
        font-weight="700"
        font-family="inherit"
        :fill="isDark ? 'rgba(255,255,255,0.9)' : '#1e293b'"
      >{{ label }}</text>
    </svg>
  </div>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed } from 'vue'
import { getRatingColour } from '../../utils/colourSets'

export default {
  name: 'StatGauge',
  props: {
    value: { type: Number, default: null },
    max: { type: Number, default: 100 },
    size: { type: Number, default: 46 },
    strokeWidth: { type: Number, default: 3 },
    // Dims all but the high values, so that those stand out.
    quiet: { type: Boolean, default: false },
  },
  setup(props) {
    const $q = useQuasar()
    const isDark = computed(() => $q.dark.isActive)

    const center = computed(() => props.size / 2)
    const radius = computed(() => (props.size - props.strokeWidth) / 2)
    const circumference = computed(() => 2 * Math.PI * radius.value)

    const hasValue = computed(
      () => props.value !== null && props.value !== undefined && !Number.isNaN(props.value)
    )

    const fraction = computed(() => {
      if (!hasValue.value) return 0
      return Math.min(Math.max(props.value / props.max, 0), 1)
    })

    const dashOffset = computed(() => circumference.value * (1 - fraction.value))

    const label = computed(() => {
      if (!hasValue.value) return '-'
      return String(Math.round(props.value))
    })

    const textSize = computed(() => {
      const digits = label.value.length
      if (digits >= 3) return props.size * 0.3
      return props.size * 0.37
    })

    const gaugeColor = computed(() => getRatingColour(props.value, props.max))

    return {
      isDark,
      center,
      radius,
      circumference,
      hasValue,
      fraction,
      dashOffset,
      label,
      textSize,
      gaugeColor,
    }
  },
}
</script>

<style scoped>
.stat-gauge-wrap {
  display: flex;
  align-items: center;
  justify-content: center;
}

.stat-gauge-wrap svg {
  width: calc(var(--gauge-size) * var(--table-scale, 1));
  height: calc(var(--gauge-size) * var(--table-scale, 1));
}

:global(body.density-compact .stat-gauge-wrap svg) {
  max-height: calc(32px * var(--table-scale, 1));
}
</style>
