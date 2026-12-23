<template>
    <div class="legend">
        <span><i class="legend__dot" /><b>{{ player.name }}</b></span>
        <span v-if="opponent" class="legend__versus">
            <i class="legend__ring" /><b>{{ opponent.name }}</b> {{ facts }}
        </span>
        <slot />
    </div>
</template>

<script setup>
import { computed } from 'vue'
import { monthText, valueText, wageText } from '../../utils/playerFacts'

const props = defineProps({
  player: { type: Object, required: true },
  opponent: { type: Object, default: null },
  currency: { type: String, required: true },
})

const facts = computed(() => {
  const { opponent, currency } = props
  const value = valueText(opponent, currency)
  const wage = wageText(opponent, currency)
  const end = monthText(opponent.contractEnd)
  return [
    opponent.age,
    value !== '–' && value,
    wage !== '–' && `${wage} a week`,
    end && `contract to ${end}`,
  ]
    .filter(Boolean)
    .join(', ')
})
</script>

<style lang="scss" scoped>
.legend {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 18px;
    min-height: 22px;
    margin-bottom: 8px;
    color: var(--text-secondary);
    font-size: 0.7813rem;

    b {
        color: var(--text-primary);
        font-weight: 600;
    }

    &__versus b {
        color: var(--versus);
    }

    :slotted(i),
    i {
        display: inline-block;
        margin-right: 6px;
        vertical-align: -1.5px;
    }

    &__dot,
    &__ring {
        width: 11px;
        height: 11px;
        border-radius: 50%;
    }

    &__dot {
        background: var(--accent);
    }

    &__ring {
        border: 3px solid var(--versus);
    }
}
</style>
