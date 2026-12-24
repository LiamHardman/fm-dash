<template>
    <q-tooltip
        :class="$q.dark.isActive ? 'bg-grey-7 text-white' : 'bg-white text-dark'"
        :delay="300"
        max-width="340px"
        class="info-tooltip"
    >
        <div v-if="title" class="info-tooltip__title">{{ title }}</div>
        <div v-for="line in [text].flat()" :key="line">{{ line }}</div>
    </q-tooltip>
</template>

<script setup>
defineProps({
  title: { type: String, default: '' },
  // One text, or one per line.
  text: { type: [String, Array], required: true },
})
</script>

<style lang="scss" scoped>
.info-tooltip {
    border-radius: 8px;
    box-shadow: var(--shadow-2);
    font-size: 0.8rem;
    line-height: 1.4;

    &__title {
        margin-bottom: 2px;
        font-size: 0.9rem;
        font-weight: 600;
    }
}
</style>
