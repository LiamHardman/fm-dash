<template>
    <q-tooltip
        :class="$q.dark.isActive ? 'bg-grey-7 text-white' : 'bg-white text-dark'"
        :delay="300"
        max-width="340px"
        class="info-tooltip"
    >
        <div v-if="title" class="info-tooltip__title">{{ title }}</div>
        <div v-if="scale" class="info-tooltip__scale">
            <span>{{ format(scale.min) }}</span>
            <RangeTrack v-bind="scale" />
            <span>{{ format(scale.max) }}</span>
        </div>
        <div v-for="line in [text].flat()" :key="line">{{ line }}</div>
    </q-tooltip>
</template>

<script setup>
import RangeTrack from './RangeTrack.vue'

defineProps({
  title: { type: String, default: '' },
  // One text, or one per line.
  text: { type: [String, Array], required: true },
  // The props of a RangeTrack to show, and how to write the ends of it.
  scale: { type: Object, default: null },
  format: { type: Function, default: String },
})
</script>

<!-- Not scoped: a tooltip is outside the component in the page. -->
<style lang="scss">
.info-tooltip.q-tooltip {
    border: 1px solid var(--surface-border-strong);
    border-radius: 8px;
    box-shadow: var(--shadow-2);
    font-size: 0.8rem;
    line-height: 1.4;

    .info-tooltip__title {
        margin-bottom: 2px;
        font-size: 0.9rem;
        font-weight: 600;
    }

    .info-tooltip__scale {
        display: grid;
        grid-template-columns: auto minmax(150px, 1fr) auto;
        align-items: center;
        gap: 8px;
        margin: 4px 0;
        font-size: 0.75rem;
    }
}
</style>
