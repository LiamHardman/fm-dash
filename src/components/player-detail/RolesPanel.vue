<template>
    <PanelCard icon="star" title="Best Roles">
        <q-list separator dense class="roles">
            <RatingRow
                v-for="{ roleName, score } in sortedRoles"
                :key="roleName"
                :name="roleName"
                :value="score"
                :colour-class="getUnifiedRatingClass(score, 100)"
                :class="{ 'roles__best': score === sortedRoles[0].score }"
            />
        </q-list>
    </PanelCard>
</template>

<script setup>
import { computed } from 'vue'
import { getUnifiedRatingClass } from '../../utils/colourSets'
import PanelCard from './PanelCard.vue'
import RatingRow from './RatingRow.vue'

const props = defineProps({
  // [{ roleName, score }]
  roles: { type: Array, required: true },
})

const sortedRoles = computed(() => [...props.roles].sort((a, b) => b.score - a.score))
</script>

<style lang="scss" scoped>
.roles {
    max-height: 280px;
    overflow-y: auto;
    scrollbar-width: thin;

    &__best {
        background: rgba(34, 197, 94, 0.12);
        border-left: 4px solid #22c55e;
    }
}
</style>
