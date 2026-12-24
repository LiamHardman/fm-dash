<template>
    <section>
        <h3 class="detail-heading">{{ group.name === 'Hidden' ? 'Hidden' : 'Personality' }}</h3>
        <div class="hidden-attributes">
        <div v-for="name in group.attributes" :key="name" class="hidden-attribute" :data-attribute="name">
            <span class="hidden-attribute__name">{{ name }}</span>
            <RatingChip :text="player.hiddenAttributes[name]" :value="colourValue(name)" />
            <span v-if="opponent" class="hidden-attribute__versus">{{ opponent.hiddenAttributes?.[name] ?? '–' }}</span>
            <InfoTooltip v-if="LOWER_IS_BETTER.has(name)" text="Lower is better" />
        </div>
        </div>
    </section>
</template>

<script setup>
import { computed } from 'vue'
import {
  HIDDEN_ATTRIBUTE_GROUPS,
  hiddenAttributeColorValue,
  LOWER_IS_BETTER,
} from '../../utils/hiddenAttributes'
import InfoTooltip from './InfoTooltip.vue'
import RatingChip from './RatingChip.vue'

const props = defineProps({
  // "Hidden" or "Personality"
  name: { type: String, required: true },
  player: { type: Object, required: true },
  opponent: { type: Object, default: null },
})

const group = computed(() => HIDDEN_ATTRIBUTE_GROUPS.find(({ name }) => name === props.name))
const colourValue = (name) =>
  hiddenAttributeColorValue(name, props.player.hiddenAttributes[name]) ?? null
</script>

<style lang="scss" scoped>
.hidden-attribute {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 32px;
    align-items: center;
    gap: 9px;
    height: var(--row);

    &:has(&__versus) {
        grid-template-columns: minmax(0, 1fr) 30px 20px;
        gap: 6px;
    }

    &__name {
        overflow: hidden;
        color: var(--text-secondary);
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__versus {
        color: var(--versus);
        font-weight: 650;
        text-align: right;
    }
}
</style>
