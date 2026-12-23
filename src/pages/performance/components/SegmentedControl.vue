<template>
  <div class="segmented" role="group" :aria-label="label">
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      class="segmented__option"
      :class="{ 'segmented__option--active': option.value === modelValue }"
      :aria-pressed="option.value === modelValue"
      @click="$emit('update:modelValue', option.value)"
    >
      <q-icon v-if="option.icon" :name="option.icon" size="18px" />
      {{ option.label }}
      <small v-if="option.note" class="segmented__note">{{ option.note }}</small>
    </button>
  </div>
</template>

<script>
import { defineComponent } from 'vue'

export default defineComponent({
  name: 'SegmentedControl',
  props: {
    modelValue: { type: String, default: null },
    options: { type: Array, required: true }, // { value, label, icon?, note? }
    label: { type: String, required: true },
  },
  emits: ['update:modelValue'],
})
</script>

<style lang="scss" scoped>
.segmented {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 2px;
  padding: 3px;
  border-radius: var(--radius-sm);
  background: var(--surface-border);

  &__option {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 6px 12px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text-secondary);
    font: inherit;
    font-size: 0.85rem;
    line-height: 1.3;
    cursor: pointer;

    &:hover {
      color: var(--text-primary);
    }

    &:focus-visible {
      outline: 2px solid var(--accent);
      outline-offset: 1px;
    }

    &--active {
      background: var(--surface-card);
      color: var(--text-primary);
      font-weight: 600;
      box-shadow: var(--shadow-1);
    }
  }

  &__note {
    font-size: 0.75rem;
    font-weight: 400;
    font-variant-numeric: tabular-nums;
  }
}

.body--dark .segmented__option--active {
  background: var(--surface-border-strong);
}
</style>
