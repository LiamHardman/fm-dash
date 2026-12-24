<template>
    <q-tooltip
        :class="$q.dark.isActive ? 'bg-grey-7 text-white' : 'bg-white text-dark'"
        :delay="300"
        max-width="340px"
        class="info-tooltip"
    >
        <div v-if="title" class="info-tooltip__title">{{ title }}</div>
        {{ text }}
    </q-tooltip>
</template>

<script setup>
defineProps({
  title: { type: String, default: '' },
  text: { type: String, required: true },
})
</script>

<style lang="scss" scoped>
.info-tooltip {
    border-radius: 8px;
    box-shadow: var(--shadow-2);
    font-size: 0.8rem;
    line-height: 1.4;

    &__title {
        margin-bottom: 6px;
        font-size: 0.9rem;
        font-weight: 600;
    }
}
</style>
