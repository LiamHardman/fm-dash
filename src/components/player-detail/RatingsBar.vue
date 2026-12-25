<template>
    <div class="ratings">
        <span v-if="monthShown" class="ratings__note">
            <b>As in {{ monthShown }}.</b> The save has no value, wage, personality or star ratings from then.
        </span>
        <template v-else-if="stars">
            <div class="ratings__item">
                Against your squad <StarRating tiered :stars="stars.squadStars" />
            </div>
            <div class="ratings__item">
                Against their division <StarRating tiered :stars="stars.divisionStars" />
            </div>
            <span class="ratings__note">as {{ position }}</span>
        </template>
        <span v-else-if="managedTeamMissing" class="ratings__note">
            Set your managed team on the dataset's page to see star ratings.
        </span>
        <div class="ratings__end">
            <slot />
        </div>
    </div>
</template>

<script setup>
import StarRating from '../StarRating.vue'

defineProps({
  // { squadStars, divisionStars }; null while loading, or without a managed team.
  stars: { type: Object, default: null },
  // The position that the stars are for.
  position: { type: String, default: '' },
  managedTeamMissing: { type: Boolean, required: true },
  // The month of an earlier year on show, which has no stars.
  monthShown: { type: String, default: '' },
})
</script>

<style lang="scss" scoped>
.ratings {
    display: flex;
    flex-shrink: 0;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 24px;
    min-height: 44px;
    padding: 5px 20px;
    border-bottom: 1px solid var(--surface-border);

    &__item {
        display: flex;
        align-items: center;
        gap: 8px;
        font-weight: 600;

        :deep(.q-icon) {
            font-size: 20px !important;
        }
    }

    &__note {
        color: var(--text-secondary);
        font-size: 0.8125rem;
    }

    &__end {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 8px;
        margin-left: auto;
    }

    @media (max-width: 600px) {
        padding: 8px 14px;

        &__end {
            width: 100%;
        }

        &__item {
            justify-content: space-between;
            width: 100%;
        }
    }
}
</style>
