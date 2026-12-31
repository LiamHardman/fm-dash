<template>
  <div class="need">
    <div class="need__bar">
      <q-select
        v-bind="selectStyle"
        :model-value="need.position"
        :options="positionOptions"
        label="Position"
        emit-value
        map-options
        options-dense
        @update:model-value="$emit('select-position', $event)"
      />
      <q-select
        v-bind="selectStyle"
        :model-value="need.role"
        :options="roles"
        label="Role"
        emit-value
        map-options
        options-dense
        :disable="!need.position"
        @update:model-value="need.role = $event"
      />
      <q-select
        v-bind="selectStyle"
        :model-value="base"
        :options="baseOptions"
        :display-value="baseText"
        label="Better than"
        options-dense
        :disable="baseOptions.length === 0"
        @update:model-value="$emit('select-base', $event.player)"
      />
      <LimitField v-model="need.fee" label="Fee up to" :steps="feeSteps" :currency-symbol="currencySymbol" />
      <LimitField v-model="need.wage" label="Wage up to" :steps="wageSteps" :currency-symbol="currencySymbol" />
      <div class="need__slider">
        <span>Age <b>{{ ageText }}</b></span>
        <q-range
          v-model="ages"
          :min="MIN_AGE"
          :max="MAX_AGE"
          aria-label="Age"
        />
      </div>
      <q-btn
        outline
        no-caps
        class="need__more"
        :label="extraCount ? `More filters (${extraCount})` : 'More filters'"
        :aria-expanded="open"
        @click="open = !open"
      />
    </div>

    <div v-if="open" class="need__extras">
      <label class="need__slider">
        <span>Improve by at least <b>{{ signed(need.gain) }}</b></span>
        <q-slider v-model="need.gain" :min="-10" :max="10" aria-label="Improve by at least" />
      </label>
      <div class="need__slider">
        <span>Rating <b>{{ ratingText }}</b></span>
        <q-range v-model="ratings" :min="0" :max="MAX_RATING" aria-label="Rating" />
      </div>
      <label v-for="stat in stats" :key="stat.key" class="need__slider">
        <span>{{ stat.label }} from <b>{{ need.stats[stat.key] || 'any' }}</b></span>
        <q-slider
          :model-value="need.stats[stat.key] || 0"
          :min="0"
          :max="MAX_RATING"
          :aria-label="`Minimum ${stat.label.toLowerCase()}`"
          @update:model-value="need.stats[stat.key] = $event"
        />
      </label>
      <q-select
        v-if="interestAvailable"
        v-bind="selectStyle"
        :model-value="need.interest"
        :options="interestOptions"
        :title="INTEREST_HINT"
        label="Interest in joining"
        emit-value
        map-options
        options-dense
        @update:model-value="need.interest = $event"
      />
      <q-btn flat no-caps label="Reset" class="need__reset" @click="$emit('reset-extras')" />
    </div>
  </div>
</template>

<script>
import { computed, defineComponent, ref } from 'vue'
import { useSelectStyle } from '../../../composables/useSelectStyle'
import { INTEREST_CHOICES, INTEREST_HINT } from '../../../utils/interest'
import { roleLabel } from '../../../utils/playerRoles'
import {
  defaultExtras,
  MAX_AGE,
  MAX_RATING,
  MIN_AGE,
  POSITION_OPTIONS,
  signed,
  statsFor,
} from '../need'
import LimitField from './LimitField.vue'

const rangeText = (from, to, low, high) => {
  if (from === low && to === high) return 'any'
  if (to === high) return `${from}+`
  return from === to ? `${from}` : `${from} to ${to}`
}

export default defineComponent({
  name: 'NeedFilters',
  components: { LimitField },
  props: {
    need: { type: Object, required: true }, // the page's reactive need, edited here
    roleOptions: { type: Array, required: true },
    depth: { type: Object, required: true },
    base: { type: Object, default: null },
    feeSteps: { type: Array, required: true },
    wageSteps: { type: Array, required: true },
    currencySymbol: { type: String, required: true },
    interestAvailable: { type: Boolean, default: false },
  },
  emits: ['select-position', 'select-base', 'reset-extras'],
  setup(props) {
    const open = ref(false)

    const roles = computed(() => [
      { label: 'Any role', value: null },
      ...props.roleOptions.map((name) => ({
        label: roleLabel(name).split(' - ').slice(1).join(', '),
        value: name,
      })),
    ])

    const baseOptions = computed(() => {
      const { starters, cover, others } = props.depth
      const list = (entries, place) =>
        entries.map((entry) => ({
          ...entry,
          label: `${entry.player.name}, ${entry.rating} (${place})`,
        }))
      return [...list(starters, 'starter'), ...list(cover, 'cover'), ...list(others, 'squad')]
    })
    const baseText = computed(() => {
      if (props.base) return `${props.base.player.name}, ${props.base.rating}`
      return props.need.position ? 'Nobody plays here' : '–'
    })

    const range = (from, to) =>
      computed({
        get: () => ({ min: props.need[from], max: props.need[to] }),
        set: ({ min, max }) => {
          props.need[from] = min
          props.need[to] = max
        },
      })

    const extraCount = computed(() => {
      const { gain, stats, ratingFrom, ratingTo, interest } = props.need
      const usual = defaultExtras()
      return (
        Object.values(stats).filter((min) => min > 0).length +
        (gain !== usual.gain) +
        (props.interestAvailable && interest !== usual.interest) +
        (ratingFrom !== usual.ratingFrom || ratingTo !== usual.ratingTo)
      )
    })

    return {
      MIN_AGE,
      MAX_AGE,
      MAX_RATING,
      open,
      selectStyle: useSelectStyle(),
      positionOptions: [{ label: 'Any position', value: null }, ...POSITION_OPTIONS],
      roles,
      baseOptions,
      baseText,
      ages: range('ageFrom', 'ageTo'),
      ageText: computed(() => rangeText(props.need.ageFrom, props.need.ageTo, MIN_AGE, MAX_AGE)),
      ratings: range('ratingFrom', 'ratingTo'),
      ratingText: computed(() =>
        rangeText(props.need.ratingFrom, props.need.ratingTo, 0, MAX_RATING)
      ),
      stats: computed(() => statsFor(props.need.position)),
      extraCount,
      interestOptions: [{ label: 'Any', value: null }, ...INTEREST_CHOICES],
      INTEREST_HINT,
      signed,
    }
  },
})
</script>

<style lang="scss" scoped>
.need {
  container-type: inline-size;

  &__bar {
    display: grid;
    grid-template-columns: 1.15fr 1.25fr 1.35fr 1fr 1fr 1fr auto;
    align-items: center;
    gap: 12px 18px;
  }

  // Quasar lets a long value widen the field.
  :deep(.q-field__native span) {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  &__slider {
    min-width: 0;
    font-size: 0.8rem;
    color: var(--text-secondary);

    b {
      color: var(--text-primary);
      font-variant-numeric: tabular-nums;
    }
  }

  // The track starts and ends half a thumb inside, or the thumb would stick out.
  :deep(.q-slider) {
    padding-inline: 8px;
  }

  &__more {
    height: 40px;
    color: var(--text-primary);
    white-space: nowrap;
  }

  &__extras {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    align-items: center;
    gap: 8px 24px;
    margin-top: 14px;
    padding: 12px 16px;
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-md);
    background: var(--surface-card);
  }

  &__reset {
    justify-self: start;
  }

  @container (max-width: 1000px) {
    &__bar {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }

    &__more {
      justify-self: start;
    }
  }

  @container (max-width: 600px) {
    &__bar {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }

    &__extras {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
}
</style>
