<template>
  <div>
    <div v-if="choices.length" class="range-choices">
      <button
        v-for="choice in choices"
        :key="choice.label"
        type="button"
        class="filter-choice"
        :aria-pressed="isChosen(choice)"
        @click="choose(choice)"
      >
        {{ choice.label }}
      </button>
    </div>
    <div class="range-fields">
      <input
        type="number"
        min="0"
        class="filter-field"
        placeholder="Min"
        :aria-label="`Minimum ${label}`"
        :value="min"
        @input="edit('min', $event)"
      />
      <span>to</span>
      <input
        type="number"
        min="0"
        class="filter-field"
        placeholder="Max"
        :aria-label="`Maximum ${label}`"
        :value="max"
        @input="edit('max', $event)"
      />
    </div>
    <div v-if="min !== null && max !== null && min > max" class="range-error" role="alert">
      The minimum is above the maximum.
    </div>
  </div>
</template>

<script setup>
import { debounce } from '../../utils/debounce'

// Both ends are null while open.
const props = defineProps({
  min: { type: Number, default: null },
  max: { type: Number, default: null },
  label: { type: String, required: true },
  choices: { type: Array, default: () => [] },
})
const emit = defineEmits(['change'])

const isChosen = ({ min = null, max = null }) => props.min === min && props.max === max
const choose = (choice) =>
  emit(
    'change',
    isChosen(choice)
      ? { min: null, max: null }
      : { min: choice.min ?? null, max: choice.max ?? null }
  )

// Not on every keystroke: "25" is not first a "2".
let pending = {}
const commit = debounce(() => {
  emit('change', { min: props.min, max: props.max, ...pending })
  pending = {}
}, 250)
const edit = (end, { target }) => {
  const value = Number.parseFloat(target.value)
  pending[end] = Number.isFinite(value) && value >= 0 ? value : null
  commit()
}
</script>

<style scoped>
.range-choices {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 12px;
}

.range-fields {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--text-secondary);
}

.range-error {
  margin-top: 8px;
  color: var(--q-negative);
  font-size: 0.8rem;
}
</style>
