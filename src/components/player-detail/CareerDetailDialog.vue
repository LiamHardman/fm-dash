<template>
    <q-dialog :model-value="show" transition-show="scale" transition-hide="scale" :maximized="$q.screen.width <= 860" @hide="$emit('close')">
        <q-card class="career-detail" :aria-label="`Career of ${name}`">
            <header class="career-detail__bar">
                <h2 class="career-detail__title">{{ name }} <small>Career</small></h2>
                <q-btn v-close-popup flat round dense icon="close" aria-label="Close" />
            </header>
            <div class="career-detail__controls">
                <SegmentedControl v-if="matchesOptions.length > 1" v-model="matches" :options="matchesOptions" label="Matches" />
                <SegmentedControl
                    v-if="categories.length > 1"
                    :model-value="category.value"
                    :options="categories"
                    label="Stats"
                    @update:model-value="categoryShown = $event"
                />
                <SegmentedControl v-model="mode" :options="MODES" label="Show as" />
            </div>
            <div class="career-detail__body detail-table">
                <table>
                    <thead>
                        <tr>
                            <th scope="col" class="text-left career-detail__season">Season</th>
                            <th v-if="!isInternational" scope="col" class="text-left">Club</th>
                            <th v-for="stat in category.stats" :key="stat.key" scope="col">{{ stat.name }}</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr
                            v-for="(row, index) in rows"
                            :key="index"
                            :class="{ 'detail-table__quiet': row.appearances === 0 }"
                            data-row="season-detail"
                        >
                            <th scope="row" class="text-left career-detail__season">{{ row.label }}</th>
                            <td v-if="!isInternational" class="text-left career-detail__club">{{ row.clubLabel }}</td>
                            <td v-for="(text, i) in row.texts" :key="i">{{ text }}</td>
                        </tr>
                    </tbody>
                    <tfoot>
                        <tr data-row="all-time">
                            <th scope="row" class="text-left career-detail__season">All time</th>
                            <td v-if="!isInternational" class="text-left">{{ clubsText }}</td>
                            <td v-for="(text, i) in allTime" :key="i">{{ text }}</td>
                        </tr>
                    </tfoot>
                </table>
            </div>
            <footer class="career-detail__notes">
                <p v-for="note in notes" :key="note" class="detail-note">{{ note }}</p>
            </footer>
        </q-card>
    </q-dialog>
</template>

<script setup>
import { useQuasar } from 'quasar'
import { computed, ref } from 'vue'
import SegmentedControl from '../../pages/performance/components/SegmentedControl.vue'
import { seasonRows, summariseCareer } from '../../utils/careerHistory'
import { careerCategories, careerStatText, sumSeasons } from '../../utils/careerStats'
import { plural } from '../../utils/playerFacts'

const props = defineProps({
  show: { type: Boolean, default: false },
  name: { type: String, default: '' },
  goalkeeper: { type: Boolean, default: false },
  // What fetchCareerHistory gives.
  seasons: { type: Array, required: true },
})
defineEmits(['close'])
const $q = useQuasar()

const MODES = [
  { value: 'total', label: 'Totals' },
  { value: 'per90', label: 'Per 90' },
]
const mode = ref('total')
const matches = ref('club')
const categoryShown = ref('general')

const matchesOptions = computed(() => [
  { value: 'club', label: 'Club' },
  ...(props.seasons.some((season) => season.international)
    ? [{ value: 'international', label: 'International' }]
    : []),
])
const isInternational = computed(
  () => matches.value === 'international' && matchesOptions.value.length > 1
)
const seasonsShown = computed(() =>
  props.seasons.filter((season) => Boolean(season.international) === isInternational.value)
)
const categories = computed(() => careerCategories(props.seasons, props.goalkeeper))
const category = computed(
  () => categories.value.find(({ value }) => value === categoryShown.value) ?? categories.value[0]
)

const textsOf = (seasons) => {
  const sum = sumSeasons(seasons)
  return category.value.stats.map((stat) => careerStatText(stat, sum, mode.value === 'per90'))
}
const rows = computed(() =>
  seasonRows(seasonsShown.value).map((row) => ({ ...row, texts: textsOf([row]) }))
)
const allTime = computed(() => textsOf(seasonsShown.value))
const clubsText = computed(() => plural(summariseCareer(props.seasons).clubs.length, 'club'))

const notes = computed(() => {
  const lines = []
  if (props.seasons.some((season) => season.withFriendlies))
    lines.push(
      'This save was imported before friendlies were left out and detailed stats were kept. Import it again to get both.'
    )
  else if (isInternational.value) lines.push('Internationals include friendlies between nations.')
  else lines.push('League, cup and continental matches. Friendlies are left out.')
  if (
    allTime.value.includes('–') ||
    rows.value.some(({ appearances, texts }) => appearances && texts.includes('–'))
  )
    lines.push(
      'A dash means that the save lacks the stat for that season, or has under 90 minutes to work it out from. All-time figures count what the save has.'
    )
  return lines
})
</script>

<style lang="scss" scoped>
.q-card.career-detail {
    display: flex;
    flex-direction: column;
    width: min(1320px, 94vw);
    max-width: none;
    max-height: min(860px, 92vh);
    border-radius: var(--radius-lg);
    background: var(--surface-card);
    box-shadow: var(--shadow-3);
    color: var(--text-primary);
    font-variant-numeric: tabular-nums;

    @media (max-width: 860px) {
        width: 100%;
        max-height: none;
        border-radius: 0;
    }
}

.career-detail {
    &__bar {
        display: flex;
        align-items: center;
        justify-content: space-between;
        padding: 14px 20px 8px;
    }

    &__title {
        margin: 0;
        font-size: 1.25rem;
        font-weight: 650;
        line-height: 1.3;
        letter-spacing: normal;

        small {
            margin-left: 6px;
            color: var(--text-secondary);
            font-size: 0.875rem;
            font-weight: 400;
        }
    }

    &__controls {
        display: flex;
        flex-wrap: wrap;
        gap: 8px 14px;
        padding: 0 20px 12px;
    }

    &__body {
        flex: 1;
        min-height: 0;
        margin: 0 20px;
        overflow: auto;
        overscroll-behavior: contain;

        // The headings, the seasons and the all-time row stay in view.
        thead th {
            position: sticky;
            top: 0;
            z-index: 1;
            background: var(--surface-card);
        }

        tfoot :is(td, th) {
            position: sticky;
            bottom: 0;
            border: 0;
            background: var(--surface-card);
            box-shadow: inset 0 1px 0 var(--surface-border-strong);
            color: var(--text-primary);
            font-size: inherit;
            font-weight: 700;
        }
    }

    // After the rules for headings, which are as specific.
    &__body &__season {
        position: sticky;
        left: 0;
        z-index: 1;
        background: var(--surface-card);
    }

    &__body tbody &__season {
        color: inherit;
        font-size: inherit;
    }

    &__body :is(thead, tfoot) &__season {
        z-index: 2;
    }

    &__club {
        max-width: 260px;
        overflow: hidden;
        text-overflow: ellipsis;
    }

    &__notes {
        padding: 6px 20px 12px;

        p {
            margin: 4px 0;
        }
    }
}
</style>
