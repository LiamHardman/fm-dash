<template>
  <div class="league-table">
    <q-btn-toggle
      v-model="venue"
      :options="VENUES"
      unelevated
      dense
      no-caps
      padding="4px 12px"
      toggle-color="primary"
      class="q-mb-md"
    />
    <section v-for="table in tables" :key="table.key" class="league-table__section">
      <h3 v-if="table.title" class="league-table__title">{{ table.title }}</h3>
      <div class="league-table__scroll">
        <table>
          <thead>
            <tr>
              <th scope="col" abbr="Position">#</th>
              <th scope="col" class="league-table__club">Club</th>
              <th v-for="column in COLUMNS" :key="column.label" scope="col" :abbr="column.name">
                <span :title="column.name">{{ column.label }}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, i) in table.rows" :key="i">
              <td>{{ i + 1 }}</td>
              <th scope="row" class="league-table__club">
                <span v-if="row.reserves">{{ row.club }} (reserves)</span>
                <button v-else type="button" @click="$emit('select-team', { name: row.club })">
                  {{ row.club }}
                </button>
              </th>
              <td v-for="column in COLUMNS" :key="column.label" :class="column.class">
                {{ column.value(row.record) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'

// One league of GET /api/league-tables/{datasetId}.
const props = defineProps({ league: { type: Object, required: true } })
defineEmits(['select-team'])

const VENUES = [
  { label: 'Overall', value: 'all' },
  { label: 'Home', value: 'home' },
  { label: 'Away', value: 'away' },
]
const signed = (n) => (n > 0 ? `+${n}` : String(n))
// A record is [played, won, drawn, lost, goals for, goals against, points].
const COLUMNS = [
  { label: 'P', name: 'Played', value: (r) => r[0] },
  { label: 'W', name: 'Won', value: (r) => r[1] },
  { label: 'D', name: 'Drawn', value: (r) => r[2] },
  { label: 'L', name: 'Lost', value: (r) => r[3] },
  { label: 'GF', name: 'Goals for', value: (r) => r[4] },
  { label: 'GA', name: 'Goals against', value: (r) => r[5] },
  { label: 'GD', name: 'Goal difference', value: (r) => signed(r[4] - r[5]) },
  { label: 'Pts', name: 'Points', value: (r) => r[6], class: 'league-table__points' },
]

const venue = ref('all')

// The game's own order is for the overall table; the others are by points, then goals.
const byPoints = (a, b) =>
  b.record[6] - a.record[6] ||
  b.record[4] - b.record[5] - (a.record[4] - a.record[5]) ||
  b.record[4] - a.record[4]

function titleOf(phase, group, phases) {
  const parts = []
  if (phases.length > 1) parts.push(phase === 0 ? 'Before the split' : 'After the split')
  if (phases[phase].length > 1) parts.push(`Group ${group + 1}`)
  return parts.join(' – ')
}

// The latest phase comes first: it is the one being played.
const tables = computed(() => {
  const { phases } = props.league
  return phases
    .flatMap((groups, phase) =>
      groups.map((rows, group) => {
        const shown = rows.map((row) => ({ ...row, record: row[venue.value] }))
        if (venue.value !== 'all') shown.sort(byPoints)
        return {
          key: `${phase}-${group}`,
          phase,
          title: titleOf(phase, group, phases),
          rows: shown,
        }
      })
    )
    .sort((a, b) => b.phase - a.phase)
})
</script>

<style lang="scss" scoped>
.league-table__section + .league-table__section {
  margin-top: var(--section-gap);
}

.league-table__title {
  margin: 0 0 0.5rem;
  font-size: 1rem;
  font-weight: 700;
  line-height: 1.4;
}

.league-table__scroll {
  overflow-x: auto;
}

table {
  width: 100%;
  border-collapse: collapse;
  font-variant-numeric: tabular-nums;
}

th,
td {
  padding: 0.4rem 0.6rem;
  text-align: right;
  white-space: nowrap;
}

thead th {
  color: var(--text-secondary);
  font-size: 0.8rem;
}

tbody tr {
  border-top: 1px solid var(--surface-border);
}

.league-table__club {
  width: 100%;
  text-align: left;
  font-weight: 600;

  button {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;

    &:hover {
      text-decoration: underline;
    }
  }
}

.league-table__points {
  font-weight: 700;
}
</style>
