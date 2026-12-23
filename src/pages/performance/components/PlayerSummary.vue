<template>
  <section class="player-summary" aria-label="Selected player">
    <div class="player-summary__content">
      <div class="player-summary__who">
        <h2>{{ player.name }}</h2>
        <p>{{ player.club || 'No club' }}<br />{{ player.position }}</p>
      </div>
      <dl class="player-summary__facts">
        <div v-for="fact in facts" :key="fact.label">
          <dd>{{ fact.value }}</dd>
          <dt>{{ fact.label }}</dt>
        </div>
      </dl>
      <div class="player-summary__stats">
        <div v-for="row in rows" :key="row.key" class="player-summary__stat">
          <div><span>{{ row.name }}</span><b>{{ row.text }}</b></div>
          <div class="player-summary__track"><i :style="{ width: `${row.percentile ?? 0}%` }" /></div>
          <q-tooltip v-if="row.percentile !== undefined">
            Percentile {{ row.percentile }} of the players shown
          </q-tooltip>
        </div>
      </div>
      <q-btn unelevated no-caps color="primary" label="Open player" @click="$emit('open', player)" />
    </div>
  </section>
</template>

<script>
import { computed, defineComponent } from 'vue'
import { getMinutesPlayed } from '../../../utils/playerUtils'
import { formatStat, readStat } from '../ranking'

export default defineComponent({
  name: 'PlayerSummary',
  props: {
    player: { type: Object, required: true },
    stats: { type: Array, required: true },
    percentiles: { type: Object, default: () => ({}) },
  },
  emits: ['open'],
  setup(props) {
    const facts = computed(() => [
      { label: 'Age', value: props.player.age || '–' },
      { label: 'Overall', value: props.player.Overall || '–' },
      { label: 'Minutes', value: getMinutesPlayed(props.player).toLocaleString() },
      { label: 'Avg rating', value: readStat(props.player, 'Av Rat')?.toFixed(2) ?? '–' },
    ])
    const rows = computed(() =>
      props.stats.map((stat) => ({
        ...stat,
        text: formatStat(stat, readStat(props.player, stat.key)),
        percentile: props.percentiles[stat.key],
      }))
    )
    return { facts, rows }
  },
})
</script>

<style lang="scss" scoped>
// Stacked in the Table's side column, in one row under the Explorer.
.player-summary {
  container-type: inline-size;
  padding: 16px;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-md);
  background: var(--surface-card);

  &__content {
    display: grid;
    gap: 16px 28px;
    align-items: center;
  }

  h2 {
    margin: 0;
    font-size: 1.15rem;
    font-weight: 700;
    line-height: 1.25;
    color: var(--text-primary);
  }

  p {
    margin: 4px 0 0;
    font-size: 0.85rem;
    color: var(--text-secondary);
  }

  &__facts {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 20px;
    margin: 0;

    dd {
      margin: 0;
      font-size: 1.15rem;
      font-weight: 600;
      color: var(--text-primary);
    }

    dt {
      font-size: 0.75rem;
      color: var(--text-secondary);
    }
  }

  &__stats {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
    gap: 12px 20px;
  }

  &__stat > div:first-child {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    font-size: 0.8rem;
    color: var(--text-secondary);

    b {
      color: var(--text-primary);
      font-variant-numeric: tabular-nums;
    }
  }

  &__track {
    height: 5px;
    margin-top: 5px;
    border-radius: 3px;
    background: var(--accent-soft-strong);

    i {
      display: block;
      height: 100%;
      border-radius: 3px;
      background: var(--accent);
    }
  }

  @container (min-width: 820px) {
    &__content {
      grid-template-columns: minmax(150px, auto) auto 1fr auto;
    }
  }
}
</style>
