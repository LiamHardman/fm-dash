<template>
  <section class="squad-strip" aria-label="Your squad">
    <header>
      <b>Your squad, weakest starter first</b>
      <span><i class="dot" />Starter <i class="dot dot--cover" />Best cover</span>
    </header>
    <div class="squad-strip__cells">
      <button
        v-for="cell in cells"
        :key="cell.position"
        type="button"
        :aria-pressed="cell.position === position"
        :title="cell.names"
        @click="$emit('select', cell.position)"
      >
        <span class="squad-strip__head">
          <b>{{ cell.position }}</b>
          <span><b>{{ cell.starters.map((s) => s.rating).join('  ') || '–' }}</b> {{ cell.cover[0]?.rating ?? '–' }}</span>
        </span>
        <span class="squad-strip__track">
          <i v-if="cell.gap" class="gap" :style="cell.gap" />
          <i v-if="cell.cover[0]" class="dot dot--cover" :style="{ left: at(cell.cover[0].rating) }" />
          <i v-for="(starter, i) in cell.starters" :key="i" class="dot" :style="{ left: at(starter.rating) }" />
        </span>
        <small>{{ cell.note }}</small>
      </button>
    </div>
  </section>
</template>

<script>
import { computed, defineComponent } from 'vue'

export default defineComponent({
  name: 'SquadStrip',
  props: {
    positions: { type: Array, required: true }, // from squadStrip
    position: { type: String, default: null }, // the selected one
  },
  emits: ['select'],
  setup(props) {
    // The track fits this squad, whether it plays at the top or far below.
    const scale = computed(() => {
      const ratings = props.positions
        .flatMap(({ starters, cover }) => [...starters, ...cover.slice(0, 1)])
        .map(({ rating }) => rating)
      const low = Math.min(...ratings)
      return { low, span: Math.max(20, Math.max(...ratings) - low) }
    })
    const percent = (rating) => 5 + ((rating - scale.value.low) / scale.value.span) * 90
    const at = (rating) => `${percent(rating)}%`

    const cells = computed(() =>
      props.positions.map((cell) => {
        const { starters, cover } = cell
        const ratings = [...starters, ...cover.slice(0, 1)].map(({ rating }) => percent(rating))
        const [low, high] = [Math.min(...ratings), Math.max(...ratings)]
        return {
          ...cell,
          names: [...starters, ...cover.slice(0, 1)]
            .map(({ player, rating }) => `${player.name} ${rating}`)
            .join(', '),
          gap: ratings.length > 1 && { left: `${low}%`, width: `${high - low}%` },
        }
      })
    )
    return { cells, at }
  },
})
</script>

<style lang="scss" scoped>
.squad-strip {
  overflow: hidden;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-md);
  background: var(--surface-card);
  color: var(--text-secondary);

  b {
    color: var(--text-primary);
  }

  header {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 4px 18px;
    padding: 12px 16px 0;
    font-size: 0.82rem;

    .dot {
      display: inline-block;
      margin: 0 5px 0 10px;
    }
  }

  &__cells {
    display: flex;
    overflow-x: auto;
    padding: 6px 6px 8px;
  }

  button {
    flex: 1 0 118px;
    min-width: 0;
    padding: 6px 10px 8px;
    border: 0;
    border-left: 1px solid var(--surface-border);
    border-radius: var(--radius-sm);
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;

    &:first-child {
      border-left-color: transparent;
    }

    &:hover {
      background: var(--accent-soft);
    }

    &:focus-visible {
      outline: 2px solid var(--accent);
      outline-offset: -2px;
    }

    &[aria-pressed='true'] {
      background: var(--accent-soft-strong);
      box-shadow: inset 0 0 0 1.5px var(--accent);
    }
  }

  &__head {
    display: flex;
    justify-content: space-between;
    gap: 6px;
    white-space: pre;
    font-size: 0.875rem;
    font-variant-numeric: tabular-nums;
  }

  &__track {
    position: relative;
    display: block;
    height: 22px;
    margin: 3px 0 5px;

    &::before {
      content: '';
      position: absolute;
      inset: 10px 0 auto;
      height: 2px;
      background: var(--surface-border-strong);
    }

    .dot {
      position: absolute;
      top: 6px;
      margin-left: -5px;
    }

    .gap {
      position: absolute;
      top: 10px;
      height: 2px;
      background: var(--scout-own);
      opacity: 0.55;
    }
  }

  small {
    display: block;
    min-height: 2.7em;
    font-size: 0.75rem;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
}

.dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: var(--scout-own);
  box-shadow: 0 0 0 1.5px var(--surface-card);

  &--cover {
    border: 2px solid var(--scout-own);
    background: var(--surface-card);
    box-shadow: none;
  }
}
</style>
