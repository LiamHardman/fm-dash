<template>
    <SectionCard title="Search Filters" icon="filter_list">
        <div class="row q-col-gutter-x-md q-col-gutter-y-md">
            <div class="col-12 col-md-6">
                <q-select
                    :model-value="finder.position"
                    :options="finder.positionOptions"
                    label="Position / Group"
                    v-bind="selectStyle"
                    emit-value
                    map-options
                    clearable
                    @update:model-value="finder.selectPosition"
                />
            </div>

            <div class="col-12 col-md-6">
                <q-select
                    :model-value="finder.role"
                    :options="finder.roleOptions"
                    label="Role"
                    v-bind="selectStyle"
                    emit-value
                    map-options
                    clearable
                    :disable="!hasRoles"
                    :hint="roleHint"
                    @update:model-value="finder.selectRole"
                />
            </div>

            <div class="col-12 col-md-6">
                <q-select
                    v-model="finder.basePlayerName"
                    :options="finder.basePlayerOptions"
                    label="Select Player for Upgrade Base"
                    option-label="name"
                    option-value="name"
                    v-bind="selectStyle"
                    emit-value
                    map-options
                    clearable
                    :disable="finder.basePlayerOptions.length === 0"
                    :hint="basePlayerHint"
                >
                    <template #option="{ opt, itemProps }">
                        <q-item v-bind="itemProps" :dark="$q.dark.isActive">
                            <q-item-section>
                                <q-item-label>{{ opt.name }}</q-item-label>
                                <q-item-label caption>
                                    Overall ({{ ratingName }}):
                                    {{ getRoleRating(opt, finder.role, finder.position) }}
                                </q-item-label>
                            </q-item-section>
                        </q-item>
                    </template>
                </q-select>
            </div>

            <div class="col-12 col-md-6">
                <FilterSlider
                    v-model="finder.maxAge"
                    :label="`Maximum Age: ${finder.maxAge === MAX_AGE ? 'Any' : finder.maxAge}`"
                    :value-label="`${finder.maxAge}${finder.maxAge === MAX_AGE ? '+' : ''} yrs`"
                    :min="MIN_AGE"
                    :max="MAX_AGE"
                    clearable
                />
            </div>

            <div class="col-12 col-md-6">
                <FilterSlider
                    v-model="finder.maxValue"
                    :label="`Max Transfer Value (${currencySymbol}):`"
                    v-bind="moneySlider(finder.maxValue, finder.valueRange)"
                />
            </div>

            <div class="col-12 col-md-6">
                <FilterSlider
                    v-model="finder.maxSalary"
                    :label="`Max Salary (${currencySymbol}):`"
                    v-bind="moneySlider(finder.maxSalary, finder.salaryRange)"
                />
            </div>
        </div>

        <q-btn
            color="secondary"
            icon="tune"
            :label="statFilterCount ? `Stat Filters (${statFilterCount})` : 'Stat Filters'"
            class="full-width q-py-sm q-mt-md"
            outline
            no-caps
            @click="showStatFilters = true"
        />
        <q-btn
            color="primary"
            icon="search"
            label="Find Upgrades"
            class="full-width q-py-sm q-mt-md"
            no-caps
            :loading="finder.isSearching"
            :disable="!finder.basePlayerName"
            @click="finder.findUpgrades()"
        />

        <StatFiltersDialog
            v-model:show="showStatFilters"
            :stats="finder.minStats"
            @change="(stat, minimum) => (finder.minStats[stat] = minimum)"
            @reset="finder.resetStats"
        />
    </SectionCard>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useSelectStyle } from '../../composables/useSelectStyle'
import { MAX_AGE, MIN_AGE } from '../../composables/useUpgradeFinder'
import { formatCurrency } from '../../utils/currencyUtils'
import { getRoleRating } from '../../utils/roleRatings'
import SectionCard from '../layout/SectionCard.vue'
import FilterSlider from './FilterSlider.vue'
import StatFiltersDialog from './StatFiltersDialog.vue'

const props = defineProps({
  // The reactive state of useUpgradeFinder.
  finder: { type: Object, required: true },
  currencySymbol: { type: String, required: true },
})

const selectStyle = useSelectStyle()
const showStatFilters = ref(false)

const statFilterCount = computed(() => Object.values(props.finder.minStats).filter(Boolean).length)

// The first option is "Any Role".
const hasRoles = computed(() => props.finder.roleOptions.length > 1)
const roleHint = computed(() => {
  if (!props.finder.position) return 'Select position first'
  return hasRoles.value ? '' : 'No specific roles for this position'
})

// What the ratings are for: "Poacher - Attack", or the position when no role is chosen.
const ratingName = computed(
  () => props.finder.role?.split(' - ').slice(1).join(' - ') || props.finder.position
)
const basePlayerHint = computed(() => {
  const { teamName, position, basePlayerOptions, baseRating } = props.finder
  if (baseRating !== null) return `Base Overall (${ratingName.value}): ${baseRating}`
  if (!teamName || !position) return 'Select team and position first'
  if (basePlayerOptions.length === 0) return 'No players in this team/position'
  return 'Select a player to set base overall'
})

// About 200 steps, each of a round amount.
const getStep = ({ min, max }) => 10 ** Math.max(0, Math.floor(Math.log10((max - min || 1) / 50)))

const moneySlider = (amount, range) => ({
  ...range,
  step: getStep(range),
  valueLabel: amount === range.max ? 'Any' : formatCurrency(amount, props.currencySymbol),
  disable: range.min === range.max,
  clearable: true,
})
</script>
