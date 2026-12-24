<template>
    <span class="range-track" aria-hidden="true">
        <span
            v-if="low !== null && high !== null"
            class="range-track__typical"
            :style="{ left: at(low - pad), right: `calc(100% - ${at(high + pad)})` }"
        />
        <span
            v-if="versusValue !== null"
            class="range-track__versus"
            :class="{ 'range-track__versus--level': versusValue === value }"
            :style="{ left: at(versusValue) }"
        />
        <span v-if="value !== null" class="range-track__dot" :style="{ left: at(value) }" />
    </span>
</template>

<script setup>
const props = defineProps({
  // The ends of the scale.
  min: { type: Number, required: true },
  max: { type: Number, required: true },
  // The typical range, widened by `pad` so that a range of one whole number shows.
  low: { type: Number, default: null },
  high: { type: Number, default: null },
  pad: { type: Number, default: 0 },
  // The player's value, and that of the player compared with.
  value: { type: Number, default: null },
  versusValue: { type: Number, default: null },
})

// Where a value is on the track. The dots stay inside it.
function at(value) {
  const { min, max } = props
  const share = max > min ? Math.min(1, Math.max(0, (value - min) / (max - min))) : 0.5
  return `${(share * 96 + 2).toFixed(1)}%`
}
</script>

<style lang="scss" scoped>
.range-track {
    position: relative;
    display: block;
    height: 20px;

    &::before {
        content: '';
        position: absolute;
        inset: 9.5px 0 auto;
        height: 1px;
        background: var(--track);
    }

    &__typical {
        position: absolute;
        top: 5px;
        min-width: 3px;
        height: 10px;
        border-radius: 3px;
        background: var(--track);
    }

    &__dot,
    &__versus {
        position: absolute;
        top: 4.5px;
        width: 11px;
        height: 11px;
        margin-left: -5.5px;
        border-radius: 50%;
    }

    &__dot {
        background: var(--accent);
        box-shadow: 0 0 0 1.5px var(--surface-card);
    }

    &__versus {
        border: 2.5px solid var(--versus);
        background: var(--surface-card);

        &--level {
            top: 1.5px;
            width: 17px;
            height: 17px;
            margin-left: -8.5px;
            border-width: 2px;
            background: none;
        }
    }
}
</style>
