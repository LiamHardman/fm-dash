<template>
  <section class="target" aria-label="Selected player">
    <h2>{{ player.name }}</h2>
    <p>{{ [player.club || 'No club', player.division].filter(Boolean).join(', ') }}</p>
    <p>{{ playsText }}</p>
    <dl>
      <div v-for="fact in facts" :key="fact.label">
        <dd>{{ fact.value }} <small v-if="fact.gap" :class="gapClass(fact.gap)">{{ signed(fact.gap) }}</small></dd>
        <dt :title="fact.hint">{{ fact.label }}</dt>
      </div>
    </dl>
    <p class="target__versus">
      <template v-if="base">Against <b>{{ base.player.name }}</b></template>
      <template v-else>{{ position ? 'You have nobody in this position to compare with.' : 'Pick a position to compare with your squad.' }}</template>
    </p>
    <StatBars :player="player" :own="base?.player" :goalkeeper="goalkeeper" />
    <div class="target__actions">
      <q-btn unelevated no-caps color="primary" label="Open player" @click="$emit('open', player)" />
      <q-btn outline no-caps :label="shortlisted ? 'On shortlist' : 'Shortlist'" :aria-pressed="shortlisted" @click="$emit('shortlist', player)" />
      <q-btn v-if="base" outline no-caps label="Compare" @click="$emit('compare', player)" />
    </div>
  </section>
</template>

<script>
import { computed, defineComponent } from 'vue'
import { getPlayerShortPositions } from '../../../composables/useBestXI'
import { isEstimateText } from '../../../utils/currencyUtils'
import { INTEREST_HINT, interestText } from '../../../utils/interest'
import { contractDaysOf, contractText } from '../../../utils/playerFacts'
import { roleLabel } from '../../../utils/playerRoles'
import { getBestRole } from '../../../utils/roleRatings'
import { readStat } from '../../performance/ranking'
import { feeText, gapClass, signed, wageText } from '../need'
import StatBars from './StatBars.vue'

export default defineComponent({
  name: 'TargetSummary',
  components: { StatBars },
  props: {
    player: { type: Object, required: true },
    rating: { type: Number, required: true },
    position: { type: String, default: null },
    base: { type: Object, default: null },
    shortlisted: { type: Boolean, default: false },
    currencySymbol: { type: String, required: true },
  },
  emits: ['open', 'shortlist', 'compare'],
  setup(props) {
    const playsText = computed(() => {
      const positions = getPlayerShortPositions(props.player)
      const role = getBestRole(props.player, props.position ?? positions[0])
      const best = role ? `, best as ${roleLabel(role).split(' - ').slice(1).join(', ')}` : ''
      return `${positions.join(', ')}${best}`
    })
    const facts = computed(() => {
      return [
        {
          label: 'Rating',
          value: props.rating,
          gap: props.base && props.rating - props.base.rating,
        },
        { label: 'Age', value: props.player.age || '–' },
        { label: 'Fee', value: feeText(props.player, props.currencySymbol) },
        {
          label: isEstimateText(props.player.wage) ? 'Expected wage a week' : 'Wage a week',
          value: wageText(props.player, props.currencySymbol),
        },
        { label: 'Contract', value: contractText(contractDaysOf(props.player)) },
        props.player.interest && {
          label: 'Interest',
          value: interestText(props.player.interest),
          hint: INTEREST_HINT,
        },
        { label: 'Avg rating', value: readStat(props.player, 'Av Rat')?.toFixed(2) ?? '–' },
        { label: 'MBR', value: props.player.mbr || '–' },
      ].filter(Boolean)
    })
    return {
      playsText,
      facts,
      goalkeeper: computed(
        () => (props.position ?? getPlayerShortPositions(props.player)[0]) === 'GK'
      ),
      gapClass,
      signed,
    }
  },
})
</script>

<style lang="scss" scoped>
.target {
  padding: 16px;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-md);
  background: var(--surface-card);
  color: var(--text-secondary);

  h2 {
    margin: 0;
    font-size: 1.15rem;
    font-weight: 700;
    line-height: 1.25;
    color: var(--text-primary);
    overflow-wrap: anywhere;
  }

  p {
    margin: 3px 0 0;
    font-size: 0.82rem;
  }

  dl {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 20px;
    margin: 14px 0;
  }

  dd {
    margin: 0;
    font-size: 1.05rem;
    font-weight: 600;
    color: var(--text-primary);
  }

  dt {
    font-size: 0.75rem;
  }

  &__versus {
    margin: 0 0 6px !important;
    padding-top: 12px;
    border-top: 1px solid var(--surface-border);

    b {
      color: var(--scout-own);
    }
  }

  &__actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 14px;

    :first-child {
      flex: 1;
      white-space: nowrap;
    }
  }
}
</style>
