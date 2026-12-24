<template>
  <section class="stat-panel" aria-label="Minimum stats">
    <header class="stat-panel__header">
      <div class="stat-panel__title">
        <h2>Minimum stats</h2>
        <q-btn
          v-if="activeCount"
          flat
          dense
          no-caps
          label="Reset"
          class="stat-panel__reset"
          @click="$emit('reset')"
        />
        <q-btn flat dense round icon="close" aria-label="Close minimum stats" @click="$emit('close')" />
      </div>
      <input
        v-model="search"
        type="search"
        class="filter-field"
        placeholder="Find any stat, e.g. finishing or xG"
        aria-label="Find a stat"
      />
    </header>

    <div class="stat-panel__groups">
      <div v-for="group in shownGroups" :key="group.name">
        <button
          type="button"
          class="stat-group"
          :aria-expanded="group.open"
          :disabled="Boolean(needle)"
          @click="toggle(group)"
        >
          <span>{{ group.name }}</span>
          <span v-if="group.activeCount" class="stat-group__count">{{ group.activeCount }} set</span>
          <q-icon v-if="!needle" :name="group.open ? 'expand_less' : 'expand_more'" size="1.2rem" />
        </button>
        <template v-if="group.open">
          <StatFilterRow
            v-for="stat in group.stats"
            :key="stat.key"
            :stat="stat"
            :model-value="boundOf(stat)"
            @update:model-value="$emit('set', stat.key, $event)"
          />
        </template>
      </div>
      <p v-if="!shownGroups.length" class="stat-panel__empty">
        No stat in this Dataset matches “{{ search }}”.
      </p>
    </div>
  </section>
</template>

<script setup>
import { computed, reactive, ref } from 'vue'
import { isBoundSet } from '../../utils/statCatalogue'
import StatFilterRow from './StatFilterRow.vue'

const props = defineProps({
  // The stats of the Dataset's players, see statGroupsOf().
  groups: { type: Array, required: true },
  filters: { type: Object, required: true },
})
defineEmits(['set', 'reset', 'close'])

const search = ref('')
const needle = computed(() => search.value.trim().toLowerCase())
const boundOf = (stat) => {
  const value = props.filters[stat.key]
  return isBoundSet(stat, value) ? value : null
}
const countActive = (stats) => stats.filter((stat) => boundOf(stat) !== null).length

// Groups the user opened or closed; the others follow `opensAtFirst`.
const toggled = reactive({})
const opensAtFirst = new Set([
  'Ratings',
  ...props.groups.filter(({ stats }) => countActive(stats) > 0).map(({ name }) => name),
])
const toggle = ({ name, open }) => {
  toggled[name] = !open
}

const matches = (stat, group) =>
  `${stat.name} ${stat.short} ${group}`.toLowerCase().includes(needle.value)
const shownGroups = computed(() =>
  props.groups
    .map(({ name, stats }) => ({
      name,
      stats: needle.value ? stats.filter((stat) => matches(stat, name)) : stats,
      activeCount: countActive(stats),
      open: Boolean(needle.value) || (toggled[name] ?? opensAtFirst.has(name)),
    }))
    .filter(({ stats }) => stats.length > 0)
)
const activeCount = computed(() => props.groups.reduce((n, { stats }) => n + countActive(stats), 0))
</script>

<style lang="scss" scoped>
.stat-panel {
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--surface-card);
  color: var(--text-primary);
}

.stat-panel__header {
  padding: 12px 16px;
  border-bottom: 1px solid var(--surface-border);
}

.stat-panel__title {
  display: flex;
  align-items: center;
  margin-bottom: 8px;

  h2 {
    flex: 1;
    margin: 0;
    font-size: 1rem;
    font-weight: 600;
    line-height: 1.5;
  }
}

.stat-panel__reset {
  margin-right: 4px;
  color: var(--accent) !important;
}

.stat-panel__groups {
  flex: 1;
  min-height: 0;
  padding: 4px 16px 16px;
  overflow-y: auto;
}

.stat-group {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 40px;
  padding: 0;
  border: 0;
  background: none;
  color: var(--text-primary);
  font: inherit;
  font-size: 0.88rem;
  font-weight: 600;
  text-align: left;
  cursor: pointer;

  &:disabled {
    cursor: default;
  }

  &:focus-visible {
    outline: 2px solid var(--accent);
  }

  > span:first-child {
    flex: 1;
  }
}

.stat-group__count {
  color: var(--accent);
  font-size: 0.8rem;
}

.stat-panel__empty {
  padding: 24px 0;
  color: var(--text-secondary);
}
</style>
