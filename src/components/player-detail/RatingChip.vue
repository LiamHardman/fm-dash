<template>
    <span class="rating-chip" :class="{ 'rating-chip--solid': solid }" :style="colours">{{ text }}</span>
</template>

<script setup>
import { computed } from 'vue'
import { colourText, getRatingColour } from '../../utils/colourSets'

const props = defineProps({
  text: { type: [String, Number], default: '–' },
  // The 1-20 value to colour the chip by; none for an unknown value.
  value: { type: Number, default: null },
  // Solid for an attribute that matters, tinted for the others.
  solid: { type: Boolean, default: false },
})

const colours = computed(() => {
  if (props.value === null) return {}
  const colour = getRatingColour(props.value, 20)
  return { '--chip': colour, '--chip-text': colourText(colour) }
})
</script>

<style lang="scss" scoped>
.rating-chip {
    display: grid;
    place-items: center;
    height: 23px;
    border-radius: 6px;
    background: color-mix(in srgb, var(--chip, transparent) 20%, transparent);
    font-weight: 700;
    white-space: nowrap;

    &--solid {
        background: var(--chip, var(--surface-border-strong));
        color: var(--chip-text, inherit);
    }
}
</style>
