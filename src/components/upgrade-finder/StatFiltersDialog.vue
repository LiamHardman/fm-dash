<template>
    <q-dialog v-model="show" persistent>
        <q-card class="stat-filters">
            <DialogHeader icon="tune" title="Stat Filters" />

            <q-card-section>
                <div class="text-caption q-mb-md">
                    Set minimum values for player attributes. Only players meeting all criteria will be shown.
                </div>

                <div class="row q-col-gutter-md">
                    <div v-for="group in GROUPS" :key="group.title" class="col-12 col-md-6">
                        <div class="text-subtitle2 q-mb-sm">{{ group.title }}</div>
                        <FilterSlider
                            v-for="[stat, name, color] in group.stats"
                            :key="stat"
                            :model-value="stats[stat]"
                            :label="`${stat} (${name}): ${stats[stat]}`"
                            :max="99"
                            :color="color"
                            class="q-mb-md"
                            @update:model-value="$emit('change', stat, $event)"
                        />
                    </div>
                </div>

                <div class="row q-col-gutter-md q-mt-lg">
                    <div class="col-6">
                        <q-btn
                            color="grey"
                            label="Reset All"
                            class="full-width"
                            outline
                            @click="$emit('reset')"
                        />
                    </div>
                    <div class="col-6">
                        <q-btn v-close-popup color="primary" label="Apply Filters" class="full-width" />
                    </div>
                </div>
            </q-card-section>
        </q-card>
    </q-dialog>
</template>

<script setup>
import DialogHeader from '../layout/DialogHeader.vue'
import FilterSlider from './FilterSlider.vue'

const show = defineModel('show', { type: Boolean, required: true })
defineProps({
  // The minimum per stat: { PAC: 0, ... }
  stats: { type: Object, required: true },
})
defineEmits(['change', 'reset'])

const GROUPS = [
  {
    title: 'Outfield Player Attributes',
    stats: [
      ['PAC', 'Pace', 'orange'],
      ['DRI', 'Dribbling', 'blue'],
      ['SHO', 'Shooting', 'red'],
      ['PAS', 'Passing', 'green'],
      ['DEF', 'Defending', 'purple'],
      ['PHY', 'Physical', 'brown'],
    ],
  },
  {
    title: 'Goalkeeper Attributes',
    stats: [
      ['GK', 'Goalkeeping', 'teal'],
      ['DIV', 'Diving', 'cyan'],
      ['HAN', 'Handling', 'indigo'],
      ['REF', 'Reflexes', 'deep-orange'],
      ['KIC', 'Kicking', 'lime'],
      ['SPD', 'Speed', 'amber'],
      ['POS', 'Positioning', 'pink'],
    ],
  },
]
</script>

<style lang="scss" scoped>
.stat-filters {
    width: 800px;
    max-width: 95vw;
}
</style>
