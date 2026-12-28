<template>
    <section>
        <h3 class="detail-heading career-heading">
            Career
            <button v-if="rows.length" type="button" class="detail-link" aria-haspopup="dialog" @click="isDetailShown = true">
                All stats
            </button>
        </h3>
        <div v-if="isImporting" role="status">
            <q-skeleton height="120px" />
            <p class="detail-note">Career history is still importing…</p>
        </div>
        <q-skeleton v-else-if="isLoading" height="120px" />
        <div v-else-if="failed" role="alert">
            Could not load the career history.
            <button type="button" class="detail-link" @click="load">Try again</button>
        </div>
        <p v-else-if="(!seasons || isLeftOut) && importState === 'failed'" class="detail-note">
            The career history didn't finish importing. Import the save again to get it.
        </p>
        <p v-else-if="isLeftOut" class="detail-note">
            Career history was only imported for your team. Import the save again with career
            history for all players to see it.
        </p>
        <p v-else-if="rows.length === 0" class="detail-note">
            {{ seasons ? 'No seasons on record.' : 'This import has no career history. Save imports do.' }}
        </p>
        <!-- The button above is for the keyboard. -->
        <div v-else class="detail-table career-table" title="Show all stats" @click="isDetailShown = true">
            <table>
                <thead>
                    <tr>
                        <th class="text-left">Season</th>
                        <th class="text-left">Club</th>
                        <th>Apps</th>
                        <th>Goals</th>
                        <th>Assists</th>
                        <th class="gt-xs">Minutes</th>
                        <th>Rating</th>
                    </tr>
                </thead>
                <tbody>
                    <tr
                        v-for="(row, index) in rows"
                        :key="index"
                        :class="{ 'detail-table__quiet': row.appearances === 0 }"
                        data-row="season"
                    >
                        <td class="text-left">{{ row.label }}</td>
                        <td class="text-left career-club">{{ row.clubLabel }}</td>
                        <td>{{ appsText(row) }}</td>
                        <td>{{ row.goals }}</td>
                        <td>{{ row.assists }}</td>
                        <td class="gt-xs">{{ row.minutes.toLocaleString('en-GB') }}</td>
                        <td>{{ ratingText(row) }}</td>
                    </tr>
                </tbody>
                <tfoot>
                    <tr data-row="total">
                        <td class="text-left">Total</td>
                        <td class="text-left">{{ plural(career.clubs.length, 'club') }}</td>
                        <td>{{ appsText(career.club) }}</td>
                        <td>{{ career.club.goals }}</td>
                        <td>{{ career.club.assists }}</td>
                        <td class="gt-xs">{{ career.club.minutes.toLocaleString('en-GB') }}</td>
                        <td>{{ ratingText(career.club) }}</td>
                    </tr>
                </tfoot>
            </table>
            <p v-if="career.club.subs" class="detail-note">Appearances as a substitute are in brackets.</p>
            <p v-if="withFriendlies" class="detail-note">
                With friendlies. Import the save again to leave them out.
            </p>
        </div>
        <CareerDetailDialog
            v-if="seasons && hasOpenedDetail"
            :show="isDetailShown"
            :name="name"
            :goalkeeper="goalkeeper"
            :seasons="seasons"
            @close="isDetailShown = false"
        />
    </section>
</template>

<script setup>
import { computed, defineAsyncComponent, shallowRef, watch } from 'vue'
import { fetchCareer } from '../../services/careerHistoryService'
import { useSaveImportStore } from '../../stores/saveImportStore'
import { seasonRows, summariseCareer } from '../../utils/careerHistory'
import { plural } from '../../utils/playerFacts'

const CareerDetailDialog = defineAsyncComponent(() => import('./CareerDetailDialog.vue'))

const props = defineProps({
  datasetId: { type: String, default: null },
  uid: { type: [String, Number], default: null },
  name: { type: String, default: '' },
  goalkeeper: { type: Boolean, default: false },
})

// Set while this browser is importing the dataset: see careerHistory in saveImportStore.js.
const saveImport = useSaveImportStore()
const importState = computed(() => saveImport.careerHistory[props.datasetId])

// null when the dataset has no career history.
const seasons = shallowRef(null)
// The dataset has careers for the managed club's players only, and this is not one.
const isLeftOut = shallowRef(false)
const isLoading = shallowRef(false)
const failed = shallowRef(false)
const isImporting = computed(
  () => importState.value === 'pending' || (importState.value === 'team' && isLeftOut.value)
)
// Internationals are in the dialog.
const rows = computed(() => seasonRows((seasons.value ?? []).filter((s) => !s.international)))
const withFriendlies = computed(() => rows.value.some((row) => row.withFriendlies))
const career = computed(() => summariseCareer(seasons.value ?? []))

const appsText = ({ apps, subs }) => (subs ? `${apps} (${subs})` : apps)
const ratingText = ({ averageRating }) => averageRating?.toFixed(2) ?? '–'

const isDetailShown = shallowRef(false)
// It stays once opened, to animate shut.
const hasOpenedDetail = shallowRef(false)
watch(isDetailShown, () => {
  hasOpenedDetail.value = true
})

let latest = 0
async function load() {
  const request = ++latest
  seasons.value = null
  isLeftOut.value = false
  isDetailShown.value = false
  hasOpenedDetail.value = false
  failed.value = false
  isLoading.value = false
  // Not there yet. The watcher loads it once it is.
  if (importState.value === 'pending') return
  isLoading.value = true
  try {
    const loaded = await fetchCareer(props.datasetId, props.uid)
    if (request !== latest) return
    seasons.value = loaded?.seasons ?? null
    isLeftOut.value = loaded?.teamOnly ?? false
  } catch (error) {
    if (request !== latest) return
    console.error('Error fetching the career history:', error)
    failed.value = true
  } finally {
    if (request === latest) isLoading.value = false
  }
}
watch(() => [props.datasetId, props.uid], load, { immediate: true })
watch(importState, () => {
  // A player of the managed club has theirs before everyone else's land.
  if (!seasons.value || isLeftOut.value) load()
})
</script>

<style lang="scss" scoped>
.career-heading {
    display: flex;
    align-items: baseline;
    justify-content: space-between;

    .detail-link {
        font-size: 0.8125rem;
    }
}

.career-table {
    cursor: pointer;

    tbody tr:hover {
        background: var(--accent-soft);
    }
}

.career-club {
    max-width: 260px;
    overflow: hidden;
    text-overflow: ellipsis;
}
</style>
