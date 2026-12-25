<template>
    <SectionCard title="Shortlist" icon="playlist_add_check">
        <template #actions>
            <q-btn flat dense no-caps color="primary" label="View all" to="/shortlists" />
        </template>
        <div v-if="count > 0" class="wishlist-summary">
            <StatTile label="Players saved" :value="count" icon="playlist_add_check" />
        </div>
        <EmptyState
            v-else
            icon="playlist_add"
            title="No players shortlisted yet"
            description="Save players from the player table or their detail view to track them here."
        />
    </SectionCard>
</template>

<script>
import { computed, defineComponent } from 'vue'
import { useShortlistStore } from '@/stores/shortlistStore'
import EmptyState from '../layout/EmptyState.vue'
import SectionCard from '../layout/SectionCard.vue'
import StatTile from '../layout/StatTile.vue'

export default defineComponent({
  name: 'WishlistWidget',
  components: { SectionCard, StatTile, EmptyState },
  setup() {
    const shortlistStore = useShortlistStore()

    const count = computed(() => shortlistStore.activeList?.items.length ?? 0)

    return { count }
  },
})
</script>

<style lang="scss" scoped>
.wishlist-summary {
    display: grid;
    grid-template-columns: minmax(140px, 220px);
}
</style>
