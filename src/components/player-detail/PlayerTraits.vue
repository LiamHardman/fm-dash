<template>
    <section class="player-traits" :class="{ 'as-of-now': details.monthShown }">
        <h3 class="detail-heading">Traits</h3>
        <ul v-if="details.player.traits?.length" class="player-traits__list">
            <li v-for="trait in details.player.traits" :key="trait">{{ trait }}</li>
        </ul>
        <p v-else class="detail-note">None</p>
        <ul
            v-if="details.opponent?.traits?.length"
            class="player-traits__list player-traits__list--versus"
            :aria-label="`Traits of ${details.opponent.name}`"
        >
            <li v-for="trait in details.opponent.traits" :key="trait">{{ trait }}</li>
        </ul>
    </section>
</template>

<script setup>
// The player traits of a save, which only has those of now, and those of the player compared with.
defineProps({
  // What usePlayerDetails gives.
  details: { type: Object, required: true },
})
</script>

<style lang="scss" scoped>
.player-traits__list {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
    margin: 6px 0 0;
    padding: 0;
    list-style: none;

    li {
        padding: 2px 8px;
        border: 1px solid var(--surface-border-strong);
        border-radius: var(--radius-sm);
        font-size: 0.8125rem;
    }

    &--versus li {
        border-color: var(--versus);
        color: var(--versus);
    }
}
</style>
