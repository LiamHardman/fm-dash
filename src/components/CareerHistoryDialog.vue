<template>
    <q-dialog
        :model-value="modelValue"
        :maximized="$q.screen.lt.sm"
        @update:model-value="(value) => emit('update:modelValue', value)"
    >
        <q-card class="career-history-dialog">
            <q-card-section class="row items-center no-wrap career-history-title">
                <div class="text-h6 ellipsis">
                    <q-icon name="history" class="q-mr-sm" />
                    {{ playerName ? `${playerName}: career` : 'Career' }}
                </div>
                <q-space />
                <q-btn v-close-popup flat round dense icon="close" aria-label="Close" />
            </q-card-section>

            <q-card-section class="q-pt-none career-history-body">
                <q-markup-table flat dense separator="horizontal" class="career-history-table">
                    <thead>
                        <tr>
                            <th class="text-left">Season</th>
                            <th class="text-left">Club</th>
                            <th class="text-right">Apps</th>
                            <th class="text-right">Gls</th>
                            <th class="text-right">Ast</th>
                            <th class="text-right gt-xs">Mins</th>
                            <th class="text-right">Av Rat</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr
                            v-for="(row, i) in rows"
                            :key="`${row.label}-${row.clubLabel}-${i}`"
                            :class="{
                                'career-row-empty': row.appearances === 0,
                                'career-row-current': row.current,
                                'career-row-unattributed': row.unattributed,
                            }"
                            data-row="season"
                        >
                            <td class="text-left">{{ row.label }}</td>
                            <td class="text-left career-club-cell">{{ row.clubLabel }}</td>
                            <td class="text-right">
                                {{ row.apps }}<span v-if="row.subs" class="career-subs"> ({{ row.subs }})</span>
                            </td>
                            <td class="text-right">{{ row.goals }}</td>
                            <td class="text-right">{{ row.assists }}</td>
                            <td class="text-right gt-xs">{{ row.minutes.toLocaleString() }}</td>
                            <td class="text-right">{{ formatRating(row.averageRating) }}</td>
                        </tr>
                    </tbody>
                    <tfoot>
                        <tr class="career-total-row" data-row="total">
                            <td class="text-left" colspan="2">Club career</td>
                            <td class="text-right">
                                {{ total.apps }}<span v-if="total.subs" class="career-subs"> ({{ total.subs }})</span>
                            </td>
                            <td class="text-right">{{ total.goals }}</td>
                            <td class="text-right">{{ total.assists }}</td>
                            <td class="text-right gt-xs">{{ total.minutes.toLocaleString() }}</td>
                            <td class="text-right">{{ formatRating(total.averageRating) }}</td>
                        </tr>
                    </tfoot>
                </q-markup-table>
                <div class="career-history-note">
                    Seasons are labelled by the year they start. Apps are starts, with substitute
                    appearances in brackets.
                </div>
            </q-card-section>
        </q-card>
    </q-dialog>
</template>

<script setup>
import { useQuasar } from 'quasar'
import { computed } from 'vue'
import { seasonRows, summariseCareer } from '../utils/careerHistory.js'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  seasons: { type: Array, default: () => [] },
  playerName: { type: String, default: '' },
})
// biome-ignore lint/correctness/noUnusedVariables: used in template
const emit = defineEmits(['update:modelValue'])

// biome-ignore lint/correctness/noUnusedVariables: used in template
const $q = useQuasar()
// biome-ignore lint/correctness/noUnusedVariables: used in template
const rows = computed(() => seasonRows(props.seasons))
// biome-ignore lint/correctness/noUnusedVariables: used in template
const total = computed(() => summariseCareer(props.seasons).club)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const formatRating = (rating) => (rating === null ? '-' : rating.toFixed(2))
</script>

<style scoped lang="scss">
.career-history-dialog {
    width: 760px;
    max-width: 95vw;
}

.career-history-body {
    max-height: 70vh;
    overflow-y: auto;
}

.career-history-table {
    background: transparent;

    thead th {
        position: sticky;
        top: 0;
        z-index: 1;
        background: var(--surface-card);
    }
}

.career-club-cell {
    max-width: 260px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.career-subs {
    opacity: 0.7;
}

.career-row-empty td {
    opacity: 0.55;
}

.career-row-current td:first-child {
    font-weight: 600;
}

.career-total-row td {
    font-weight: 700;
    border-top: 2px solid var(--surface-border);
}

.career-history-note {
    margin-top: 8px;
    font-size: 0.8rem;
    opacity: 0.7;
}
</style>
