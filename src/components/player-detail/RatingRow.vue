<template>
    <q-item class="rating-row">
        <q-item-section>
            <q-item-label lines="1" class="rating-row__name" :title="name">{{ name }}</q-item-label>
            <InfoTooltip v-if="description" :title="name" :text="description" />
        </q-item-section>
        <q-item-section side>
            <q-skeleton v-if="loading" type="text" width="30px" />
            <span v-else class="rating-row__value" :class="colourClass" :data-attribute="name">
                {{ value }}
            </span>
        </q-item-section>
    </q-item>
</template>

<script setup>
import InfoTooltip from './InfoTooltip.vue'

defineProps({
  name: { type: String, required: true },
  description: { type: String, default: '' },
  value: { type: [String, Number], default: '-' },
  colourClass: { type: String, default: '' },
  loading: { type: Boolean, default: false },
})
</script>

<style lang="scss" scoped>
.rating-row {
    min-height: 32px;
    margin: 1px 4px;
    padding: 4px 12px;
    border-radius: 6px;

    &:hover {
        background: var(--accent-soft);
    }

    &__name {
        font-size: 0.85rem;
        font-weight: 500;
        color: var(--text-primary);
    }

    &__value {
        display: inline-block;
        min-width: 32px;
        padding: 4px 8px;
        border-radius: 6px;
        font-size: 0.8rem;
        font-weight: 700;
        text-align: center;
    }

    @media (max-width: 480px) {
        &__name {
            font-size: 0.8rem;
        }

        &__value {
            padding: 3px 6px;
            font-size: 0.75rem;
        }
    }
}
</style>
