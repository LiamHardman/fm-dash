<template>
    <section>
        <h3 class="detail-heading">Others rated {{ minScore }}+ as {{ roleText }}</h3>
        <p v-if="found.error.value" class="detail-note">
            The players could not be loaded.
            <button type="button" class="detail-link" @click="found.load()">Try again</button>
        </p>
        <p v-else-if="!found.value.value" class="detail-note">Looking for players…</p>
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
import { computed, watch } from 'vue'
import { useLatest } from '../../composables/useLatest'
import { fetchSimilarPlayers } from '../../services/datasetPlayers'
import { uidOf, valueText, wageText } from '../../utils/playerFacts'
import { parseRole, roleScore } from '../../utils/playerRoles'

const props = defineProps({
  // What usePlayerDetails gives.
  details: { type: Object, required: true },
  datasetId: { type: String, default: null },
  currency: { type: String, required: true },
})
defineEmits(['open'])

const SCORE_MARGIN = 3
const YEARS_OLDER = 2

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

const found = useLatest(() => {
  const { player, listedRole: role, minMinutes, managedClub } = props.details
  return fetchSimilarPlayers(props.datasetId, {
    role,
    minScore: minScore.value,
    maxAge: Number(player.age) + YEARS_OLDER,
    minMinutes,
    club: managedClub?.club,
    uid: uidOf(player),
  })
})
watch(
  () => {
    const { player, listedRole, minMinutes, managedClub } = props.details
    if (!props.datasetId || !listedRole) return ''
    const uid = uidOf(player)
    const asked = [uid, player.age, listedRole, minScore.value, minMinutes, managedClub?.club]
    return JSON.stringify([props.datasetId, ...asked])
  },
  (asked) => (asked ? found.load() : found.clear()),
  { immediate: true }
)
const similar = computed(() =>
  (found.value.value ?? []).map((player) => ({
    player,
    score: roleScore(player, props.details.listedRole),
  }))
)
</script>
