<template>
  <div class="stat-bars">
    <div v-for="row in rows" :key="row.key" class="stat-bars__row">
      <span>{{ row.label }}</span>
      <div class="stat-bars__bar">
        <i :style="{ width: `${row.value ?? 0}%` }" />
        <s v-if="row.own !== null" :style="{ left: `calc(${row.own}% - 1.5px)` }" />
      </div>
      <b>{{ row.value ?? '–' }}</b>
      <span v-if="own" class="stat-bars__gap" :class="gapClass(row.gap)">
        {{ row.gap === null ? '' : signed(row.gap) }}
      </span>
    </div>
  </div>
</template>

<script>
import { computed, defineComponent } from 'vue'
import { gapClass, signed, statOf, statsFor } from '../need'

/** A player's main stats as bars, with a mark on each where one of the squad stands. */
export default defineComponent({
  name: 'StatBars',
  props: {
    player: { type: Object, required: true },
    own: { type: Object, default: null },
    goalkeeper: { type: Boolean, default: false },
  },
  setup(props) {
    const rows = computed(() =>
      statsFor(props.goalkeeper ? 'GK' : null).map((stat) => {
        const value = statOf(props.player, stat.key)
        const own = props.own && statOf(props.own, stat.key)
        return { ...stat, value, own, gap: value === null || own === null ? null : value - own }
      })
    )
    return { rows, gapClass, signed }
  },
})
</script>

<style lang="scss" scoped>
.stat-bars {
  font-size: 0.8rem;
  font-variant-numeric: tabular-nums;
  color: var(--text-secondary);

  &__row {
    display: grid;
    grid-template-columns: 80px minmax(0, 1fr) 24px 30px;
    gap: 8px;
    align-items: center;
    height: 25px;
  }

  b,
  &__gap {
    text-align: right;
  }

  b {
    color: var(--text-primary);
  }

  &__bar {
    position: relative;
    height: 7px;
    border-radius: 4px;
    background: var(--accent-soft-strong);

    i {
      display: block;
      height: 100%;
      border-radius: 4px;
      background: var(--accent);
    }

    s {
      position: absolute;
      top: -4px;
      bottom: -4px;
      width: 3px;
      border-radius: 2px;
      background: var(--scout-own);
    }
  }
}
</style>
