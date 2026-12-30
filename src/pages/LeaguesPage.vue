<template>
    <q-page class="leagues-page">
        <div class="page-container">
            <PageHeader
                title="Leagues"
                subtitle="Dive deep into leagues and competitions. Compare performance across different tournaments and discover emerging talents."
                icon="sports"
            >
                <template #actions>
                    <q-btn
                        v-if="!pageLoadingError && currentDatasetId"
                        unelevated
                        icon-right="share"
                        label="Share Dataset"
                        color="primary"
                        @click="shareDataset"
                        class="share-btn-modern"
                    >
                        <q-tooltip>Copy shareable link to clipboard</q-tooltip>
                    </q-btn>
                </template>
            </PageHeader>

            <EmptyState
                v-if="pageLoadingError"
                icon="error"
                title="Couldn't load leagues"
                :description="pageLoadingError"
            >
                <template #actions>
                    <q-btn unelevated color="primary" label="Import a save" @click="router.push('/save-import')" />
                </template>
            </EmptyState>

            <SectionCard v-if="!pageLoadingError" title="League Selection" icon="search" class="q-mb-md">
                <p class="card-subtitle">Choose a league to analyze teams and player distributions</p>
                <q-select
                    v-model="selectedLeagueName"
                    :options="leagueOptions"
                    label="Search and Select League"
                    outlined
                    dense
                    use-input
                    hide-selected
                    fill-input
                    input-debounce="300"
                    @filter="filterLeagueOptions"
                    @update:model-value="loadLeagueTeams"
                    :label-color="
                        quasarInstance.dark.isActive ? 'grey-4' : ''
                    "
                    :popup-content-class="
                        quasarInstance.dark.isActive
                            ? 'bg-grey-8 text-white'
                            : 'bg-white text-dark'
                    "
                    clearable
                    @clear="clearLeagueSelection"
                    :disable="pageLoading || allLeaguesData.length === 0"
                >
                    <template v-slot:no-option>
                        <q-item>
                            <q-item-section class="text-grey">
                                No leagues found.
                            </q-item-section>
                        </q-item>
                    </template>
                </q-select>
            </SectionCard>

            <div v-if="pageLoading" class="loading-state">
                <q-spinner-dots color="primary" size="3em" />
                <div class="loading-text">Loading leagues data from server...</div>
            </div>
            <div v-else-if="loadingLeague" class="loading-state">
                <q-spinner-dots color="primary" size="2em" />
                <div class="loading-text">Loading league teams...</div>
            </div>

            <div v-if="!pageLoading && !pageLoadingError">
                <!-- Leagues Overview Card -->
                <SectionCard
                    v-if="!selectedLeagueName && !loadingLeague && allLeaguesData.length > 0"
                    title="Leagues Overview"
                    icon="emoji_events"
                    class="q-mb-md"
                >
                        <div class="leagues-list">
                            <div
                                v-for="league in displayedLeagues"
                                :key="league.name"
                                class="league-row"
                                @click="selectLeague(league)"
                            >
                                <div class="league-info">
                                    <div class="league-name">{{ league.name }}{{ league.country ? ` (${league.country})` : '' }}</div>
                                    <div class="team-count">{{ league.teamCount }} teams</div>
                                    <div class="player-count">{{ league.playerCount }} players</div>
                                </div>
                                <div class="league-overall">
                                    <div class="star-rating-large">
                                        <span
                                            v-for="star in 5"
                                            :key="star"
                                            class="star-large"
                                            :class="getStarClass(league.bestOverall, star)"
                                        >
                                            ★
                                        </span>
                                    </div>
                                </div>
                            </div>
                        </div>
                        
                        <!-- Show More Button -->
                        <div v-if="!showAllLeagues && allLeaguesData.length > INITIAL_LEAGUES_LIMIT" class="text-center q-mt-md">
                            <q-btn
                                flat
                                color="primary"
                                @click="showAllLeagues = true"
                                class="show-more-btn"
                            >
                                Show All Leagues
                                <q-icon name="expand_more" class="q-ml-sm" />
                            </q-btn>
                        </div>
                </SectionCard>

                <!-- Selected League Teams -->
                <div v-if="selectedLeagueName && !loadingLeague && leagueTeams.length > 0">
                    <SectionCard
                        v-if="selectedLeagueTable"
                        :title="`${selectedLeagueName} - Table`"
                        icon="format_list_numbered"
                        class="q-mb-md"
                    >
                        <LeagueTable
                            :league="selectedLeagueTable"
                            @select-team="handleTeamSelected"
                        />
                    </SectionCard>

                    <section
                        class="tots-lineup q-mb-md"
                        :class="quasarInstance.dark.isActive ? 'tots-lineup--dark' : 'tots-lineup--light'"
                    >
                        <div class="tots-lineup__header">
                            <div>
                                <div class="tots-lineup__kicker">Team of the Season</div>
                                <h2>{{ selectedLeagueName }} XI</h2>
                                <LineupImagesButton
                                    class="q-mt-sm"
                                    :players="teamOfSeasonPlayers"
                                    :dataset-id="currentDatasetId"
                                    :title="`the ${selectedLeagueName} XI`"
                                />
                            </div>
                            <p>Top rated first-team players by position group, minimum 5 appearances.</p>
                        </div>

                        <div v-if="teamOfSeasonLineup.hasPlayers" class="tots-lineup__pitch">
                            <div
                                v-for="row in teamOfSeasonLineup.rows"
                                :key="row.group"
                                class="tots-lineup__row"
                                :class="`tots-lineup__row--${row.group.toLowerCase()}`"
                            >
                                <div
                                    v-for="slot in row.slots"
                                    :key="`${row.group}-${slot.index}`"
                                    class="tots-card-slot"
                                    :class="{ 'tots-card-slot--empty': !slot.player }"
                                >
                                    <PlayerCards interactive
                                        v-if="slot.player"
                                        :player="slot.player"
                                        :currency-symbol="detectedCurrencySymbol"
                                        :dataset-id="currentDatasetId"
                                        edition="tots"
                                        :position-override="slot.player.totsDisplayPosition"
                                        @click="openPlayerDetail(slot.player)"
                                    />
                                    <template v-else>
                                        <span>{{ row.group }}</span>
                                    </template>
                                </div>
                            </div>
                        </div>
                        <div v-else class="tots-lineup__empty">
                            <div>No eligible players found for this league.</div>
                            <div class="tots-lineup__empty-details">
                                {{ teamOfSeasonLineup.totalPlayers }} players,
                                {{ teamOfSeasonLineup.playersWithRating }} with rating,
                                {{ teamOfSeasonLineup.playersWithFiveApps }} with 5+ appearances.
                            </div>
                        </div>
                    </section>

                    <SectionCard
                        :title="`${selectedLeagueName} - Teams (${leagueTeams.length})`"
                        icon="groups"
                        class="q-mb-md"
                    >
                            <div class="teams-list">
                                <div
                                    v-for="team in leagueTeams"
                                    :key="team.name"
                                    class="team-row"
                                    @click="handleTeamSelected(team)"
                                >
                                    <div class="team-info">
                                        <div class="team-name">{{ team.name }}</div>
                                        <div class="team-player-count">{{ team.playerCount }} players</div>
                                    </div>
                                    <div class="team-overall">
                                        <div class="star-rating-large">
                                            <span
                                                v-for="star in 5"
                                                :key="star"
                                                class="star-large"
                                                :class="getStarClass(team.bestOverall, star)"
                                            >
                                                ★
                                            </span>
                                        </div>
                                    </div>
                                </div>
                            </div>
                    </SectionCard>
                </div>

                <EmptyState
                    v-else-if="
                        !pageLoading &&
                        !loadingLeague &&
                        allLeaguesData.length > 0 &&
                        !selectedLeagueName
                    "
                    icon="info"
                    title="Select a league"
                    description="Select a league to view its teams and their ratings."
                />
                <EmptyState
                    v-else-if="
                        !pageLoading &&
                        !loadingLeague &&
                        allLeaguesData.length === 0 &&
                        !pageLoadingError
                    "
                    icon="warning"
                    title="No league data available"
                    description="Please upload a player file with Division information on the main page first."
                >
                    <template #actions>
                        <q-btn unelevated color="primary" label="Import a save" @click="router.push('/save-import')" />
                    </template>
                </EmptyState>
            </div>
        </div>
        <PlayerDetailDialog
            :player="playerForDetailView"
            :show="showPlayerDetailDialog"
            @close="showPlayerDetailDialog = false"
            :currency-symbol="detectedCurrencySymbol"
        />
    </q-page>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import LeagueTable from '../components/LeagueTable.vue'
import LineupImagesButton from '../components/LineupImagesButton.vue'
import EmptyState from '../components/layout/EmptyState.vue'
import PageHeader from '../components/layout/PageHeader.vue'
import SectionCard from '../components/layout/SectionCard.vue'
import PlayerCards from '../components/PlayerCards.vue'
import { useShareLink } from '../composables/useShareLink'
import { usePlayerStore } from '../stores/playerStore'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '../utils/lazyDialog'
import { getStarFill } from '../utils/starRating'
import { buildTeamOfTheSeason } from '../utils/teamOfTheSeason'

export default {
  name: 'LeaguesPage',
  components: {
    PageHeader,
    SectionCard,
    EmptyState,
    LeagueTable,
    LineupImagesButton,
    PlayerDetailDialog,
    PlayerCards,
  },
  setup() {
    const quasarInstance = useQuasar()
    const router = useRouter()
    const route = useRoute()
    const playerStore = usePlayerStore()

    const selectedLeagueName = ref(null)
    const leagueByDisplayName = ref(new Map())
    const selectedLeagueRaw = computed(
      () => leagueByDisplayName.value.get(selectedLeagueName.value) || null
    )
    const leagueOptions = ref([])
    const allLeagueNamesCache = ref([])
    const allLeaguesData = ref([])
    const leagueTeams = ref([])
    const loadingLeague = ref(false)
    const pageLoading = ref(true)
    const pageLoadingError = ref('')

    // Pagination for leagues
    const showAllLeagues = ref(false)
    const INITIAL_LEAGUES_LIMIT = 30

    // Computed properties from store
    const detectedCurrencySymbol = computed(() => playerStore.detectedCurrencySymbol)
    const currentDatasetId = computed(() => playerStore.currentDatasetId)

    // Limited leagues for initial rendering
    const displayedLeagues = computed(() => {
      if (!allLeaguesData.value || allLeaguesData.value.length === 0) return []

      if (!showAllLeagues.value && allLeaguesData.value.length > INITIAL_LEAGUES_LIMIT) {
        return allLeaguesData.value.slice(0, INITIAL_LEAGUES_LIMIT)
      }

      return allLeaguesData.value
    })

    const playerForDetailView = ref(null)
    const showPlayerDetailDialog = ref(false)

    const teamOfSeasonLineup = computed(() =>
      buildTeamOfTheSeason(
        leagueTeams.value,
        selectedLeagueRaw.value?.name || selectedLeagueName.value
      )
    )

    const teamOfSeasonPlayers = computed(() =>
      teamOfSeasonLineup.value.rows
        .flatMap((row) => row.slots.map((slot) => slot.player))
        .filter(Boolean)
    )

    // The tables that came with a save import; other datasets have none.
    const leagueTables = ref([])
    const selectedLeagueTable = computed(() => {
      const league = selectedLeagueRaw.value
      const name = league?.name || selectedLeagueName.value
      // A league has a country here only when another one shares its name.
      return leagueTables.value.find(
        (table) => table.name === name && (!league?.country || table.country === league.country)
      )
    })

    // The page is complete without the tables, so a failure only leaves them out.
    const fetchLeagueTables = async (datasetId) => {
      leagueTables.value = []
      try {
        const response = await fetch(`/api/league-tables/${encodeURIComponent(datasetId)}`)
        const body = response.ok ? await response.json() : null
        if (datasetId === currentDatasetId.value) leagueTables.value = body?.leagues ?? []
      } catch (_err) {}
    }

    const fetchLeaguesAndCurrency = async (datasetId) => {
      pageLoading.value = true
      pageLoadingError.value = ''
      try {
        playerStore.setCurrentDatasetId(datasetId)
        fetchLeagueTables(datasetId)
        const response = await fetch(`/api/leagues/${encodeURIComponent(datasetId)}`)
        if (!response.ok) {
          throw new Error(`HTTP ${response.status}: ${response.statusText}`)
        }
        const leaguesData = await response.json()
        allLeaguesData.value = leaguesData || []
      } catch (err) {
        pageLoadingError.value = `Failed to load leagues data: ${err.message || 'Unknown server error'}. Please try uploading again.`
      } finally {
        pageLoading.value = false
      }
    }

    const fetchTeamsForLeague = async (datasetId, leagueName, country = '') => {
      loadingLeague.value = true
      try {
        let url = `/api/teams/${encodeURIComponent(datasetId)}/${encodeURIComponent(leagueName)}`
        if (country) {
          url += `?country=${encodeURIComponent(country)}`
        }
        const response = await fetch(url)
        if (!response.ok) {
          throw new Error(`HTTP ${response.status}: ${response.statusText}`)
        }
        const teamsData = await response.json()
        leagueTeams.value = teamsData || []
      } catch (_err) {
        leagueTeams.value = []
      } finally {
        loadingLeague.value = false
      }
    }

    onMounted(async () => {
      const datasetIdFromQuery = route.query.datasetId
      const datasetIdFromRoute = route.params.datasetId
      const leagueFromQuery = route.query.league
      const finalDatasetId =
        datasetIdFromRoute || datasetIdFromQuery || sessionStorage.getItem('currentDatasetId')

      if (finalDatasetId) {
        if (
          datasetIdFromQuery &&
          datasetIdFromQuery !== sessionStorage.getItem('currentDatasetId')
        ) {
          sessionStorage.setItem('currentDatasetId', datasetIdFromQuery)
        } else if (!datasetIdFromQuery && sessionStorage.getItem('currentDatasetId')) {
          router.replace({ query: { datasetId: finalDatasetId } })
        }
        await fetchLeaguesAndCurrency(finalDatasetId)
      } else {
        pageLoadingError.value =
          'No player dataset ID found. Please upload a file on the main page.'
        pageLoading.value = false
      }

      if (!pageLoadingError.value && allLeaguesData.value.length > 0) {
        populateLeagueFilterOptions()

        if (leagueFromQuery && leagueFromQuery.trim() !== '') {
          selectedLeagueName.value = leagueFromQuery
          loadLeagueTeams()
        }
      }
    })

    const populateLeagueFilterOptions = () => {
      if (!allLeaguesData.value || allLeaguesData.value.length === 0) {
        allLeagueNamesCache.value = []
        leagueOptions.value = []
        leagueByDisplayName.value = new Map()
        return
      }
      const lookup = new Map()
      const labels = allLeaguesData.value.map((league) => {
        const label = league.country ? `${league.name} (${league.country})` : league.name
        lookup.set(label, league)
        return label
      })
      labels.sort()
      leagueByDisplayName.value = lookup
      allLeagueNamesCache.value = labels
      leagueOptions.value = labels
    }

    const filterLeagueOptions = (val, update) => {
      if (val === '') {
        update(() => {
          leagueOptions.value = allLeagueNamesCache.value
        })
        return
      }
      update(() => {
        const needle = val.toLowerCase()
        leagueOptions.value = allLeagueNamesCache.value.filter(
          (league) => league.toLowerCase().indexOf(needle) > -1
        )
      })
    }

    const selectLeague = (league) => {
      const label = league.country ? `${league.name} (${league.country})` : league.name
      selectedLeagueName.value = label
      loadLeagueTeams()
    }

    const loadLeagueTeams = async () => {
      if (!selectedLeagueName.value) {
        leagueTeams.value = []
        return
      }

      const datasetId = currentDatasetId.value || sessionStorage.getItem('currentDatasetId')
      if (datasetId) {
        const raw = selectedLeagueRaw.value
        const name = raw?.name || selectedLeagueName.value
        const country = raw?.country || ''
        await fetchTeamsForLeague(datasetId, name, country)
      }
    }

    const clearLeagueSelection = () => {
      selectedLeagueName.value = null
      leagueTeams.value = []
    }

    const handleTeamSelected = (team) => {
      // Navigate to the team-view page with team filtering
      const datasetId = currentDatasetId.value || sessionStorage.getItem('currentDatasetId')
      if (datasetId) {
        router.push({
          path: '/team-view',
          query: {
            datasetId: datasetId,
            team: team.name,
          },
        })
      }
    }

    const openPlayerDetail = (player) => {
      playerForDetailView.value = player
      showPlayerDetailDialog.value = true
    }

    const getStarClass = (overall, position) => `star-${getStarFill(overall, position)}`

    const copyShareLink = useShareLink()
    const shareDataset = () => copyShareLink(`/leagues/${currentDatasetId.value}`)

    watch(
      () => route.query.datasetId,
      async (newId, oldId) => {
        // The mount handler adds this query param itself; that dataset is already loading.
        if (newId === currentDatasetId.value) return
        if (newId && newId !== oldId) {
          sessionStorage.setItem('currentDatasetId', newId)
          await fetchLeaguesAndCurrency(newId)
          clearLeagueSelection()
          if (!pageLoadingError.value && allLeaguesData.value.length > 0) {
            populateLeagueFilterOptions()
          }
        }
      }
    )

    watch(
      () => route.query.league,
      (newLeague) => {
        if (newLeague && newLeague.trim() !== '' && newLeague !== selectedLeagueName.value) {
          selectedLeagueName.value = newLeague
          loadLeagueTeams()
        }
      }
    )

    return {
      allLeaguesData,
      selectedLeagueName,
      leagueOptions,
      filterLeagueOptions,
      loadLeagueTeams,
      clearLeagueSelection,
      selectLeague,
      leagueTeams,
      selectedLeagueTable,
      loadingLeague,
      pageLoading,
      pageLoadingError,
      playerForDetailView,
      showPlayerDetailDialog,
      handleTeamSelected,
      openPlayerDetail,
      teamOfSeasonLineup,
      teamOfSeasonPlayers,
      getStarClass,
      quasarInstance,
      router,
      detectedCurrencySymbol,
      currentDatasetId,
      shareDataset,
      displayedLeagues,
      showAllLeagues,
      INITIAL_LEAGUES_LIMIT,
    }
  },
}
</script>

<style lang="scss" scoped>
.leagues-page {
    min-height: 100vh;
    background: var(--surface-page);
}

.page-container {
    max-width: var(--content-max-width);
    margin: 0 auto;
    padding: var(--page-gutter);

    @media (max-width: 768px) {
        padding: var(--page-gutter-sm);
    }
}

// Header/card styling comes from the shared PageHeader/SectionCard components.

.card-subtitle {
    color: var(--text-secondary);
    margin: 0 0 var(--section-gap) 0;
}

.loading-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    min-height: 30vh;
    gap: 1rem;

    .loading-text {
        font-size: 1rem;
        color: var(--text-secondary);
        font-weight: 500;
    }
}

// The Team of the Season lineup keeps its own bespoke pitch-themed palette
// (deep teal/gold gradient) rather than the app-chrome tokens — it's a
// decorative "trophy cabinet" treatment alongside the player cards
// design skins, not UI chrome, so it's intentionally left as-is here.
.tots-lineup {
    border-radius: 8px;
    padding: 1.25rem;
    border: 1px solid rgba(25, 90, 120, 0.22);
    background:
        linear-gradient(145deg, rgba(10, 48, 70, 0.96), rgba(17, 89, 94, 0.94) 48%, rgba(132, 105, 38, 0.9)),
        repeating-linear-gradient(90deg, rgba(255, 255, 255, 0.06) 0 1px, transparent 1px 18px);
    box-shadow: 0 18px 42px rgba(0, 0, 0, 0.18);
    color: white;

    &--dark {
        border-color: rgba(255, 215, 128, 0.28);
    }
}

.tots-lineup__header {
    display: flex;
    justify-content: space-between;
    gap: 1.5rem;
    align-items: flex-start;
    margin-bottom: 1rem;

    h2 {
        margin: 0;
        font-size: 1.35rem;
        font-weight: 800;
        letter-spacing: 0;
    }

    p {
        max-width: 360px;
        margin: 0;
        color: rgba(255, 255, 255, 0.78);
        font-size: 0.9rem;
        line-height: 1.45;
        text-align: right;
    }
}

.tots-lineup__kicker {
    color: #f4d06f;
    font-size: 0.72rem;
    font-weight: 800;
    letter-spacing: 0;
    text-transform: uppercase;
}

.tots-lineup__pitch {
    display: grid;
    gap: 0.85rem;
    padding: 1rem;
    border-radius: 8px;
    background:
        linear-gradient(90deg, rgba(255, 255, 255, 0.08) 1px, transparent 1px),
        linear-gradient(0deg, rgba(255, 255, 255, 0.08) 1px, transparent 1px),
        rgba(1, 28, 39, 0.42);
    background-size: 52px 52px;
    border: 1px solid rgba(255, 255, 255, 0.12);
}

.tots-lineup__empty {
    padding: 1.25rem;
    border-radius: 8px;
    border: 1px dashed rgba(255, 255, 255, 0.28);
    background: rgba(1, 28, 39, 0.32);
    color: rgba(255, 255, 255, 0.82);
    font-size: 0.92rem;
    font-weight: 700;
    line-height: 1.4;
    text-align: center;
}

.tots-lineup__empty-details {
    margin-top: 0.35rem;
    color: rgba(255, 255, 255, 0.68);
    font-size: 0.82rem;
}

.tots-lineup__row {
    display: grid;
    justify-content: center;
    gap: clamp(0.65rem, 2vw, 1.25rem);

    &--att,
    &--mid {
        grid-template-columns: repeat(3, 154px);
    }

    &--def {
        grid-template-columns: repeat(4, 154px);
    }

    &--gk {
        grid-template-columns: 154px;
    }
}

.tots-card-slot {
    position: relative;
    width: 154px;
    aspect-ratio: 1100 / 1870;
    display: flex;
    justify-content: center;
    align-items: flex-start;

    :deep(.fm-player-card) {
        width: 100%;

        flex: 0 0 auto;
    }

    &--empty {
        min-height: 124px;
        display: grid;
        place-items: center;
        border: 1px dashed rgba(255, 255, 255, 0.24);
        border-radius: 8px;
        color: rgba(255, 255, 255, 0.72);
        background: rgba(255, 255, 255, 0.08);
        font-size: 0.78rem;
        font-weight: 800;
    }
}

.tots-card-slot--empty {
    height: auto;
}

.tots-card-slot--empty span {
    display: inline-grid;
    min-width: 2.8rem;
    min-height: 2.8rem;
    place-items: center;
    border-radius: 8px;
    background: rgba(255, 255, 255, 0.08);
}

.leagues-list,
.teams-list {
    max-height: 600px;
    overflow-y: auto;
}

.league-row,
.team-row {
    display: flex;
    align-items: center;
    padding: var(--density-cell-padding);
    border-radius: var(--radius-sm);
    border: 1px solid var(--surface-border);
    margin-bottom: var(--density-gap);
    cursor: pointer;
    transition: all 0.2s ease;

    &:hover {
        transform: var(--lift-sm);
        box-shadow: var(--shadow-2);
        background: var(--accent-soft);
    }
}

.league-info,
.team-info {
    flex-shrink: 0;
    min-width: 150px;
}

.league-name,
.team-name {
    font-size: 1rem;
    font-weight: 600;
    margin-bottom: 2px;
    color: var(--text-primary);
}

.team-count,
.player-count,
.team-player-count {
    font-size: 0.85rem;
    color: var(--text-secondary);
}

.league-section-ratings,
.team-section-ratings {
    flex: 1;
    display: flex;
    justify-content: center;
    align-items: center;
    margin: 0 16px;
}

.section-ratings-large {
    display: flex;
    gap: 20px;
    align-items: center;
}

.section-rating-large {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    
    .section-label-large {
        font-size: 0.8rem;
        font-weight: 700;
        text-transform: uppercase;
        letter-spacing: 0.8px;
    }
    
    .section-value-large {
        font-size: 1.1rem;
        font-weight: bold;
        padding: 4px 8px;
        border-radius: 6px;
        min-width: 32px;
        text-align: center;
        border: 1px solid var(--surface-border);
    }
    
    &.att .section-label-large {
        color: #F44336; // Red for attack
        
        .body--dark & {
            color: #FF5722;
        }
    }
    
    &.mid .section-label-large {
        color: #2196F3; // Blue for midfield
        
        .body--dark & {
            color: #03A9F4;
        }
    }
    
    &.def .section-label-large {
        color: #4CAF50; // Green for defense
        
        .body--dark & {
            color: #8BC34A;
        }
    }
}

.no-rating-message {
    font-size: 0.9rem;
    color: var(--text-secondary);
    font-style: italic;
    text-align: center;
}

.league-overall,
.team-overall {
    flex-shrink: 0;
    margin-left: auto;
    display: flex;
    justify-content: flex-end;
}

.highest-overall-large {
    font-weight: bold;
    padding: 4px 8px;
    border-radius: 6px;
    font-size: 1rem;
    text-align: center;
    min-width: 60px;
}

.star-rating-large {
    display: flex;
    gap: 4px;
    font-size: 2rem;
    line-height: 1;
}

.star-large {
    transition: color 0.2s ease;
    
    &.star-full {
        color: #FFD700; // Gold
    }
    
    &.star-half {
        background: linear-gradient(90deg, #FFD700 50%, transparent 50%);
        -webkit-background-clip: text;
        -webkit-text-fill-color: transparent;
        background-clip: text;
        
        // Fallback for browsers that don't support background-clip: text
        @supports not (-webkit-background-clip: text) {
            color: #FFD700;
        }
    }
    
    &.star-empty {
        color: var(--text-muted);
    }
}

.show-more-btn {
    font-weight: 500;
    border-radius: 8px;
    padding: 8px 24px;
    transition: all 0.2s ease;

    &:hover {
        transform: var(--lift-sm);
        box-shadow: var(--shadow-2);
    }
}

@media (max-width: 768px) {
    .tots-lineup {
        padding: 0.85rem;
    }

    .tots-lineup__header {
        display: grid;
        gap: 0.5rem;

        p {
            max-width: none;
            text-align: left;
        }
    }

    .tots-lineup__pitch {
        gap: 0.7rem;
        padding: 0.65rem;
    }

    .tots-lineup__row {
        gap: 0.45rem;

        &--att,
        &--mid {
            grid-template-columns: repeat(3, 92px);
        }

        &--def {
            grid-template-columns: repeat(4, 92px);
        }

        &--gk {
            grid-template-columns: 92px;
        }
    }

    .tots-card-slot {
        width: 92px;
        aspect-ratio: 1100 / 1870;

        :deep(.fm-player-card) {
            width: 100%;
        }

        &--empty {
            min-height: 74px;
        }
    }
}

@media (max-width: 420px) {
    .tots-lineup__row {
        gap: 0.25rem;

        &--att,
        &--mid {
            grid-template-columns: repeat(3, 68px);
        }

        &--def {
            grid-template-columns: repeat(4, 68px);
        }

        &--gk {
            grid-template-columns: 68px;
        }
    }

    .tots-card-slot {
        width: 68px;
        aspect-ratio: 1100 / 1870;

        :deep(.fm-player-card) {
            width: 100%;
        }
    }
}
</style>
