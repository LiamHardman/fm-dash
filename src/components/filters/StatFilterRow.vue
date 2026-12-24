<template>
  <div class="stat-row" :class="{ 'stat-row--on': draft !== null }">
    <span class="stat-row__name" :title="stat.name">
      {{ stat.name }}
      <small v-if="stat.short">{{ stat.short }}</small>
      <small v-if="stat.bound === 'max'">max</small>
    </span>
    <q-slider
      :model-value="sliderValue"
      :min="stat.low"
      :max="stat.high"
      :step="stat.step"
      class="stat-row__slider"
      :aria-label="`${boundName} ${stat.name}`"
      @update:model-value="slide"
      @change="commit"
    />
    <input
      type="number"
      class="stat-row__value"
      placeholder="Any"
      :step="stat.step"
      :aria-label="`${boundName} ${stat.name}, exact value`"
      :value="draft"
      @input="type"
      @change="commit"
    />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { isBoundSet } from '../../utils/statCatalogue'

const props = defineProps({
  stat: { type: Object, required: true },
  modelValue: { type: Number, default: null },
})
const emit = defineEmits(['update:modelValue'])

const boundName = computed(() => (props.stat.bound === 'max' ? 'Maximum' : 'Minimum'))
// Follows the slider at once; the table, which may filter a whole save, a moment later.
const draft = ref(props.modelValue)
let timer
watch(
  () => props.modelValue,
  (value) => {
    clearTimeout(timer)
    draft.value = value
  }
)

// The end of the slider that restricts nothing.
const openEnd = computed(() => (props.stat.bound === 'max' ? props.stat.high : props.stat.low))
const sliderValue = computed(() =>
  Math.min(props.stat.high, Math.max(props.stat.low, draft.value ?? openEnd.value))
)

const commit = () => {
  clearTimeout(timer)
  if (draft.value !== props.modelValue) emit('update:modelValue', draft.value)
}
const change = (value) => {
  draft.value = value !== null && isBoundSet(props.stat, value) ? value : null
  clearTimeout(timer)
  timer = setTimeout(commit, 150)
}
const slide = (value) => {
  // Steps such as 0.01 add up to 0.30000000000000004.
  change(value === openEnd.value ? null : Number(value.toFixed(2)))
}
const type = ({ target }) => {
  const value = Number.parseFloat(target.value)
  change(Number.isFinite(value) ? value : null)
}
onBeforeUnmount(commit)
</script>

<style lang="scss" scoped>
.stat-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 104px 52px;
  align-items: center;
  gap: 12px;
  min-height: 34px;
  color: var(--text-secondary);
  font-size: 0.83rem;
}

.stat-row--on {
  color: var(--text-primary);
  font-weight: 600;
}

.stat-row__name {
  line-height: 1.2;

  small {
    font-size: 0.72rem;
    font-weight: 400;
    color: var(--text-secondary);
  }
}

.stat-row__slider {
  color: var(--accent);
}

.stat-row__value {
  width: 52px;
  height: 28px;
  padding: 0;
  border: 1px solid var(--surface-border-strong);
  border-radius: 6px;
  background: transparent;
  color: var(--text-primary);
  font: inherit;
  text-align: center;
  appearance: textfield;

  &::-webkit-inner-spin-button {
    display: none;
  }

  &::placeholder {
    color: var(--text-secondary);
    opacity: 1;
  }

  &:focus-visible {
    outline: 2px solid var(--accent);
  }

  .stat-row--on & {
    border-color: var(--accent);
    background: var(--accent-soft-strong);
  }
}
</style>
