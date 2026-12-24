<template>
    <section>
        <h3 class="detail-heading">Career</h3>
        <q-skeleton v-if="isLoading" height="120px" />
        <div v-else-if="failed" role="alert">
            Could not load the career history.
            <button type="button" class="detail-link" @click="load">Try again</button>
        </div>
        <p v-else-if="rows.length === 0" class="detail-note">
            {{ seasons ? 'No seasons on record.' : 'This import has no career history. Save imports do.' }}
        </p>
        <div v-else class="detail-table">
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
        </div>
    </section>
</template>

<script setup>
import { computed, shallowRef, watch } from 'vue'
import { fetchCareerHistory } from '../../services/careerHistoryService'
import { seasonRows, summariseCareer } from '../../utils/careerHistory'
import { plural } from '../../utils/playerFacts'

const props = defineProps({
  datasetId: { type: String, default: null },
  uid: { type: [String, Number], default: null },
})

// null when the dataset has no career history.
const seasons = shallowRef(null)
const isLoading = shallowRef(false)
const failed = shallowRef(false)
const rows = computed(() => seasonRows(seasons.value ?? []))
const career = computed(() => summariseCareer(seasons.value ?? []))

const appsText = ({ apps, subs }) => (subs ? `${apps} (${subs})` : apps)
const ratingText = ({ averageRating }) => averageRating?.toFixed(2) ?? '–'

let latest = 0
async function load() {
  const request = ++latest
  seasons.value = null
  failed.value = false
  isLoading.value = true
  try {
    const loaded = await fetchCareerHistory(props.datasetId, props.uid)
    if (request === latest) seasons.value = loaded
  } catch (error) {
    if (request !== latest) return
    console.error('Error fetching the career history:', error)
    failed.value = true
  } finally {
    if (request === latest) isLoading.value = false
  }
}
watch(() => [props.datasetId, props.uid], load, { immediate: true })
</script>

<style lang="scss" scoped>
.career-club {
    max-width: 260px;
    overflow: hidden;
    text-overflow: ellipsis;
}
</style>
