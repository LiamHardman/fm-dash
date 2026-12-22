<template>
    <div v-if="status === 'confirmed'" class="logo-check">
        <div class="logo-check__row">
            <q-icon name="check_circle" color="positive" size="16px" />
            Logo confirmed for {{ club }}
        </div>
    </div>

    <div v-else-if="status === 'choosing'" class="logo-check">
        <div class="logo-check__row">
            <q-icon name="cancel" color="negative" size="14px" />
            Logo rejected.
        </div>
        <template v-if="alternatives.length > 0">
            Is it one of these?
            <ClubLogoOption
                v-for="team in alternatives"
                :key="team.id"
                :team="team"
                :disable="isSubmitting"
                @select="confirm(team.id)"
            />
        </template>

        Search by team name:
        <div class="logo-check__row">
            <q-input
                v-model="searchText"
                dense
                outlined
                placeholder="e.g. Lille"
                class="logo-check__search"
                @keyup.enter="search"
            />
            <q-btn flat dense round size="sm" icon="search" aria-label="Search" :loading="isSearching" @click="search" />
        </div>
        <ClubLogoOption
            v-for="team in searchResults"
            :key="team.id"
            :team="team"
            :disable="isSubmitting"
            @select="confirm(team.id)"
        />
        <q-btn flat dense size="xs" label="Skip" color="grey" @click="status = null" />
    </div>

    <div v-else-if="resolution?.teamId" class="logo-check">
        <div class="logo-check__row">
            Correct logo for {{ club }}?
            <q-btn
                flat dense round size="sm" icon="check" color="positive"
                aria-label="Yes, this logo is correct"
                :disable="isSubmitting"
                @click="confirm(resolution.teamId)"
            >
                <q-tooltip>Yes, this logo is correct</q-tooltip>
            </q-btn>
            <q-btn
                flat dense round size="sm" icon="close" color="negative"
                aria-label="No, this logo is wrong"
                :disable="isSubmitting"
                @click="reject"
            >
                <q-tooltip>No, this logo is wrong</q-tooltip>
            </q-btn>
        </div>
    </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useTeamLogosBackend } from '../../composables/useTeamLogosBackend'
import ClubLogoOption from './ClubLogoOption.vue'

const props = defineProps({
  club: { type: String, required: true },
})
// The club has another logo now.
const emit = defineEmits(['change'])

const MAX_RESULTS = 6

const { getClubLogoResolution, getTeamMatches, submitLogoOverride } = useTeamLogosBackend()

// What the server matched the club with.
const resolution = ref(null)
// null: not checked yet, 'choosing': rejected, now looking for the right one, or 'confirmed'.
const status = ref(null)
const isSubmitting = ref(false)
const searchText = ref('')
const searchResults = ref([])
const isSearching = ref(false)

const alternatives = computed(() =>
  (resolution.value?.alternatives ?? []).filter(
    ({ id, logoAvailable }) => logoAvailable && id !== resolution.value.teamId
  )
)

watch(
  () => props.club,
  async (club) => {
    resolution.value = null
    status.value = null
    searchText.value = ''
    searchResults.value = []
    const found = await getClubLogoResolution(club)
    if (club !== props.club) return
    resolution.value = found
    if (found?.reason === 'user override') status.value = 'confirmed'
  },
  { immediate: true }
)

async function submit(teamId, nextStatus) {
  const { club } = props
  isSubmitting.value = true
  try {
    await submitLogoOverride(club, teamId)
    if (club !== props.club) return
    status.value = nextStatus
    emit('change')
  } catch (error) {
    console.error('Error saving the club logo:', error)
  } finally {
    isSubmitting.value = false
  }
}

const confirm = (teamId) => submit(teamId, 'confirmed')
const reject = () => submit('', 'choosing')

async function search() {
  if (!searchText.value.trim()) return
  isSearching.value = true
  const matches = await getTeamMatches(searchText.value)
  searchResults.value = matches.slice(0, MAX_RESULTS).map(({ id, name }) => ({
    id,
    name,
    logoUrl: `/api/logos?size=32&teamId=${encodeURIComponent(id)}`,
  }))
  isSearching.value = false
}
</script>

<style lang="scss" scoped>
.logo-check {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    margin-top: 4px;
    font-size: 0.7rem;
    opacity: 0.75;

    &:hover {
        opacity: 1;
    }

    &__row {
        display: flex;
        align-items: center;
        gap: 4px;
    }

    &__search {
        width: 140px;
        font-size: 0.75rem;
    }
}
</style>
