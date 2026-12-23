<template>
  <div class="performance-filters">
    <template v-if="showPositions">
      <SegmentedControl
        :model-value="activeGroup"
        :options="groupOptions"
        label="Position group"
        @update:model-value="selectGroup"
      />
      <q-select
        :model-value="specificPositions"
        :options="positionOptions"
        :display-value="specificPositions.join(', ') || 'Any'"
        label="Position"
        dense
        outlined
        multiple
        emit-value
        map-options
        options-dense
        class="performance-filters__position"
        @update:model-value="selectPositions"
      />
    </template>
    <q-select
      :model-value="divisions"
      :options="divisionOptions"
      :display-value="divisionText"
      label="Leagues"
      dense
      outlined
      multiple
      clearable
      use-input
      input-debounce="150"
      options-dense
      class="performance-filters__division"
      @filter="filterDivisions"
      @update:model-value="$emit('update:divisions', $event || [])"
    >
      <template #no-option>
        <q-item><q-item-section class="text-grey">No leagues found</q-item-section></q-item>
      </template>
    </q-select>
    <label class="performance-filters__slider">
      <span>Minutes <b>{{ minutes.toLocaleString() }}+</b></span>
      <q-slider
        :model-value="minutes"
        :min="0"
        :max="maxMinutes"
        :step="50"
        aria-label="Minimum minutes played"
        @update:model-value="$emit('update:minutes', $event)"
      />
    </label>
    <label class="performance-filters__slider">
      <span>Overall <b>{{ overall }}+</b></span>
      <q-slider
        :model-value="overall"
        :min="0"
        :max="maxOverall"
        aria-label="Minimum overall rating"
        @update:model-value="$emit('update:overall', $event)"
      />
    </label>
  </div>
</template>

<script>
import { computed, defineComponent, ref, watch } from 'vue'
import SegmentedControl from './components/SegmentedControl.vue'
import { OUTFIELD_GROUPS, OUTFIELD_POSITIONS, POSITION_GROUPS } from './positions'

const ALL_OUTFIELD = 'Outfield'

export default defineComponent({
  name: 'PerformanceFilters',
  components: { SegmentedControl },
  props: {
    showPositions: { type: Boolean, default: true },
    positions: { type: Array, required: true },
    divisions: { type: Array, required: true },
    availableDivisions: { type: Array, required: true },
    minutes: { type: Number, required: true },
    maxMinutes: { type: Number, required: true },
    overall: { type: Number, required: true },
    maxOverall: { type: Number, required: true },
  },
  emits: ['update:positions', 'update:divisions', 'update:minutes', 'update:overall'],
  setup(props, { emit }) {
    // The selection is either position groups, picked with the buttons, or single positions.
    const specificPositions = computed(() => props.positions.filter((p) => !POSITION_GROUPS[p]))
    const activeGroup = computed(() => {
      if (specificPositions.value.length > 0) return null
      return props.positions.length === 1 ? props.positions[0] : ALL_OUTFIELD
    })
    const selectGroup = (group) =>
      emit('update:positions', group === ALL_OUTFIELD ? [...OUTFIELD_GROUPS] : [group])
    const selectPositions = (positions) =>
      emit('update:positions', positions?.length ? positions : [...OUTFIELD_GROUPS])

    const divisionOptions = ref(props.availableDivisions)
    watch(
      () => props.availableDivisions,
      (divisions) => {
        divisionOptions.value = divisions
      }
    )
    const filterDivisions = (text, update) =>
      update(() => {
        const needle = text.toLowerCase()
        divisionOptions.value = props.availableDivisions.filter((d) =>
          d.toLowerCase().includes(needle)
        )
      })
    const divisionText = computed(() => {
      const [first, ...others] = props.divisions
      if (!first) return 'All leagues'
      return others.length ? `${props.divisions.length} leagues` : first
    })

    return {
      specificPositions,
      activeGroup,
      selectGroup,
      selectPositions,
      divisionOptions,
      filterDivisions,
      divisionText,
      positionOptions: OUTFIELD_POSITIONS,
      groupOptions: [
        { value: ALL_OUTFIELD, label: 'All outfield' },
        { value: 'Attacker', label: 'Attackers' },
        { value: 'Midfielder', label: 'Midfielders' },
        { value: 'Defender', label: 'Defenders' },
      ],
    }
  },
})
</script>

<style lang="scss" scoped>
.performance-filters {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px 20px;

  &__position {
    width: 140px;
  }

  &__division {
    width: 230px;
  }

  &__slider {
    width: 150px;
    font-size: 0.8rem;
    color: var(--text-secondary);

    b {
      color: var(--text-primary);
      font-variant-numeric: tabular-nums;
    }
  }
}
</style>
