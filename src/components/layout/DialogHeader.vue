<template>
    <header class="dialog-header">
        <q-icon :name="icon" class="dialog-header__icon" />
        <h2 class="dialog-header__title">{{ title }}</h2>
        <q-space />
        <slot name="actions" />
        <q-btn
            v-close-popup
            icon="close"
            flat
            round
            dense
            aria-label="Close"
            class="dialog-header__close"
        />
    </header>
</template>

<script setup>
defineProps({
  icon: { type: String, required: true },
  title: { type: String, required: true },
})
</script>

<style lang="scss" scoped>
.dialog-header {
    display: flex;
    align-items: center;
    flex-shrink: 0;
    gap: 0.6rem;
    padding: 12px var(--density-card-padding, 16px);
    background: var(--surface-raised);
    border-bottom: 1px solid var(--surface-border);

    &__icon {
        font-size: 1.3rem;
        color: var(--accent);
        flex-shrink: 0;
    }

    &__title {
        margin: 0;
        font-size: 1.1rem;
        font-weight: 600;
        line-height: 1.5;
        color: var(--text-primary);
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__close {
        transition: transform 0.15s ease;

        &:hover {
            transform: scale(1.08);
        }
    }
}
</style>
