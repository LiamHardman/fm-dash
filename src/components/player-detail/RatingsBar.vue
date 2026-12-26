<template>
    <div class="ratings">
        <template v-if="stars">
            <div class="ratings__item" :class="{ 'as-of-now': monthShown }">
                Against your squad <StarRating tiered :stars="stars.squadStars" />
            </div>
            <div class="ratings__item" :class="{ 'as-of-now': monthShown }">
                Against their division <StarRating tiered :stars="stars.divisionStars" />
            </div>
            <span class="ratings__note" :class="{ 'as-of-now': monthShown }">as {{ stars.position }}</span>
        </template>
        <span v-else-if="managedTeamMissing" class="ratings__note">
            Set your managed team on the dataset's page to see star ratings.
        </span>
        <!-- There for every year, so that it takes the same room in each. -->
        <span v-if="hasYears" class="ratings__note ratings__year" role="status" :title="yearText || undefined">
            {{ yearText }}
        </span>
        <div class="ratings__end">
            <slot />
        </div>
    </div>
</template>

<script setup>
import { computed } from 'vue'
import StarRating from '../StarRating.vue'

const props = defineProps({
  // { squadStars, divisionStars, position }, the position being what they are for; null while loading, or without a managed team.
  stars: { type: Object, default: null },
  managedTeamMissing: { type: Boolean, required: true },
  // The player can be shown in earlier years.
  hasYears: { type: Boolean, default: false },
  // The month and the season of an earlier year on show.
  monthShown: { type: String, default: '' },
  seasonShown: { type: String, default: '' },
})

const yearText = computed(() =>
  props.monthShown
    ? `As in ${props.monthShown}, with the ${props.seasonShown} stats. Faded: as of now.`
    : ''
)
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

    &__year {
        flex: 1 1 160px;
        min-width: 0;
        min-height: 1.5em;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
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
