<template>
  <div class="results">
    <table>
      <thead>
        <tr>
          <th
            v-for="column in columns"
            :key="column.key"
            scope="col"
            :class="column.class"
            :aria-sort="sort.key === column.key ? (sort.descending ? 'descending' : 'ascending') : null"
          >
            <button type="button" :title="column.title" @click="$emit('sort', column.key)">
              {{ column.label }}<span v-if="sort.key === column.key" aria-hidden="true">{{ sort.descending ? ' ▾' : ' ▴' }}</span>
            </button>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="row in rows"
          :key="row.key"
          :class="{ selected: row.player.uid === selected, hovered: row.player.uid === hovered }"
          @click="$emit('select', row.player.uid, row.at)"
          @mouseenter="$emit('hover', row.player.uid)"
          @mouseleave="$emit('hover', null)"
        >
          <td>
            <button type="button" class="results__name" :aria-pressed="row.player.uid === selected">
              <b><span>{{ row.player.name }}</span><abbr v-for="flag in row.flags" :key="flag.code" :title="flag.title" :class="flag.code">{{ flag.code }}</abbr></b>
              <small>{{ row.player.club || 'No club' }}, {{ row.positions }}</small>
            </button>
          </td>
          <td>{{ row.player.age || '–' }}</td>
          <td>
            <div class="results__rating" :class="{ 'results__rating--alone': row.gain === null }">
              <b>{{ row.rating }}</b>
              <template v-if="row.gain !== null">
                <span :class="gapClass(row.gain)">{{ signed(row.gain) }}</span>
                <span class="results__bar" :style="{ '--zero': `${zero}%` }">
                  <i :class="{ worse: row.gain < 0 }" :style="row.bar" />
                </span>
              </template>
            </div>
          </td>
          <td class="fee">{{ row.fee }}</td>
          <td class="wide" :title="row.wageHint">{{ row.wage }}</td>
          <td v-if="showContracts" class="wide">{{ row.contract }}</td>
          <td class="widest">{{ row.player.mbr || '–' }}</td>
          <td :class="valueColumn.class">{{ row.extra }}</td>
        </tr>
      </tbody>
    </table>
    <footer>
      <q-btn v-if="Math.min(total, MOST) > shown" outline no-caps :label="`Show ${Math.min(PAGE, total - shown)} more`" @click="showTo(shown + PAGE)" />
      <span v-if="base">+ and − compare with {{ base.player.name }}, {{ base.rating }}</span>
      <span v-if="hiddenWithoutFee">
        {{ hiddenWithoutFee.toLocaleString() }} more {{ hiddenWithoutFee === 1 ? 'has' : 'have' }} no fee in the save and
        {{ hiddenWithoutFee === 1 ? 'is' : 'are' }} hidden while a fee limit is set
      </span>
    </footer>
  </div>
</template>

<script>
import { computed, defineComponent, ref, watch } from 'vue'
import { getPlayerShortPositions } from '../../../composables/useBestXI'
import { isEstimateText, WAGE_ESTIMATE_HINT } from '../../../utils/currencyUtils'
import { describeInfCode, splitInfCodes } from '../../../utils/infFlags'
import { contractDaysOf, contractText } from '../../../utils/playerFacts'
import { feeText, gapClass, signed, wageText } from '../need'

const PAGE = 12
const MOST = 1000 // that the server gives

export default defineComponent({
  name: 'ResultsTable',
  props: {
    view: { type: String, required: true },
    results: { type: Array, required: true }, // the first, as { player, rating, value, peer? }
    total: { type: Number, required: true },
    search: { type: String, required: true }, // what the results are for
    sort: { type: Object, required: true },
    base: { type: Object, default: null }, // whom to compare with
    selected: { type: [Number, String], default: null }, // uids
    hovered: { type: [Number, String], default: null },
    showContracts: { type: Boolean, default: true },
    hiddenWithoutFee: { type: Number, default: 0 },
    currencySymbol: { type: String, required: true },
  },
  emits: ['sort', 'select', 'show', 'hover'],
  setup(props, { emit }) {
    const shown = ref(PAGE)
    const showTo = (count) => {
      shown.value = count
      emit('show', count)
    }
    watch(
      () => props.search,
      () => {
        shown.value = PAGE
      }
    )
    // A player selected in the chart may be further down the list.
    watch(
      () => props.selected,
      (uid) => {
        const index = props.results.findIndex(({ player }) => player.uid === uid)
        if (index >= shown.value) shown.value = Math.ceil((index + 1) / PAGE) * PAGE
      }
    )

    // The last column says why a player is in this view.
    const valueColumn = computed(() =>
      props.view === 'wonderkids'
        ? {
            key: 'peer',
            label: 'For their age',
            title:
              'Rating they should grow into, against the average of the players listed at that age',
          }
        : {
            key: 'value',
            label: 'Value score',
            title: 'Rating for the fee, from 0 to 100 across the whole market',
            class: props.view === 'bargains' ? '' : 'wide',
          }
    )
    const columns = computed(() =>
      [
        { key: 'name', label: 'Player' },
        { key: 'age', label: 'Age' },
        { key: 'rating', label: 'Rating' },
        { key: 'fee', label: 'Fee', class: 'fee' },
        { key: 'wage', label: 'Wage', title: 'A week', class: 'wide' },
        props.showContracts && { key: 'contract', label: 'Contract', class: 'wide' },
        { key: 'mbr', label: 'MBR', title: 'Moneyball Rating', class: 'widest' },
        valueColumn.value,
      ].filter(Boolean)
    )

    const visible = computed(() => props.results.slice(0, shown.value))
    // The bars share one scale, from the worst difference on show to the best.
    const scale = computed(() => {
      const gains = visible.value.map(({ rating }) => rating - (props.base?.rating ?? 0))
      const low = Math.min(0, ...gains)
      return { low, span: Math.max(1, ...gains) - low }
    })
    const zero = computed(() => (-scale.value.low / scale.value.span) * 100)
    const rows = computed(() =>
      visible.value.map((result, index) => {
        const { player, rating, value, peer } = result
        const gain = props.base ? rating - props.base.rating : null
        const width = (Math.abs(gain ?? 0) / scale.value.span) * 100
        return {
          ...result,
          key: `${player.uid}-${index}`,
          at: index,
          positions: getPlayerShortPositions(player).join(' '),
          flags: splitInfCodes(player.inf).map((code) => ({ code, title: describeInfCode(code) })),
          gain,
          bar: { left: `${gain < 0 ? zero.value - width : zero.value}%`, width: `${width}%` },
          fee: feeText(player, props.currencySymbol),
          wage: wageText(player, props.currencySymbol),
          wageHint: isEstimateText(player.wage) ? WAGE_ESTIMATE_HINT : undefined,
          contract: contractText(contractDaysOf(player)),
          extra: props.view === 'wonderkids' ? signed(peer ?? 0) : (value ?? '–'),
        }
      })
    )

    return { PAGE, MOST, shown, showTo, columns, valueColumn, rows, zero, gapClass, signed }
  },
})
</script>

<style lang="scss" scoped>
.results {
  container-type: inline-size;

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.875rem;
    font-variant-numeric: tabular-nums;
  }

  th {
    padding: 0;
    border-bottom: 1px solid var(--surface-border-strong);
    font-size: 0.78rem;
    font-weight: 500;
    line-height: 1.3;
    color: var(--text-secondary);
    text-align: right;

    button {
      width: 100%;
      padding: 8px;
      border: 0;
      background: none;
      color: inherit;
      font: inherit;
      text-align: inherit;
      white-space: nowrap;
      cursor: pointer;

      &:hover {
        color: var(--text-primary);
      }
    }

    &[aria-sort] button {
      color: var(--text-primary);
      font-weight: 700;
    }
  }

  td {
    height: 46px;
    padding: 0 8px;
    border-bottom: 1px solid var(--surface-border);
    text-align: right;
    white-space: nowrap;
  }

  th:first-child,
  td:first-child {
    text-align: left;
  }

  th:first-child button,
  td:first-child {
    padding-left: 16px;
  }

  // Takes the room the other columns leave, and shortens long names to fit it.
  td:first-child {
    width: 40%;
    max-width: 0;
  }

  tbody tr {
    cursor: pointer;

    &:hover,
    &.hovered {
      background: var(--accent-soft);
    }

    &.selected {
      background: var(--accent-soft-strong);

      td:first-child {
        box-shadow: inset 3px 0 var(--accent);
      }
    }
  }

  button:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }

  &__name {
    display: block;
    width: 100%;
    padding: 5px 0;
    border: 0;
    background: none;
    color: var(--text-primary);
    font: inherit;
    line-height: 1.3;
    text-align: left;
    cursor: pointer;

    small,
    span {
      display: block;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    b {
      display: flex;
      align-items: center;
      font-weight: 600;
    }

    small {
      font-size: 0.78rem;
      color: var(--text-secondary);
    }

    abbr {
      margin-left: 5px;
      padding: 0 4px;
      border: 1px solid var(--surface-border-strong);
      border-radius: 4px;
      color: var(--text-secondary);
      font-size: 0.69rem;
      font-weight: 400;
      text-decoration: none;

      &.Inj {
        border-color: currentColor;
        color: var(--scout-worse);
      }
    }
  }

  &__rating {
    display: grid;
    grid-template-columns: 22px 26px 66px;
    gap: 8px;
    align-items: center;
    justify-content: end;

    &--alone {
      grid-template-columns: 22px;
    }
  }

  &__bar {
    position: relative;
    height: 14px;

    &::before {
      content: '';
      position: absolute;
      top: -3px;
      bottom: -3px;
      left: var(--zero);
      width: 2px;
      background: var(--scout-own);
    }

    i {
      position: absolute;
      top: 2px;
      height: 10px;
      border-radius: 2px;
      background: var(--scout-better);

      &.worse {
        background: var(--text-muted);
      }
    }
  }

  footer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    padding: 10px 16px;
    color: var(--text-secondary);
    font-size: 0.8rem;
  }

  @container (max-width: 739px) {
    .widest {
      display: none;
    }
  }

  @container (max-width: 599px) {
    .wide {
      display: none;
    }

    td {
      padding: 0 5px;
    }

    th button {
      padding: 8px 5px;
    }

    // Off the edge, when it is the last column left.
    .fee:not(:has(~ :not(.wide, .widest))) {
      padding-right: 14px;
    }

    &__rating {
      grid-template-columns: 20px 24px 34px;
      gap: 5px;

      &--alone {
        grid-template-columns: 20px;
      }
    }
  }
}
</style>
