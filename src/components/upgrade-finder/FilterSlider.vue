<template>
    <div>
        <div class="filter-slider__label">
            {{ label }}
            <q-btn
                v-if="clearable && !disable && modelValue < max"
                flat
                dense
                round
                icon="clear"
                size="sm"
                class="q-ml-xs"
                :aria-label="`Clear ${label}`"
                @click="$emit('update:modelValue', max)"
            >
                <q-tooltip>Any</q-tooltip>
            </q-btn>
        </div>
        <q-slider
            :model-value="modelValue"
            :min="min"
            :max="max"
            :step="step"
            label
            :label-always="valueLabel !== undefined"
            :label-value="valueLabel ?? modelValue"
            :color="color"
            :dark="$q.dark.isActive"
            :disable="disable"
            :aria-label="label"
            class="q-px-sm"
            @update:model-value="$emit('update:modelValue', $event)"
        />
    </div>
</template>

<script setup>
defineProps({
  modelValue: { type: Number, required: true },
  label: { type: String, required: true },
  valueLabel: { type: String, default: undefined },
  min: { type: Number, default: 0 },
  max: { type: Number, required: true },
  step: { type: Number, default: 1 },
  color: { type: String, default: 'primary' },
  disable: { type: Boolean, default: false },
  // Whether the maximum means "no limit", with a button to go back to it.
  clearable: { type: Boolean, default: false },
})
defineEmits(['update:modelValue'])
</script>

<style lang="scss" scoped>
.filter-slider__label {
    margin-bottom: 0.5rem;
    font-size: 0.75rem;
    font-weight: 500;
    color: var(--text-secondary);
}
</style>
