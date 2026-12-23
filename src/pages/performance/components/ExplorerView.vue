<template>
  <div class="explorer">
    <div class="explorer__main">
      <section class="explorer__card">
        <div class="explorer__chart-head">
          <q-select
            v-model="chart"
            :options="charts"
            option-label="title"
            aria-label="Chart"
            dense
            borderless
            options-dense
            class="explorer__chart-select"
          />
          <div class="explorer__legend">
            <span><i class="leader" />Top {{ LEADERS }} on the list</span>
            <span v-if="ownClub"><i class="own" />{{ ownClub }}</span>
          </div>
        </div>
        <PerformanceScatter
          :players="players"
          :chart="chart"
          :leaders="leaderPlayers"
          :selected="hovered || active"
          :own-club="ownClub"
          @select="$emit('select', $event)"
        />
      </section>

      <section class="explorer__card">
        <SegmentedControl v-model="statKey" :options="statOptions" label="Rank players by" />
        <ol class="explorer__list">
          <li v-for="({ player, value }, index) in leaders" :key="player.UID ?? index">
            <button
              type="button"
              class="explorer__row"
              :class="{ 'explorer__row--active': player === active }"
              :aria-pressed="player === active"
              @click="$emit('select', player)"
              @mouseenter="hovered = player"
              @mouseleave="hovered = null"
            >
              <span class="explorer__rank">{{ index + 1 }}</span>
              <span class="explorer__who">
                <b>{{ player.name }}</b>
                <small><i v-if="ownClub && player.club === ownClub" class="own" />{{ player.club || 'No club' }}</small>
              </span>
              <span class="explorer__value">{{ formatStat(stat, value) }}</span>
            </button>
          </li>
        </ol>
        <p v-if="leaders.length === 0" class="explorer__empty">
          Nobody shown has this stat.
        </p>
      </section>
    </div>

    <PlayerSummary
      v-if="active"
      :player="active"
      :stats="category.stats"
      :percentiles="percentiles.get(active)"
      @open="$emit('open', $event)"
    />
  </div>
</template>

<script>
import { computed, defineComponent, ref, shallowRef, watch } from 'vue'
import { formatStat, hasStat, percentilesByPlayer, rankPlayers } from '../ranking'
import PerformanceScatter from './PerformanceScatter.vue'
import PlayerSummary from './PlayerSummary.vue'
import SegmentedControl from './SegmentedControl.vue'

const LEADERS = 10

export default defineComponent({
  name: 'ExplorerView',
  components: { PerformanceScatter, PlayerSummary, SegmentedControl },
  props: {
    players: { type: Array, required: true },
    category: { type: Object, required: true },
    selected: { type: Object, default: null },
    ownClub: { type: String, default: '' },
  },
  emits: ['select', 'open'],
  setup(props) {
    // Charts of stats that the import does not have are left out.
    const charts = computed(() =>
      props.category.charts.filter(
        ({ x, y }) => hasStat(props.players, x) && hasStat(props.players, y)
      )
    )
    const pickedChart = shallowRef(null)
    const chart = computed({
      get: () =>
        charts.value.includes(pickedChart.value)
          ? pickedChart.value
          : (charts.value[0] ?? props.category.charts[0]),
      set: (picked) => {
        pickedChart.value = picked
      },
    })
    const statKey = ref(props.category.leaders[0].key)
    const hovered = shallowRef(null)
    watch(
      () => props.category,
      (category) => {
        statKey.value = category.leaders[0].key
        hovered.value = null
      }
    )

    const stat = computed(
      () =>
        props.category.leaders.find(({ key }) => key === statKey.value) ?? props.category.leaders[0]
    )
    const leaders = computed(() => rankPlayers(props.players, stat.value).slice(0, LEADERS))
    const percentiles = computed(() => percentilesByPlayer(props.players, props.category.stats))
    // Until a player is picked, or once a filter hides them, show the leader.
    const active = computed(() =>
      percentiles.value.has(props.selected) ? props.selected : leaders.value[0]?.player
    )

    return {
      LEADERS,
      charts,
      chart,
      statKey,
      stat,
      hovered,
      leaders,
      leaderPlayers: computed(() => leaders.value.map(({ player }) => player)),
      percentiles,
      active,
      statOptions: computed(() =>
        props.category.leaders.map(({ key, name }) => ({ value: key, label: name }))
      ),
      formatStat,
    }
  },
})
</script>

<style lang="scss" scoped>
.explorer {
  container-type: inline-size;
  display: grid;
  gap: 16px;

  &__main {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
  }

  @container (min-width: 760px) {
    &__main {
      grid-template-columns: minmax(0, 1.7fr) minmax(300px, 1fr);
    }
  }

  &__card {
    min-width: 0;
    padding: 16px;
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-md);
    background: var(--surface-card);
  }

  &__chart-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 4px 16px;
    margin-bottom: 8px;
  }

  &__chart-select {
    font-weight: 600;
  }

  &__legend {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    font-size: 0.8rem;
    color: var(--text-secondary);
  }

  i.leader,
  i.own {
    display: inline-block;
    width: 8px;
    height: 8px;
    margin-right: 6px;
    border-radius: 50%;
    background: var(--accent);
  }

  i.own {
    background: var(--perf-own);
  }

  &__list {
    margin: 10px 0 0;
    padding: 0;
    list-style: none;
  }

  &__row {
    display: grid;
    grid-template-columns: 22px minmax(0, 1fr) auto;
    gap: 10px;
    align-items: center;
    width: 100%;
    padding: 5px 8px;
    border: 0;
    border-radius: var(--radius-sm);
    background: none;
    color: var(--text-primary);
    font: inherit;
    text-align: left;
    cursor: pointer;

    &:hover,
    &--active {
      background: var(--accent-soft-strong);
    }

    &:focus-visible {
      outline: 2px solid var(--accent);
    }
  }

  &__rank {
    text-align: right;
    color: var(--text-secondary);
    font-variant-numeric: tabular-nums;
  }

  &__who {
    b,
    small {
      display: block;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      line-height: 1.35;
    }

    b {
      font-weight: 600;
    }

    small {
      font-size: 0.8rem;
      color: var(--text-secondary);
    }
  }

  &__value {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  &__empty {
    padding: 24px 8px;
    color: var(--text-secondary);
  }
}
</style>
