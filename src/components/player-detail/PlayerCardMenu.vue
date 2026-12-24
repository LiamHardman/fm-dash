<template>
    <button type="button" class="card-thumbnail" aria-label="Player card, card tools and club logo">
        <PlayerCards :key="panelProps.logoVersion" v-bind="panelProps.cardProps" :show-supporting-info="false" class="card-thumbnail__card" aria-hidden="true" />
        <q-menu v-model="isOpen" class="card-menu" :offset="[0, 6]">
            <PlayerCardPanel
                v-bind="panelProps"
                class="card-menu__content"
                @open-card-generator="openCardGenerator"
                @generate-image="generateImage"
                @logo-change="$emit('logo-change')"
            />
        </q-menu>
    </button>
</template>

<script setup>
import { ref } from 'vue'
import PlayerCards from '../PlayerCards.vue'
import PlayerCardPanel from './PlayerCardPanel.vue'

defineProps({
  // The props of PlayerCardPanel, which opens in a menu.
  panelProps: { type: Object, required: true },
})
const emit = defineEmits(['open-card-generator', 'generate-image', 'logo-change'])

const isOpen = ref(false)

function openCardGenerator() {
  isOpen.value = false
  emit('open-card-generator')
}

function generateImage() {
  isOpen.value = false
  emit('generate-image')
}
</script>

<style lang="scss" scoped>
.card-thumbnail {
    flex: none;
    width: 64px;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: none;
    cursor: pointer;

    &:focus-visible {
        outline: 2px solid var(--accent);
        outline-offset: 2px;
    }

    &__card {
        width: 64px;
        pointer-events: none;
    }
}

.card-menu__content {
    padding: 16px;
    background: var(--surface-card);
    color: var(--text-primary);
}
</style>
