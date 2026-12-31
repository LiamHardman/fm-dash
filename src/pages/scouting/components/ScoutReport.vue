<template>
  <div class="report">
    <header>
      <div>
        <h2>Scout report for {{ team }}</h2>
        <p v-if="current.positionRationale">{{ current.positionRationale }}</p>
      </div>
      <SegmentedControl v-if="tabs.length > 1" v-model="tab" :options="tabs" label="Position" />
      <q-btn outline no-caps label="New search" @click="$emit('restart')" />
    </header>

    <div class="report__pick">
      <PlayerCards
        v-if="target"
        interactive
        :player="target"
        :currency-symbol="currencySymbol"
        :nation-flag-url="getFlagUrl(target.nationalityIso || target.nationality_fifa_code)"
        :dataset-id="datasetId"
        @click="$emit('open', target)"
      />
      <div class="report__case">
        <h3>Sign {{ pick.name }}</h3>
        <p class="report__verdict">
          <b>{{ pick.grade }}</b> {{ pick.signingScore }} out of 100, the scout's view of the signing for your
          brief and budget. It is not the player's rating.
        </p>
        <div v-for="bar in budgetBars" :key="bar.label" class="report__budget">
          <span>{{ bar.label }}</span>
          <span><b>{{ bar.used }}</b> of {{ bar.limit }}</span>
          <div :class="{ over: bar.percent > 100 }"><i :style="{ width: `${Math.min(100, bar.percent)}%` }" /></div>
        </div>
        <p v-if="pick.interest" :title="INTEREST_HINT">Interest in joining: <b>{{ interestText(pick.interest) }}</b>, a guess from reputations</p>
        <div class="report__points">
          <div>
            <h4>Strengths</h4>
            <ul><li v-for="(text, i) in pick.strengths" :key="i">{{ text }}</li></ul>
          </div>
          <div>
            <h4>Watch-outs</h4>
            <ul><li v-for="(text, i) in pick.watchOuts" :key="i">{{ text }}</li></ul>
          </div>
        </div>
      </div>
    </div>

    <section v-if="target && closest" class="report__compare">
      <h3>Against {{ closest.name }}, {{ closest.age }}, your closest player</h3>
      <StatBars :player="target" :own="closest" :goalkeeper="current.position === 'GK'" />
      <q-btn outline no-caps label="Compare every attribute" @click="$emit('compare', [target, closest])" />
    </section>

    <section v-if="current.runnersUp?.length">
      <h3>Also considered</h3>
      <button
        v-for="runner in current.runnersUp"
        :key="runner.uid"
        type="button"
        class="report__runner"
        :disabled="!find(runner)"
        @click="$emit('open', find(runner))"
      >
        <span>
          <b>{{ runner.name }}</b> {{ runner.club || 'No club' }}, {{ (runner.shortPositions || []).join(' ') }}
          <small v-if="runner.strengths?.[0]">{{ runner.strengths[0] }}</small>
        </span>
        <span><b>{{ runner.grade }}</b> {{ runner.signingScore }}/100</span>
        <span>{{ formatCurrency(runner.transferValueAmount, currencySymbol) }}</span>
      </button>
    </section>

    <section v-if="considered.length">
      <h3>Everyone the scout looked at ({{ considered.length }})</h3>
      <PlayerDataTable
        ref="playerTable"
        :players="considered"
        :currency-symbol="currencySymbol"
        :dataset-id="datasetId"
        default-sort-field="MBR"
        default-sort-direction="desc"
        @player-selected="$emit('open', $event)"
      />
    </section>
  </div>
</template>

<script>
import { computed, defineComponent, ref } from 'vue'
import PlayerCards from '../../../components/PlayerCards.vue'
import PlayerDataTable from '../../../components/PlayerDataTable.vue'
import { formatCurrency } from '../../../utils/currencyUtils'
import { getFlagUrl } from '../../../utils/flagUrl'
import { INTEREST_HINT, interestText } from '../../../utils/interest'
import SegmentedControl from '../../performance/components/SegmentedControl.vue'
import StatBars from './StatBars.vue'

/** What the scout answered. The texts and grades are the scout's; the players come from the save. */
export default defineComponent({
  name: 'ScoutReport',
  components: { PlayerCards, PlayerDataTable, SegmentedControl, StatBars },
  props: {
    report: { type: Object, required: true },
    budget: { type: Object, required: true }, // { fee, wage }
    team: { type: String, required: true },
    players: { type: Map, required: true }, // by uid
    currencySymbol: { type: String, required: true },
    datasetId: { type: String, required: true },
  },
  emits: ['open', 'compare', 'restart'],
  setup(props) {
    const tab = ref('0')
    const playerTable = ref(null)
    const tabs = computed(() =>
      props.report.recommendations.map(({ position }, i) => ({ value: String(i), label: position }))
    )
    const current = computed(() => props.report.recommendations[Number(tab.value)])
    const pick = computed(() => current.value.mainPick)

    const find = (named) => (named && props.players.get(String(named.uid))) || null

    const budgetBars = computed(() =>
      [
        ['Fee', pick.value.transferValueAmount || 0, props.budget.fee],
        [
          pick.value.wageIsEstimate ? 'Expected wage a week' : 'Wage a week',
          pick.value.wageAmount || 0,
          props.budget.wage,
        ],
      ].map(([label, used, limit]) => ({
        label,
        used: formatCurrency(used, props.currencySymbol),
        limit: formatCurrency(limit, props.currencySymbol),
        percent: limit > 0 ? (used / limit) * 100 : used > 0 ? 101 : 0,
      }))
    )

    return {
      tab,
      playerTable,
      // For the arrow keys of the player dialog, which is the page's.
      openBeside: (player, step) => playerTable.value?.openBeside(player, step),
      tabs,
      current,
      pick,
      find,
      target: computed(() => find(pick.value)),
      closest: computed(() => find(current.value.closestSquadPlayer)),
      considered: computed(() => (current.value.playersConsidered || []).map(find).filter(Boolean)),
      budgetBars,
      formatCurrency,
      getFlagUrl,
      INTEREST_HINT,
      interestText,
    }
  },
})
</script>

<style lang="scss" scoped>
.report {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 24px;
  color: var(--text-secondary);

  h2,
  h3,
  h4,
  b {
    color: var(--text-primary);
  }

  h2 {
    margin: 0;
    font-size: 1.15rem;
    font-weight: 700;
    line-height: 1.3;
  }

  h3 {
    margin: 0 0 8px;
    font-size: 1rem;
    font-weight: 700;
    line-height: 1.35;
  }

  h4 {
    margin: 0 0 4px;
    font-size: 0.875rem;
    font-weight: 700;
    line-height: 1.4;
  }

  p {
    max-width: 80ch;
    margin: 4px 0 0;
  }

  ul {
    margin: 0;
    padding-left: 18px;
  }

  li {
    margin-bottom: 6px;
  }

  header {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 12px;

    > div:first-child {
      flex: 1 1 300px;
    }
  }

  &__pick {
    display: flex;
    flex-wrap: wrap;
    gap: 24px;
  }

  &__case {
    flex: 1 1 300px;
    min-width: 0;

    h3 {
      font-size: 1.3rem;
    }
  }

  &__verdict b {
    font-size: 1.15rem;
  }

  &__budget {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    margin-top: 14px;
    font-size: 0.82rem;
    font-variant-numeric: tabular-nums;

    div {
      flex: 1 0 100%;
      height: 6px;
      margin-top: 5px;
      overflow: hidden;
      border-radius: 3px;
      background: var(--accent-soft-strong);
    }

    i {
      display: block;
      height: 100%;
      background: var(--accent);
    }

    .over i {
      background: var(--scout-worse);
    }
  }

  &__points {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
    gap: 16px 28px;
    margin-top: 20px;
  }

  // The table fills its parent, which has no height of its own here.
  :deep(.player-data-table-container) {
    height: auto !important;
  }

  &__compare {
    max-width: 640px;

    .q-btn {
      margin-top: 12px;
    }
  }

  &__runner {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto 72px;
    gap: 16px;
    align-items: center;
    width: 100%;
    padding: 10px 8px;
    border: 0;
    border-top: 1px solid var(--surface-border);
    background: none;
    color: inherit;
    font: inherit;
    font-variant-numeric: tabular-nums;
    text-align: left;
    cursor: pointer;

    &:hover:enabled {
      background: var(--accent-soft);
    }

    &:disabled {
      cursor: default;
    }

    small {
      display: block;
      font-size: 0.8rem;
    }

    > :last-child {
      text-align: right;
    }
  }
}
</style>
