<template>
    <PanelCard :icon="icon" :title="title">
        <q-list separator dense>
            <RatingRow
                v-for="key in shownAttributes"
                :key="key"
                :name="ATTRIBUTE_NAMES[key]"
                :description="ATTRIBUTE_DESCRIPTIONS[key]"
                :value="getAttributeText(player, key, uiStore.showAttributeMasks)"
                :colour-class="getUnifiedRatingClass(player.attributes[key], 20)"
                :loading="loading"
            />
            <q-item v-if="shownAttributes.length === 0" class="text-italic">
                <q-item-section class="text-center">No {{ title.toLowerCase() }} attributes.</q-item-section>
            </q-item>
        </q-list>
    </PanelCard>
</template>

<script setup>
import { computed } from 'vue'
import { useUiStore } from '../../stores/uiStore'
import {
  ATTRIBUTE_DESCRIPTIONS,
  ATTRIBUTE_NAMES,
  getAttributeText,
} from '../../utils/attributeInfo'
import { getUnifiedRatingClass } from '../../utils/colourSets'
import PanelCard from './PanelCard.vue'
import RatingRow from './RatingRow.vue'

const props = defineProps({
  icon: { type: String, required: true },
  title: { type: String, required: true },
  // The attributes to show, in order. Those the player does not have are left out.
  attributes: { type: Array, required: true },
  player: { type: Object, required: true },
  loading: { type: Boolean, default: false },
})

const uiStore = useUiStore()

const shownAttributes = computed(() =>
  props.loading
    ? props.attributes
    : props.attributes.filter((key) => props.player.attributes[key] !== undefined)
)
</script>
