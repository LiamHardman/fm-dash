<template>
    <section>
        <h3 class="detail-heading">Others rated {{ minScore }}+ as {{ roleText }}</h3>
        <p v-if="!isDatasetLoaded" class="detail-note">
            Open this dataset in the player list to see who else could do the job.
        </p>
        <p v-else-if="similar.length === 0" class="detail-note">
            Nobody else with a transfer value rates that highly in this role at this age.
        </p>
        <template v-else>
            <p class="detail-note">{{ rules }}</p>
            <div class="detail-table">
                <table>
                    <thead>
                        <tr>
                            <th class="text-left">Player</th>
                            <th>Age</th>
                            <th>Rating</th>
                            <th>Value</th>
                            <th>Weekly wage</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="{ player: other, score } in similar" :key="uidOf(other)">
                            <td class="text-left">
                                <button type="button" class="detail-link" @click="$emit('open', other)">{{ other.name }}</button>
                                <small>{{ other.club }}</small>
                            </td>
                            <td>{{ other.age }}</td>
                            <td>{{ score }}</td>
                            <td>{{ valueText(other, currency) }}</td>
                            <td>{{ wageText(other, currency) }}</td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </template>
    </section>
</template>

<script setup>
import { computed } from 'vue'
import { usePlayerStore } from '../../stores/playerStore'
import { getStat } from '../../utils/performanceStats'
import { uidOf, valueText, wageText } from '../../utils/playerFacts'
import { parseRole, roleScore } from '../../utils/playerRoles'

const props = defineProps({
  // What usePlayerDetails gives.
  details: { type: Object, required: true },
  datasetId: { type: String, default: null },
  currency: { type: String, required: true },
})
defineEmits(['open'])

const SHOWN = 8
const SCORE_MARGIN = 3
const YEARS_OLDER = 2

const playerStore = usePlayerStore()
const isDatasetLoaded = computed(() => playerStore.currentDatasetId === props.datasetId)

const roleText = computed(() => {
  const { name, duty } = parseRole(props.details.listedRole)
  return duty ? `${name}, ${duty.toLowerCase()}` : name
})
const minScore = computed(
  () => (roleScore(props.details.player, props.details.listedRole) ?? 0) - SCORE_MARGIN
)
const rules = computed(() => {
  const { minMinutes } = props.details
  const minutes = minMinutes ? `, ${minMinutes}+ minutes this season` : ''
  return `Cheapest first, no more than two years older${minutes}.`
})

const similar = computed(() => {
  const { player, listedRole: role, minMinutes, managedClub } = props.details
  if (!isDatasetLoaded.value || !role) return []
  const uid = String(uidOf(player))
  const maxAge = Number(player.age) + YEARS_OLDER
  const found = []
  for (const other of playerStore.allPlayers) {
    if (!(other.transferValueAmount > 0) || Number(other.age) > maxAge) continue
    if (other.club === managedClub?.club || String(uidOf(other)) === uid) continue
    const score = roleScore(other, role)
    if (score === null || score < minScore.value) continue
    if ((getStat(other, 'Mins') ?? minMinutes) < minMinutes) continue
    found.push({ player: other, score })
  }
  return found
    .sort(
      (a, b) => a.player.transferValueAmount - b.player.transferValueAmount || b.score - a.score
    )
    .slice(0, SHOWN)
})
</script>
