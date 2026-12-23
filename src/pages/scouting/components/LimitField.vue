<template>
  <div class="limit-field">
    <label>
      <span>{{ label }}</span>
      <input
        :value="text"
        type="text"
        autocomplete="off"
        spellcheck="false"
        :aria-label="`${label}, such as ${currencySymbol}2.5M, or Any`"
        @focus="$event.target.select()"
        @change="onType"
        @keydown.enter="$event.target.blur()"
      />
    </label>
    <q-slider
      :model-value="index"
      :min="0"
      :max="steps.length"
      snap
      :aria-label="label"
      @update:model-value="$emit('update:modelValue', steps[$event] ?? null)"
    />
  </div>
</template>

<script>
import { computed, defineComponent } from 'vue'
import { formatCurrency, parseCurrencyString } from '../../../utils/currencyUtils'

/** An amount of money, or no limit: a slider for round amounts, and a box for exact ones. */
export default defineComponent({
  name: 'LimitField',
  props: {
    modelValue: { type: Number, default: null }, // null means no limit
    label: { type: String, required: true },
    steps: { type: Array, required: true },
    currencySymbol: { type: String, required: true },
  },
  emits: ['update:modelValue'],
  setup(props, { emit }) {
    const text = computed(() =>
      props.modelValue === null ? 'Any' : formatCurrency(props.modelValue, props.currencySymbol)
    )
    // "Any" is one step past the last amount.
    const index = computed(() => {
      if (props.modelValue === null) return props.steps.length
      const next = props.steps.findIndex((step) => step >= props.modelValue)
      return next === -1 ? props.steps.length - 1 : next
    })
    const onType = ({ target }) => {
      const typed = target.value.trim()
      const amount = parseCurrencyString(typed)
      if (amount !== null && amount >= 0) emit('update:modelValue', amount)
      else if (/^(any)?$/i.test(typed)) emit('update:modelValue', null)
      // Nothing changes when the text means what was there, so put the usual writing back.
      target.value = text.value
    }
    return { text, index, onType }
  },
})
</script>

<style lang="scss" scoped>
.limit-field {
  min-width: 0;
  font-size: 0.8rem;
  color: var(--text-secondary);

  label {
    display: flex;
    align-items: baseline;
    gap: 6px;
    white-space: nowrap;
  }

  input {
    width: 100%;
    min-width: 0;
    padding: 0 0 1px;
    border: 0;
    border-bottom: 1px dashed var(--surface-border-strong);
    background: none;
    color: var(--text-primary);
    font: inherit;
    font-weight: 600;
    font-variant-numeric: tabular-nums;

    &:focus {
      border-bottom: 1px solid var(--accent);
      outline: none;
    }
  }
}
</style>
