<template>
  <div class="filter-bar">
    <div class="filter-bar__row">
      <label class="filter-bar__search">
        <q-icon name="search" size="1.2rem" />
        <input
          type="search"
          class="filter-field"
          placeholder="Player name"
          aria-label="Player name"
          :value="filters.name"
          @input="searchByName($event.target.value)"
        />
      </label>

      <FilterPill label="Position" :summary="positionSummary" :width="260">
        <div class="positions" role="group" aria-label="Positions">
          <template v-for="(position, index) in POSITION_GRID" :key="index">
            <button
              v-if="position"
              type="button"
              class="filter-choice"
              :aria-pressed="filters.position.includes(position)"
              @click="togglePosition(position)"
            >
              {{ position }}
            </button>
            <span v-else />
          </template>
        </div>
        <label class="filter-bar__role">
          Role
          <select
            class="filter-field"
            :value="filters.role || ''"
            :disabled="!roleOptions.length"
            @change="update({ role: $event.target.value || null })"
          >
            <option value="">{{ filters.position.length ? 'Any role' : 'Choose a position first' }}</option>
            <option v-for="role in roleOptions" :key="role" :value="role">{{ roleLabel(role) }}</option>
          </select>
        </label>
      </FilterPill>

      <FilterPill label="Age" :summary="ageSummary">
        <RangeFields
          label="age"
          :min="age.min"
          :max="age.max"
          :choices="AGE_CHOICES"
          @change="setAge"
        />
      </FilterPill>

      <FilterPill label="Value" :summary="valueSummary">
        <h3>Transfer value ({{ currencySymbol }}, millions)</h3>
        <RangeFields
          label="value in millions"
          :min="value.min"
          :max="value.max"
          :choices="VALUE_CHOICES"
          @change="setValue"
        />
      </FilterPill>

      <FilterPill label="Salary" :summary="salarySummary">
        <h3>Salary ({{ currencySymbol }}, thousands)</h3>
        <RangeFields
          label="salary in thousands"
          :min="salary.min"
          :max="salary.max"
          @change="setSalary"
        />
        <p class="filter-bar__hint">Free agents count with what they are likely to ask for, shown with a ~.</p>
      </FilterPill>

      <FilterPill v-if="contractsAvailable || contractSummary" label="Contract" :summary="contractSummary">
        <h3>Time left on the contract (months)</h3>
        <RangeFields
          label="months left on the contract"
          :min="contract.min"
          :max="contract.max"
          :choices="CONTRACT_CHOICES"
          @change="setContract"
        />
        <p class="filter-bar__hint">Counted from the in-game date. Free agents are left out.</p>
      </FilterPill>

      <FilterPill v-if="interestAvailable || filters.minInterest" label="Interest" :summary="interestSummary">
        <h3>Interest in joining your club</h3>
        <button
          v-for="choice in [{ value: null, label: 'Any' }, ...INTEREST_CHOICES]"
          :key="choice.label"
          type="button"
          class="filter-choice filter-bar__preset"
          :aria-pressed="(filters.minInterest || null) === choice.value"
          @click="update({ minInterest: choice.value })"
        >
          {{ choice.label }}
        </button>
        <p class="filter-bar__hint">{{ INTEREST_HINT }}. Players it isn't known for stay in the list.</p>
      </FilterPill>

      <FilterPill label="Club" :summary="listSummary(filters.club, 'clubs')">
        <OptionList
          label="Club"
          :model-value="filters.club"
          :options="options.club"
          @update:model-value="update({ club: $event })"
        />
      </FilterPill>

      <FilterPill label="More" :summary="moreCount ? `${moreCount} on` : ''" :width="300">
        <label v-for="toggle in toggles" :key="toggle.key" class="filter-bar__toggle">
          <input
            type="checkbox"
            :checked="filters[toggle.key]"
            @change="update({ [toggle.key]: $event.target.checked })"
          />
          {{ toggle.label }}
        </label>
        <details v-for="list in moreLists" :key="list.key" class="filter-bar__more">
          <summary>
            {{ list.label }}
            <span v-if="filters[list.key].length">{{ filters[list.key].length }}</span>
          </summary>
          <OptionList
            :label="list.label"
            :model-value="filters[list.key]"
            :options="options[list.key]"
            @update:model-value="update({ [list.key]: $event })"
          />
        </details>
      </FilterPill>

      <FilterPill label="Presets" :summary="presetLabel" :width="240">
        <template #default="{ close }">
          <button
            v-for="preset in presets"
            :key="preset.key"
            type="button"
            class="filter-choice filter-bar__preset"
            :aria-pressed="preset.key === activePreset"
            @click="$emit('preset', preset.key), close()"
          >
            {{ preset.label }}
          </button>
          <p class="filter-bar__hint">A preset replaces your current filters.</p>
        </template>
      </FilterPill>

      <q-btn
        no-caps
        unelevated
        icon="tune"
        class="filter-pill"
        :class="{ 'filter-pill--on': statsOpen || stats.length }"
        :aria-expanded="statsOpen"
        :label="stats.length ? `Minimum stats: ${stats.length}` : 'Minimum stats'"
        @click="$emit('toggle-stats')"
      />
    </div>

    <div class="filter-bar__results">
      <strong aria-live="polite">{{ resultText }}</strong>
      <span
        v-for="chip in chips"
        :key="chip.key"
        class="filter-chip"
        :class="{ 'filter-chip--idle': chip.idle }"
        :title="chip.idle ? 'This filter is ignored' : undefined"
      >
        <span>{{ chip.label }}{{ chip.idle }}</span>
        <button type="button" :aria-label="`Remove ${chip.label}`" @click="$emit('remove', chip.key)">
          <q-icon name="close" size="0.95rem" />
        </button>
      </span>
      <button v-if="hasFilters" type="button" class="filter-bar__clear" @click="$emit('clear')">
        Clear all
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { regionName } from '../../composables/usePlayerFilters'
import { formatCurrency } from '../../utils/currencyUtils'
import { debounce } from '../../utils/debounce'
import { INTEREST_CHOICES, INTEREST_HINT } from '../../utils/interest'
import { contractRangeText } from '../../utils/playerFacts'
import { MAX_AGE, MIN_AGE } from '../../utils/playerFilter'
import { roleLabel } from '../../utils/playerRoles'
import { describeBound } from '../../utils/statCatalogue'
import FilterPill from './FilterPill.vue'
import OptionList from './OptionList.vue'
import RangeFields from './RangeFields.vue'

const props = defineProps({
  filters: { type: Object, required: true },
  hasFilters: { type: Boolean, default: false },
  showHidden: { type: Boolean, default: false },
  // The stats that have a bound, and the keys of those that are ignored: no player in the
  // Dataset has them, or Settings hides them.
  stats: { type: Array, default: () => [] },
  idleStats: { type: Array, default: () => [] },
  statsOpen: { type: Boolean, default: false },
  presets: { type: Array, required: true },
  activePreset: { type: String, default: null },
  // The Dataset's choices, by filter: club, nationality, division, personality, mediaHandling.
  options: { type: Object, required: true },
  roles: { type: Array, default: () => [] },
  currencySymbol: { type: String, default: '£' },
  infAvailable: { type: Boolean, default: false },
  contractsAvailable: { type: Boolean, default: false },
  interestAvailable: { type: Boolean, default: false },
  resultCount: { type: Number, required: true },
  totalCount: { type: Number, required: true },
})
const emit = defineEmits(['update', 'remove', 'clear', 'preset', 'toggle-stats'])
const update = (changes) => emit('update', changes)

// As on the pitch, attack at the top.
const POSITION_GRID = [
  ...[null, 'ST', null],
  ...['AML', 'AMC', 'AMR'],
  ...['ML', 'MC', 'MR'],
  ...['WBL', 'DM', 'WBR'],
  ...['DL', 'DC', 'DR'],
  ...[null, 'GK', null],
]
const AGE_CHOICES = [
  { label: 'Under 21', max: 20 },
  { label: '21–25', min: 21, max: 25 },
  { label: '26–30', min: 26, max: 30 },
  { label: 'Over 30', min: 31 },
]
const VALUE_CHOICES = [
  { label: 'Up to 5', max: 5 },
  { label: '5–20', min: 5, max: 20 },
  { label: 'Over 20', min: 20 },
]

const CONTRACT_CHOICES = [
  { label: 'Up to 6 months', max: 6 },
  { label: 'Up to 1 year', max: 12 },
  { label: 'Up to 2 years', max: 24 },
  { label: 'Up to 3 years', max: 36 },
  { label: 'Up to 4 years', max: 48 },
  { label: 'Over 4 years', min: 48 },
]

const searchByName = debounce((name) => update({ name }), 150)

const togglePosition = (position) => {
  const { position: selected } = props.filters
  update({
    position: selected.includes(position)
      ? selected.filter((other) => other !== position)
      : [...selected, position],
  })
}
const roleOptions = computed(() =>
  props.roles
    .filter((role) => props.filters.position.some((position) => role.startsWith(`${position} - `)))
    .sort()
)
const positionSummary = computed(
  () => roleLabel(props.filters.role) || props.filters.position.join(', ')
)

// Ranges have null for an open end; the filters have the end of the scale, or 0.
const age = computed(() => {
  const { min, max } = props.filters.ageRange
  return { min: min > MIN_AGE ? min : null, max: max < MAX_AGE ? max : null }
})
const setAge = ({ min, max }) => update({ ageRange: { min: min ?? MIN_AGE, max: max || MAX_AGE } })

const inUnits = (amount, unit) => (amount > 0 ? Number((amount / unit).toFixed(6)) : null)
const value = computed(() => {
  const { min, max } = props.filters.transferValueRangeLocal
  return { min: inUnits(min, 1e6), max: inUnits(max, 1e6) }
})
const setValue = ({ min, max }) =>
  update({
    transferValueRangeLocal: {
      min: Math.round((min || 0) * 1e6),
      max: Math.round((max || 0) * 1e6),
      userSet: Boolean(min || max),
    },
  })
const salary = computed(() => ({
  min: inUnits(props.filters.minSalary, 1e3),
  max: inUnits(props.filters.maxSalary, 1e3),
}))
const setSalary = ({ min, max }) =>
  update({ minSalary: Math.round((min || 0) * 1e3), maxSalary: Math.round((max || 0) * 1e3) })

const contract = computed(() => {
  const { min, max } = props.filters.contractMonths
  return { min: min || null, max: max || null }
})
const setContract = ({ min, max }) => update({ contractMonths: { min: min || 0, max: max || 0 } })
const contractSummary = computed(() => contractRangeText(props.filters.contractMonths))

const rangeSummary = ({ min, max }, format = String) => {
  if (min !== null && max !== null) return `${format(min)}–${format(max)}`
  if (min !== null) return `${format(min)}+`
  return max === null ? '' : `up to ${format(max)}`
}
const ageSummary = computed(() => rangeSummary(age.value))
const moneySummary = (min, max) =>
  rangeSummary({ min: min || null, max: max || null }, (amount) =>
    formatCurrency(amount, props.currencySymbol)
  )
const valueSummary = computed(() => {
  const { min, max } = props.filters.transferValueRangeLocal
  return moneySummary(min, max)
})
const salarySummary = computed(() => moneySummary(props.filters.minSalary, props.filters.maxSalary))
const interestSummary = computed(
  () => INTEREST_CHOICES.find(({ value }) => value === props.filters.minInterest)?.label || ''
)
const listSummary = (selected, noun) =>
  selected.length > 1 ? `${selected.length} ${noun}` : selected[0] || ''

const toggles = computed(() => [
  { key: 'freeAgentsOnly', label: 'Free agents only' },
  // FM info flags (save imports, FM27 CSV-mod exports with an Inf column)
  ...(props.infAvailable
    ? [
        { key: 'hideInjured', label: 'Hide injured' },
        { key: 'loanListedOnly', label: 'Listed for loan' },
      ]
    : []),
])
const moreLists = computed(() =>
  [
    { key: 'nationality', label: 'Nationality' },
    { key: 'division', label: 'Division' },
    { key: 'personality', label: 'Personality' },
    { key: 'mediaHandling', label: 'Media handling' },
  ].filter(({ key }) => props.options[key].length > 0 || props.filters[key].length > 0)
)
const moreChips = computed(() => {
  const chips = toggles.value.filter(({ key }) => props.filters[key])
  for (const { key, label } of moreLists.value) {
    const selected = props.filters[key]
    if (!selected.length) continue
    const names = selected.length > 2 ? `${selected.length} selected` : selected.join(', ')
    chips.push({ key, label: `${label}: ${names}` })
  }
  return chips
})
const moreCount = computed(() => moreChips.value.length)

const presetLabel = computed(
  () => props.presets.find(({ key }) => key === props.activePreset)?.label || ''
)

const idleReason = (stat) => {
  if (!props.idleStats.includes(stat.key)) return ''
  return stat.isHidden && !props.showHidden ? ' (off in Settings)' : ' (not in this Dataset)'
}

// Whatever the row above does not already spell out.
const chips = computed(() => {
  const region = props.filters.continentNationalities
  return [
    ...moreChips.value,
    ...(region.length
      ? [{ key: 'continentNationalities', label: `Region: ${regionName(region)}` }]
      : []),
    ...props.stats.map((stat) => ({
      key: stat.key,
      label: describeBound(stat, props.filters[stat.key]),
      idle: idleReason(stat),
    })),
  ]
})

const resultText = computed(() => {
  const total = props.totalCount.toLocaleString()
  return props.resultCount === props.totalCount
    ? `${total} players`
    : `${props.resultCount.toLocaleString()} of ${total} players`
})
</script>

<style lang="scss" scoped>
.filter-bar {
  padding: 10px 1rem;
  border-top: 1px solid var(--surface-border);
}

.filter-bar__row,
.filter-bar__results {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.filter-bar__search {
  position: relative;
  flex: 1 1 180px;
  max-width: 320px;

  .q-icon {
    position: absolute;
    top: 50%;
    left: 10px;
    transform: translateY(-50%);
    color: var(--text-secondary);
  }

  .filter-field {
    height: 36px;
    padding-left: 34px;
  }
}

.filter-bar__results {
  min-height: 28px;
  margin-top: 8px;
  font-size: 0.85rem;
  color: var(--text-primary);
}

.filter-chip {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  padding-left: 10px;
  border-radius: var(--radius-sm);
  background: var(--accent-soft-strong);
  color: var(--accent);
  font-weight: 500;

  button {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    cursor: pointer;
  }
}

.filter-chip--idle {
  background: var(--surface-raised);
  color: var(--text-secondary);
}

.filter-chip button:focus-visible,
.filter-bar__clear:focus-visible {
  outline: 2px solid var(--accent);
  border-radius: 6px;
}

.filter-bar__clear {
  min-height: 28px;
  padding: 0 6px;
  border: 0;
  background: none;
  color: var(--accent);
  font: inherit;
  font-weight: 600;
  cursor: pointer;

  &:hover {
    text-decoration: underline;
  }
}

h3 {
  margin: 0 0 10px;
  font-size: 0.85rem;
  font-weight: 600;
  line-height: 1.4;
}

.positions {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 6px;
}

.filter-bar__role {
  display: block;
  margin-top: 14px;
  font-size: 0.85rem;
  font-weight: 600;

  select {
    margin-top: 6px;
    font-weight: 400;
  }

  option {
    background: var(--surface-card);
    color: var(--text-primary);
  }
}

.filter-bar__toggle {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 34px;
  font-size: 0.85rem;
  cursor: pointer;

  input {
    width: 16px;
    height: 16px;
    accent-color: var(--accent);
  }
}

.filter-bar__more {
  border-top: 1px solid var(--surface-border);
  font-size: 0.85rem;

  summary {
    padding: 9px 0;
    font-weight: 600;
    cursor: pointer;

    span {
      margin-left: 4px;
      color: var(--accent);
    }
  }
}

.filter-bar__preset {
  display: block;
  width: 100%;
  margin-bottom: 6px;
  text-align: left;
}

.filter-bar__hint {
  margin: 8px 0 0;
  color: var(--text-secondary);
  font-size: 0.8rem;
}

// One line that scrolls sideways, which leaves the table its height.
@media (max-width: 768px) {
  .filter-bar {
    padding: 8px 0.75rem;
  }

  .filter-bar__row {
    flex-wrap: nowrap;
    overflow-x: auto;
    scrollbar-width: none;

    > * {
      flex-shrink: 0;
    }
  }

  .filter-bar__search {
    flex: 0 0 160px;
  }

  .filter-bar__results {
    flex-wrap: nowrap;
    overflow-x: auto;
    white-space: nowrap;
  }
}
</style>
