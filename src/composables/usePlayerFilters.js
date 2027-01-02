import { computed, ref, toValue } from 'vue'
import {
  EUCountries,
  getAllAfricanCountries,
  getAllEuropeanCountries,
  getAllSouthAmericanCountries,
} from '../utils/countryMapping'
import { interestText } from '../utils/interest.js'
import { MAX_AGE, MIN_AGE } from '../utils/playerFilter.js'
import { isBoundSet, statForKey } from '../utils/statCatalogue.js'

/**
 * Every filter switched off. Stats have no entry until they are given a bound, and limits are 0
 * until set, so nothing here depends on the Dataset.
 */
export const defaultFilters = () => ({
  name: '',
  club: [],
  position: [],
  role: null,
  nationality: [],
  division: [],
  continentNationalities: [],
  mediaHandling: [],
  personality: [],
  ageRange: { min: MIN_AGE, max: MAX_AGE },
  transferValueRangeLocal: { min: 0, max: 0, userSet: false },
  minSalary: 0,
  maxSalary: 0,
  contractMonths: { min: 0, max: 0 }, // months left on the contract
  minInterest: null, // the lowest level of utils/interest.js
  freeAgentsOnly: false,
  hideInjured: false,
  loanListedOnly: false,
})

/** Limits what the players may cost to the budgets of the managed club, those that are known. */
export const budgetFilters = ({ transferBudget, spareWages } = {}) => ({
  // A limit of 0 means none, so a club with nothing to spend gets no limit.
  ...(transferBudget > 0 && {
    transferValueRangeLocal: { min: 0, max: transferBudget, userSet: true },
  }),
  ...(spareWages > 0 && { maxSalary: spareWages }),
})

const isActive = (key, value) => {
  if (key === 'ageRange') return value.min > MIN_AGE || value.max < MAX_AGE
  if (key === 'transferValueRangeLocal') return value.userSet && (value.min > 0 || value.max > 0)
  if (key === 'contractMonths') return value.min > 0 || value.max > 0
  if (Array.isArray(value)) return value.length > 0
  const stat = statForKey(key)
  return stat ? isBoundSet(stat, value) : Boolean(value)
}

const number = (value, fallback) => (Number.isFinite(value) ? value : fallback)

/** A filter of a saved or shared search in today's form; undefined when it cannot be one. */
function restore(key, value, fallback) {
  if (statForKey(key)) return Number.isFinite(value) ? value : undefined
  if (Array.isArray(fallback)) {
    // An unset choice was saved as '' by older searches, and the club as a single name.
    return (Array.isArray(value) ? value : [value]).filter((v) => typeof v === 'string' && v)
  }
  if (typeof fallback === 'boolean') return value === true
  if (typeof fallback === 'number') return number(value, undefined)
  if (key === 'minInterest') return interestText(value) ? value : undefined
  if (key === 'name' || key === 'role') return typeof value === 'string' ? value : undefined
  if (!value || typeof value !== 'object') return undefined
  const range = { min: number(value.min, fallback.min), max: number(value.max, fallback.max) }
  return key === 'transferValueRangeLocal' ? { ...range, userSet: value.userSet === true } : range
}

const REGIONS = [
  { key: 'eu-players', label: 'EU players', region: 'EU', countries: () => EUCountries },
  {
    key: 'european-players',
    label: 'European players',
    region: 'Europe',
    countries: getAllEuropeanCountries,
  },
  {
    key: 'south-american-players',
    label: 'South American players',
    region: 'South America',
    countries: getAllSouthAmericanCountries,
  },
  {
    key: 'african-players',
    label: 'African players',
    region: 'Africa',
    countries: getAllAfricanCountries,
  },
]

/** The name of a region preset's countries. */
export const regionName = (countries) =>
  REGIONS.find((region) => region.countries().join() === countries.join())?.region ||
  `${countries.length} countries`

/**
 * The filters of the players page: their state, what of it is active, and the presets.
 * @param paAvailable getter/ref: the Dataset has true potential abilities
 * @param highestValue getter/ref: the highest transfer value in the Dataset
 */
export function usePlayerFilters({ paAvailable, highestValue }) {
  const filters = ref(defaultFilters())
  const activePreset = ref(null)

  // What the user has set. This is also what searches save and share.
  const activeFilters = computed(() =>
    Object.fromEntries(Object.entries(filters.value).filter(([key, value]) => isActive(key, value)))
  )
  // Keeps its identity while the same stats are filtered by, whatever their bounds: the table's
  // columns follow from it.
  const activeStats = computed((previous) => {
    const stats = Object.keys(activeFilters.value).map(statForKey).filter(Boolean)
    const isSame =
      previous?.length === stats.length && stats.every((stat, index) => stat === previous[index])
    return isSame ? previous : stats
  })

  const replaceFilters = (changes, preset = null) => {
    filters.value = { ...defaultFilters(), ...changes }
    activePreset.value = preset
  }

  const updateFilters = (changes) => {
    const next = { ...filters.value, ...changes }
    // Roles are named after their position, e.g. "MC - Playmaker".
    if (changes.position && next.role) {
      const stillOffered = next.position.some((position) => next.role.startsWith(`${position} - `))
      if (!stillOffered) next.role = null
    }
    filters.value = next
    activePreset.value = null
  }

  /** Sets a stat's bound; null removes it. */
  const setStat = (key, value) => {
    const next = { ...filters.value, [key]: value }
    if (value === null) delete next[key]
    filters.value = next
    activePreset.value = null
  }

  const clearFilters = () => replaceFilters({})

  const clearStats = () => {
    filters.value = Object.fromEntries(
      Object.entries(filters.value).filter(([key]) => !statForKey(key))
    )
    activePreset.value = null
  }

  /** Opens a saved or shared search. */
  const setFilters = (saved) => {
    const defaults = defaultFilters()
    const restored = {}
    for (const [key, value] of Object.entries(saved || {})) {
      if (!Object.hasOwn(defaults, key) && !statForKey(key)) continue
      const filter = restore(key, value, defaults[key])
      if (filter !== undefined) restored[key] = filter
    }
    replaceFilters(restored)
  }

  const presets = [
    {
      key: 'first-team-ready',
      label: 'First-team ready',
      filters: () => ({ ageRange: { min: 23, max: 30 }, minOverall: 75 }),
    },
    {
      key: 'wonderkids',
      label: 'Wonderkids',
      // Potential is what makes a wonderkid; without a PA in the Dataset, today's rating has to do.
      filters: () => ({
        ageRange: { min: MIN_AGE, max: 21 },
        ...(toValue(paAvailable) ? { minPA: 150 } : { minOverall: 75 }),
      }),
    },
    {
      key: 'prime-players',
      label: 'Prime players',
      filters: () => ({ ageRange: { min: 26, max: 30 }, minOverall: 82 }),
    },
    {
      key: 'ballon-dor',
      label: "Ballon d'Or contenders",
      filters: () => ({
        ageRange: { min: 23, max: 32 },
        minOverall: 88,
        minPas: 15,
        minTec: 16,
        minDri: 15,
        minFin: 15,
      }),
    },
    {
      key: 'affordable-target',
      label: 'Affordable targets',
      filters: () => ({
        transferValueRangeLocal: {
          min: 0,
          max: Math.max(1000000, Math.round((toValue(highestValue) || 100000000) * 0.25)),
          userSet: true,
        },
      }),
    },
    { key: 'free-agents', label: 'Free agents', filters: () => ({ freeAgentsOnly: true }) },
    ...REGIONS.map(({ key, label, countries }) => ({
      key,
      label,
      filters: () => ({ continentNationalities: countries() }),
    })),
  ]
  const applyPreset = (key) => {
    const preset = presets.find((candidate) => candidate.key === key)
    if (preset) replaceFilters(preset.filters(), key)
  }

  return {
    filters,
    activeFilters,
    activeStats,
    activePreset,
    presets,
    updateFilters,
    setStat,
    clearStats,
    clearFilters,
    setFilters,
    applyPreset,
  }
}
