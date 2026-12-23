<template>
  <div class="stat-table">
    <div class="stat-table__layout">
      <section class="stat-table__card">
        <div class="stat-table__scroll">
          <table>
            <thead>
              <tr>
                <th scope="col"><span class="sr-only">Rank</span></th>
                <th scope="col" class="player">Player</th>
                <th scope="col" :aria-sort="sortKey === AVERAGE ? 'descending' : 'none'">
                  <button type="button" :class="{ active: sortKey === AVERAGE }" @click="sortBy(AVERAGE)">
                    Average<small>{{ sortKey === AVERAGE ? '▾' : 'percentile' }}</small>
                    <q-tooltip>Mean percentile, for players with all of these stats</q-tooltip>
                  </button>
                </th>
                <th
                  v-for="column in columns"
                  :key="column.key"
                  scope="col"
                  :aria-sort="ariaSort(column)"
                >
                  <svg viewBox="0 0 80 26" preserveAspectRatio="none" aria-hidden="true">
                    <rect
                      v-for="(bar, i) in column.bars"
                      :key="i"
                      :x="i * 4"
                      :y="26 - bar.height"
                      width="3"
                      :height="bar.height"
                      :class="{ here: bar.here }"
                    />
                  </svg>
                  <button type="button" :class="{ active: sortKey === column.key }" @click="sortBy(column.key)">
                    {{ column.name }}<small>{{ sortKey === column.key ? '▾' : column.unit }}</small>
                  </button>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="row in visibleRows"
                :key="row.player.UID ?? row.rank"
                :class="{ selected: row.player === active, own: isOwn(row.player) }"
                @click="$emit('select', row.player)"
              >
                <td class="rank">{{ row.rank }}</td>
                <td class="player">
                  <button type="button" :aria-pressed="row.player === active">
                    <b>{{ row.player.name }}</b><small>{{ row.player.club }}</small>
                  </button>
                </td>
                <td class="mean">{{ row.average ?? '–' }}</td>
                <td v-for="cell in row.cells" :key="cell.key" class="heat" :style="{ '--level': cell.level }">
                  {{ cell.text }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="stat-table__foot">
          <q-btn
            v-if="rows.length > shown"
            outline
            no-caps
            color="primary"
            :label="`Show ${Math.min(PAGE, rows.length - shown)} more`"
            @click="shown += PAGE"
          />
          <q-toggle v-if="ownClub" v-model="onlyOwn" dense :label="`Only ${ownClub}`" />
          <span class="stat-table__key">Lower percentile <i /> Higher</span>
        </div>
      </section>
      <PlayerSummary
        v-if="active"
        class="stat-table__side"
        :player="active"
        :stats="category.stats"
        :percentiles="percentiles.get(active)"
        @open="$emit('open', $event)"
      />
    </div>
  </div>
</template>

<script>
import { computed, defineComponent, ref, watch } from 'vue'
import {
  averagePercentile,
  formatStat,
  hasStat,
  percentilesByPlayer,
  rankPlayers,
  readStat,
} from '../ranking'
import PlayerSummary from './PlayerSummary.vue'

const PAGE = 25
const BARS = 20
const AVERAGE = 'average'

export default defineComponent({
  name: 'StatTableView',
  components: { PlayerSummary },
  props: {
    players: { type: Array, required: true },
    category: { type: Object, required: true },
    selected: { type: Object, default: null },
    ownClub: { type: String, default: '' },
  },
  emits: ['select', 'open'],
  setup(props) {
    const sortKey = ref(AVERAGE)
    const shown = ref(PAGE)
    const onlyOwn = ref(false)
    const sortBy = (key) => {
      sortKey.value = key
    }
    watch(
      () => props.category,
      () => {
        sortKey.value = AVERAGE
      }
    )
    watch([() => props.players, sortKey, onlyOwn], () => {
      shown.value = PAGE
    })

    const isOwn = (player) => Boolean(props.ownClub) && player.club === props.ownClub
    const percentiles = computed(() => percentilesByPlayer(props.players, props.category.stats))
    const averages = computed(() => {
      const recorded = props.category.stats.filter((stat) => hasStat(props.players, stat))
      return new Map(
        props.players.map((player) => [
          player,
          averagePercentile(percentiles.value.get(player), recorded),
        ])
      )
    })
    const ranked = computed(() => {
      const stat = props.category.stats.find(({ key }) => key === sortKey.value)
      if (stat) return rankPlayers(props.players, stat).map(({ player }) => player)
      return props.players
        .filter((player) => averages.value.get(player) !== null)
        .sort((a, b) => averages.value.get(b) - averages.value.get(a))
    })
    // Ranks are among everyone, also while only the user's own club is listed.
    const rows = computed(() =>
      ranked.value
        .map((player, index) => ({ player, rank: index + 1 }))
        .filter(({ player }) => !onlyOwn.value || isOwn(player))
    )
    const visibleRows = computed(() =>
      rows.value.slice(0, shown.value).map((row) => ({
        ...row,
        average: averages.value.get(row.player),
        cells: props.category.stats.map((stat) => ({
          key: stat.key,
          text: formatStat(stat, readStat(row.player, stat.key)),
          level: ((percentiles.value.get(row.player)[stat.key] ?? 0) / 100) ** 2,
        })),
      }))
    )
    const active = computed(() =>
      percentiles.value.has(props.selected) ? props.selected : rows.value[0]?.player
    )

    // How the players spread over each stat, worst to best.
    const spreads = computed(() =>
      props.category.stats.map((stat) => {
        const all = rankPlayers(props.players, stat)
        const worst = all.at(-1)?.value ?? 0
        const range = (all[0]?.value ?? 0) - worst || 1
        const barOf = (value) => Math.min(BARS - 1, Math.floor(((value - worst) / range) * BARS))
        const counts = new Array(BARS).fill(0)
        for (const { value } of all) counts[barOf(value)]++
        return { stat, counts, highest: Math.max(1, ...counts), barOf }
      })
    )
    const columns = computed(() =>
      spreads.value.map(({ stat, counts, highest, barOf }) => {
        const value = active.value ? readStat(active.value, stat.key) : null
        const here = value === null ? -1 : barOf(value)
        return {
          ...stat,
          bars: counts.map((count, i) => ({
            here: i === here,
            height: i === here ? 26 : count && Math.max(1.5, (count / highest) * 24),
          })),
        }
      })
    )
    const ariaSort = (column) => {
      if (sortKey.value !== column.key) return 'none'
      return column.lowerIsBetter ? 'ascending' : 'descending'
    }

    return {
      PAGE,
      AVERAGE,
      sortKey,
      sortBy,
      ariaSort,
      shown,
      onlyOwn,
      isOwn,
      percentiles,
      rows,
      visibleRows,
      active,
      columns,
    }
  },
})
</script>

<style lang="scss" scoped>
.stat-table {
  container-type: inline-size;

  &__layout {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
    align-items: start;
  }

  @container (min-width: 980px) {
    &__layout {
      grid-template-columns: minmax(0, 1fr) 270px;
    }

    &__side {
      position: sticky;
      top: 66px;
    }
  }

  &__card {
    min-width: 0;
    padding: 12px;
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-md);
    background: var(--surface-card);
  }

  &__scroll {
    overflow-x: auto;
  }

  &__foot {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 20px;
    margin-top: 12px;
    color: var(--text-primary);
  }

  &__key {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-left: auto;
    font-size: 0.8rem;
    color: var(--text-secondary);

    i {
      width: 90px;
      height: 9px;
      border-radius: 2px;
      background: linear-gradient(
        90deg,
        var(--surface-raised),
        color-mix(in srgb, var(--perf-heat) var(--perf-heat-max), var(--surface-raised))
      );
    }
  }

  table {
    width: 100%;
    border-collapse: separate;
    border-spacing: 2px 1px;
    font-size: var(--density-font-size);
    font-variant-numeric: tabular-nums;
    color: var(--text-primary);
  }

  th {
    padding: 0;
    vertical-align: bottom;
    text-align: right;
    font-weight: 500;
    color: var(--text-secondary);

    &.player {
      padding: 4px 8px;
      text-align: left;
    }

    &:has(svg) {
      vertical-align: top;
    }

    svg {
      display: block;
      width: 100%;
      height: 26px;
      fill: var(--perf-crowd);
    }

    .here {
      fill: var(--text-primary);
    }

    button {
      position: relative;
      width: 100%;
      padding: 4px 6px;
      text-align: right;
      line-height: 1.2;

      &:hover,
      &.active {
        color: var(--text-primary);
      }

      &.active {
        font-weight: 700;
      }
    }

    small {
      display: block;
      min-height: 1.2em;
      font-size: 0.75rem;
    }
  }

  button:not(.q-btn) {
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;

    &:focus-visible {
      outline: 2px solid var(--accent);
      outline-offset: -2px;
    }
  }

  td {
    height: calc(var(--density-row-height) - 10px);
    padding: 0 8px;
    text-align: right;
    white-space: nowrap;

    &.rank,
    &.mean {
      color: var(--text-secondary);
    }

    &.player {
      max-width: 215px;
      padding: 0;
      text-align: left;

      button {
        width: 100%;
        height: 100%;
        padding: 0 8px;
        overflow: hidden;
        text-align: left;
        text-overflow: ellipsis;
      }

      b {
        font-weight: 600;
      }

      small {
        margin-left: 8px;
        font-size: 0.8rem;
        color: var(--text-secondary);
      }
    }

    &.heat {
      min-width: 68px;
      background: color-mix(
        in srgb,
        var(--perf-heat) calc(var(--level) * var(--perf-heat-max)),
        var(--surface-raised)
      );
    }
  }

  tbody tr {
    cursor: pointer;

    &:hover td {
      box-shadow:
        inset 0 1px var(--text-muted),
        inset 0 -1px var(--text-muted);
    }

    &.selected td {
      box-shadow:
        inset 0 1px var(--text-primary),
        inset 0 -1px var(--text-primary);
    }

    &.own b {
      color: var(--perf-own);
    }
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
}
</style>
