<template>
    <q-card flat bordered class="panel-card">
        <q-card-section class="panel-card__header">
            <q-icon :name="icon" class="q-mr-sm" />
            {{ title }}
            <q-space />
            <slot name="header-end" />
        </q-card-section>
        <q-card-section>
            <slot />
        </q-card-section>
    </q-card>
</template>

<script setup>
defineProps({
  icon: { type: String, required: true },
  title: { type: String, required: true },
})
</script>

<style lang="scss" scoped>
.panel-card {
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-1);
    background: var(--surface-card);

    &__header {
        display: flex;
        align-items: center;
        padding: 16px 20px;
        font-size: 1.1rem;
        font-weight: 600;
        color: var(--accent);
        background: linear-gradient(135deg, var(--accent-soft-strong) 0%, var(--accent-soft) 100%);
        border-radius: 12px 12px 0 0;
    }
}
</style>
