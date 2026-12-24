<template>
    <label class="labelled-select">
        <span class="labelled-select__label">{{ label }}</span>
        <select
            class="labelled-select__input"
            :value="modelValue"
            :title="hint || undefined"
            @change="$emit('update:modelValue', $event.target.value)"
        >
            <option v-for="option in options" :key="option.value" :value="option.value">
                {{ option.label }}
            </option>
            <optgroup v-for="group in groups" :key="group.label" :label="group.label">
                <option v-for="option in group.options" :key="option.value" :value="option.value">
                    {{ option.label }}
                </option>
            </optgroup>
        </select>
    </label>
</template>

<script setup>
defineProps({
  modelValue: { type: String, required: true },
  options: { type: Array, required: true }, // { value, label }
  groups: { type: Array, default: () => [] }, // { label, options }, below the others
  label: { type: String, required: true },
  hint: { type: String, default: '' },
})
defineEmits(['update:modelValue'])
</script>

<style lang="scss" scoped>
.labelled-select {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-size: 0.8125rem;
    color: var(--text-secondary);

    &__label {
        white-space: nowrap;
    }

    &__input {
        max-width: 230px;
        padding: 6px 8px;
        border: 1px solid var(--surface-border-strong);
        border-radius: var(--radius-sm);
        background: var(--surface-card);
        color: var(--text-primary);
        font: inherit;
        text-overflow: ellipsis;

        &:focus-visible {
            outline: 2px solid var(--accent);
            outline-offset: 1px;
        }

        .body--dark & {
            color-scheme: dark;
        }

        option,
        optgroup {
            background: var(--surface-card);
        }
    }

    @media (max-width: 560px) {
        flex: 1 1 40%;
        flex-direction: column;
        align-items: stretch;
        gap: 2px;

        &__input {
            width: 100%;
            max-width: none;
        }
    }
}
</style>
