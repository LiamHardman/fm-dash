<template>
    <!-- Hidden and personality attributes: save imports only, behind the Settings toggle -->
    <div v-if="visible" class="col-12">
        <PanelCard icon="visibility" title="Hidden">
            <div v-if="!playerHasValues" class="text-center q-py-md">Not in this import</div>
            <template v-for="group in groups" v-else :key="group.name">
                <div class="hidden-attribute-group">{{ group.name }}</div>
                <q-list separator dense>
                    <RatingRow
                        v-for="name in group.attributes"
                        :key="name"
                        :name="name"
                        :value="player.hiddenAttributes[name]"
                        :colour-class="colourClass(name)"
                    />
                </q-list>
            </template>
        </PanelCard>
    </div>
</template>

<script setup>
import { computed } from 'vue'
import { usePlayerStore } from '../stores/playerStore'
import { useUiStore } from '../stores/uiStore'
import { getUnifiedRatingClass } from '../utils/colourSets'
import {
  HIDDEN_ATTRIBUTE_GROUPS,
  hasHiddenAttributes,
  hiddenAttributeColorValue,
} from '../utils/hiddenAttributes.js'
// biome-ignore lint/correctness/noUnusedImports: used in template
import PanelCard from './player-detail/PanelCard.vue'
// biome-ignore lint/correctness/noUnusedImports: used in template
import RatingRow from './player-detail/RatingRow.vue'

const props = defineProps({
  player: { type: Object, default: null },
})

const uiStore = useUiStore()
const playerStore = usePlayerStore()

// biome-ignore lint/correctness/noUnusedVariables: used in template
const groups = HIDDEN_ATTRIBUTE_GROUPS

// Shown only with the toggle on and a Dataset that carries hidden attributes; CSV
// Datasets never show the card.
// biome-ignore lint/correctness/noUnusedVariables: used in template
const visible = computed(
  () => uiStore.showHiddenAttributes && hasHiddenAttributes(playerStore.allPlayers)
)

// biome-ignore lint/correctness/noUnusedVariables: used in template
const playerHasValues = computed(() => Object.keys(props.player?.hiddenAttributes ?? {}).length > 0)

// Same 1-20 colour scale as the other attributes, inverted where lower is better.
// biome-ignore lint/correctness/noUnusedVariables: used in template
const colourClass = (name) =>
  getUnifiedRatingClass(hiddenAttributeColorValue(name, props.player?.hiddenAttributes?.[name]), 20)
</script>

<style lang="scss" scoped>
.hidden-attribute-group {
    margin: 0 16px 4px;
    font-size: 0.75rem;
    font-weight: 600;
    text-transform: uppercase;
    opacity: 0.7;

    &:not(:first-child) {
        margin-top: 12px;
    }
}
</style>
