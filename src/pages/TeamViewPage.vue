<template>
    <q-page class="team-view-page">
        <div class="page-container">
            <PageHeader
                title="Team View"
                subtitle="Tactical analysis, formation optimization, and squad insights for any team."
                icon="groups"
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
                        <q-tooltip>Share this dataset with others</q-tooltip>
                    </q-btn>
                </template>
            </PageHeader>

            <!-- Error State -->
            <EmptyState
                v-if="pageLoadingError"
                icon="error"
                title="Couldn't load team"
                :description="pageLoadingError"
            >
                <template #actions>
                    <q-btn unelevated color="primary" label="Import a save" @click="router.push('/save-import')" />
                </template>
            </EmptyState>

            <!-- No Team Selected State -->
            <EmptyState
                v-if="!pageLoadingError && !selectedTeamName && !pageLoading"
                icon="groups"
                title="Select a Team to Begin"
                description="Choose a team from the search above to unlock detailed tactical analysis, formation optimization, and squad insights."
            >
                <template #actions>
                    <q-btn
                        v-if="currentDatasetId"
                        color="primary"
                        unelevated
                        label="Browse Dataset"
                        @click="router.push(`/dataset/${currentDatasetId}`)"
                    />
                </template>
            </EmptyState>

            <!-- Loading States -->
            <div v-if="pageLoading" class="loading-state">
                <q-spinner-orbit color="primary" size="4em" />
                <div class="loading-text">Loading player database...</div>
            </div>
            
            <div v-else-if="loadingTeam" class="loading-state">
                <q-spinner-dots color="primary" size="3em" />
                <div class="loading-text">Analyzing team composition...</div>
            </div>

            <!-- Main Team Content -->
            <div v-if="!pageLoading && !pageLoadingError && selectedTeamName && !loadingTeam" class="team-dashboard">
                
                <!-- Team Header Section (replaces hero) -->
                <GradientBackground
                    :image-url="teamLogoUrl"
                    :fallback-gradient="'var(--brand-gradient)'"
                    :intensity="0.4"
                    class="team-hero-section"
                >
                    <div class="team-hero-content">
                        <div class="team-primary-info">
                            <div class="team-name-section">
                                <div class="team-title-with-logo">
                                    <TeamLogo 
                                        :team-name="selectedTeamName"
                                        :size="48"
                                        class="team-logo-header"
                                    />
                                    <h1 class="team-name-hero">{{ selectedTeamName }}</h1>
                                </div>
                                <div v-if="teamDivision" class="team-division-hero">
                                    <q-icon name="military_tech" size="1.2rem" />
                                    <span>{{ teamDivision }}</span>
                                </div>
                            </div>
                            
                            <!-- Star Rating Display -->
                            <div v-if="bestTeamAverageOverall !== null" class="star-rating-display">
                                <div class="overall-score">{{ bestTeamAverageOverall }}</div>
                                <div class="star-container">
                                    <span
                                        v-for="star in 5"
                                        :key="star"
                                        class="star-modern"
                                        :class="getStarClass(bestTeamAverageOverall, star)"
                                    >
                                        ★
                                    </span>
                                </div>
                                <div class="rating-label">Overall Rating</div>
                            </div>
                        </div>
                        
                        <!-- Performance Metrics -->
                        <div v-if="currentTeamSectionRatings.attRating > 0 || currentTeamSectionRatings.midRating > 0 || currentTeamSectionRatings.defRating > 0" class="performance-metrics">
                            <div class="metrics-grid">
                                <div v-if="currentTeamSectionRatings.attRating > 0" class="metric-card attack">
                                    <div class="metric-icon">⚔️</div>
                                    <div class="metric-value" :class="getOverallClass(currentTeamSectionRatings.attRating)">
                                        {{ currentTeamSectionRatings.attRating }}
                                    </div>
                                    <div class="metric-label">Attack</div>
                                </div>
                                <div v-if="currentTeamSectionRatings.midRating > 0" class="metric-card midfield">
                                    <div class="metric-icon">⚽</div>
                                    <div class="metric-value" :class="getOverallClass(currentTeamSectionRatings.midRating)">
                                        {{ currentTeamSectionRatings.midRating }}
                                    </div>
                                    <div class="metric-label">Midfield</div>
                                </div>
                                <div v-if="currentTeamSectionRatings.defRating > 0" class="metric-card defense">
                                    <div class="metric-icon">🛡️</div>
                                    <div class="metric-value" :class="getOverallClass(currentTeamSectionRatings.defRating)">
                                        {{ currentTeamSectionRatings.defRating }}
                                    </div>
                                    <div class="metric-label">Defense</div>
                                </div>
                            </div>
                        </div>
                    </div>
                </GradientBackground>

                <!-- Prestige Player Cards -->
                <div v-if="teamPlayers.length > 0" class="prestige-cards-section">
                    <div class="prestige-cards-row">
                        <div v-if="iconCardPlayer" class="prestige-card-wrapper">
                            <PlayerCards
                                :player="iconCardPlayer"
                                edition="icon"
                                :positionOverride="getDisplayPosition(iconCardPlayer)"
                                :datasetId="currentDatasetId"
                                :currency-symbol="detectedCurrencySymbol"
                            />
                            <div class="prestige-card-label icon-label">Highest Rating: {{ iconCardPlayer.originalOverall }}</div>
                        </div>
                        <div v-if="heroCardPlayer" class="prestige-card-wrapper">
                            <PlayerCards
                                :player="heroCardPlayer"
                                edition="hero"
                                :positionOverride="getDisplayPosition(heroCardPlayer)"
                                :datasetId="currentDatasetId"
                                :currency-symbol="detectedCurrencySymbol"
                            />
                            <div class="prestige-card-label hero-label">Old but gold, {{ heroCardPlayer.originalOverall }} rating and {{ heroCardPlayer.originalAge }} age</div>
                        </div>
                        <div v-if="motmCardPlayer" class="prestige-card-wrapper">
                            <PlayerCards
                                :player="motmCardPlayer"
                                edition="motm"
                                :positionOverride="getDisplayPosition(motmCardPlayer)"
                                :datasetId="currentDatasetId"
                                :currency-symbol="detectedCurrencySymbol"
                            />
                            <div class="prestige-card-label motm-label">Top Performer: {{ motmCardPlayer.originalAvgRating }}</div>
                        </div>
                    </div>
                </div>

                <!-- Formation & Tactics Section -->
                <div class="formation-tactics-layout">
                    <SectionCard title="Tactical Setup" icon="grid_view" class="formation-card">
                        <p class="card-subtitle">Optimize your formation and lineup</p>

                        <div class="formation-controls">
                            <q-select
                                v-model="selectedFormationKey"
                                :options="formationOptions"
                                label="Select Formation"
                                outlined
                                emit-value
                                map-options
                                class="formation-select"
                                :label-color="quasarInstance.dark.isActive ? 'grey-4' : ''"
                            />

                            <q-banner
                                v-if="calculationMessage"
                                class="calculation-banner"
                                :class="calculationMessageClass"
                            >
                                {{ calculationMessage }}
                            </q-banner>
                        </div>
                    </SectionCard>

                    <SectionCard v-if="selectedFormationKey" title="Formation View" icon="stadium" class="pitch-card">
                        <p class="card-subtitle">Interactive pitch with your starting XI</p>

                        <div class="pitch-stage">
                            <PitchDisplay
                                :formation="currentFormationLayout"
                                :players="bestTeamPlayersForPitch"
                                display-mode="cards"
                                :currency-symbol="detectedCurrencySymbol"
                                :dataset-id="currentDatasetId"
                                @player-click="handlePlayerSelectedFromTeam"
                                @player-moved="handlePlayerMovedOnPitch"
                            />
                        </div>
                    </SectionCard>

                    <SectionCard
                        v-if="selectedFormationKey && Object.keys(squadComposition).length > 0"
                        title="Squad Depth"
                        icon="groups_3"
                        class="squad-depth-card"
                    >
                        <p class="card-subtitle">Player availability by position — positions with thin coverage are flagged</p>

                        <div class="squad-depth-grid">
                                <div
                                    v-for="slot in currentFormationLayout.flatMap(row => row.positions)"
                                    :key="slot.id"
                                    class="depth-position-modern"
                                    :class="getDepthAlertClass(slot.id)"
                                >
                                    <div class="position-header">
                                        <span class="position-name">
                                            {{ getSlotDisplayName(slot, currentFormationLayout.flatMap(r => r.positions)) }}
                                        </span>
                                        <div class="position-header-right">
                                            <span class="player-count">
                                                {{ squadComposition[slot.id]?.length || 0 }} players
                                            </span>
                                            <q-icon
                                                v-if="(squadComposition[slot.id]?.length || 0) === 0"
                                                name="warning"
                                                color="negative"
                                                size="xs"
                                                class="q-ml-xs"
                                            />
                                            <q-icon
                                                v-else-if="(squadComposition[slot.id]?.length || 0) === 1"
                                                name="warning"
                                                color="warning"
                                                size="xs"
                                                class="q-ml-xs"
                                            />
                                        </div>
                                    </div>

                                    <div v-if="squadComposition[slot.id] && squadComposition[slot.id].length > 0" class="depth-players-modern">
                                        <div
                                            v-for="(playerEntry, index) in squadComposition[slot.id].slice(0, 3)"
                                            :key="playerEntry.player.name + '-' + slot.id + '-' + index"
                                            class="player-card-mini"
                                            :class="{ 'is-starter': index === 0 }"
                                            @click="handlePlayerSelectedFromTeam(playerEntry.player)"
                                        >
                                            <div class="player-rank">{{ index + 1 }}</div>
                                            <div class="player-info">
                                                <div class="player-name">{{ playerEntry.player.name }}</div>
                                                <div class="player-positions">
                                                    {{ playerEntry.player.shortPositions?.slice(0, 2).join(', ') || 'N/A' }}
                                                </div>
                                            </div>
                                            <div class="player-rating" :class="getOverallClass(playerEntry.overallInRole)">
                                                {{ playerEntry.overallInRole }}
                                            </div>
                                        </div>
                                    </div>

                                    <div v-else class="no-players-state">
                                        <q-icon name="person_off" size="1.5rem" />
                                        <span>No suitable players</span>
                                    </div>

                                    <!-- Recommend Signing button for thin positions -->
                                    <div
                                        v-if="(squadComposition[slot.id]?.length || 0) < 2"
                                        class="recommend-signing-row"
                                    >
                                        <q-btn
                                            flat
                                            dense
                                            :color="(squadComposition[slot.id]?.length || 0) === 0 ? 'negative' : 'warning'"
                                            icon="person_add"
                                            label="Recommend Signing"
                                            size="sm"
                                            class="recommend-btn full-width"
                                            @click="openRecommendSigning(slot)"
                                        />
                                    </div>
                                </div>
                            </div>
                    </SectionCard>
                </div>

                <!-- Players Table -->
                <SectionCard title="Squad Overview" icon="group" class="players-table-card">
                    <p class="card-subtitle">
                        All {{ teamPlayers.length }} players in {{ selectedTeamName }}
                    </p>

                    <div class="table-container">
                        <PlayerDataTable
                            v-if="teamPlayers.length > 0"
                            :players="teamPlayers"
                            :loading="false"
                            @player-selected="handlePlayerSelectedFromTeam"
                            @team-selected="handleTeamSelected"
                            :is-goalkeeper-view="teamIsGoalkeeperView"
                            :currency-symbol="detectedCurrencySymbol"
                            :dataset-id="currentDatasetId"
                            class="modern-table"
                        />
                        <EmptyState
                            v-else
                            icon="person_off"
                            title="No Players Found"
                            description="No players found for this team with the current data filters."
                        />
                    </div>
                </SectionCard>
            </div>

            <!-- Additional Banners -->
            <EmptyState
                v-else-if="!pageLoading && !loadingTeam && currentDatasetId && !selectedTeamName"
                icon="info"
                title="Select a team"
                description="Please select a team to view its players and analyze formations."
            />

            <EmptyState
                v-else-if="!pageLoading && !loadingTeam && !currentDatasetId && !pageLoadingError"
                icon="warning"
                title="No player data available"
                description="Please upload a player file on the main page first."
            >
                <template #actions>
                    <q-btn unelevated color="primary" label="Import a save" @click="router.push('/save-import')" />
                </template>
            </EmptyState>
        </div>

        <!-- Player Detail Dialog -->
        <PlayerDetailDialog
            :player="playerForDetailView"
            :show="showPlayerDetailDialog"
            @close="showPlayerDetailDialog = false"
            :currency-symbol="detectedCurrencySymbol"
        />

        <!-- Recommend Signing Dialog -->
        <RecommendSigningDialog
            :show="showRecommendSigningDialog"
            :slot-role="recommendSigningSlotRole"
            :slot-positions="recommendSigningSlotPositions"
            :team-players="teamPlayers"
            :dataset-id="currentDatasetId"
            :currency-symbol="detectedCurrencySymbol"
            @close="showRecommendSigningDialog = false"
        />
    </q-page>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import GradientBackground from '../components/GradientBackground.vue'
import EmptyState from '../components/layout/EmptyState.vue'
import PageHeader from '../components/layout/PageHeader.vue'
import SectionCard from '../components/layout/SectionCard.vue'
import PitchDisplay from '../components/PitchDisplay.vue'
import PlayerCards from '../components/PlayerCards.vue'
import PlayerDataTable from '../components/PlayerDataTable.vue'
import RecommendSigningDialog from '../components/RecommendSigningDialog.vue'
import TeamLogo from '../components/TeamLogo.vue'
import { getSlotDisplayName, getSlotExactPositions } from '../composables/useBestXI'
import { useLineup } from '../composables/useLineup'
import { useShareLink } from '../composables/useShareLink'
import { fetchTeamData } from '../services/playerService'
import { usePlayerStore } from '../stores/playerStore'
import { boostPlayer, getOverallValue } from '../utils/cardBoost'
import { getUnifiedRatingClass as ratingColourClass } from '../utils/colourSets'
import { debounce } from '../utils/debounce'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '../utils/lazyDialog'
import { getStarFill } from '../utils/starRating'

// Currency utils are not directly used here for formatting,
// but PlayerDataTable and PlayerDetailDialog will use them with the passed symbol.

export default {
  name: 'TeamViewPage',
  components: {
    PlayerDataTable,
    PlayerDetailDialog,
    RecommendSigningDialog,
    PitchDisplay,
    PlayerCards,
    TeamLogo,
    GradientBackground,
    PageHeader,
    SectionCard,
    EmptyState,
  },
  setup() {
    const quasarInstance = useQuasar()
    const router = useRouter()
    const route = useRoute()
    const playerStore = usePlayerStore()

    const selectedTeamName = ref(null)
    const lineup = useLineup({ subject: 'team' })
    const teamPlayers = lineup.players
    const loadingTeam = ref(false)
    const pageLoading = ref(true)
    const pageLoadingError = ref('')

    const detectedCurrencySymbol = computed(() => playerStore.detectedCurrencySymbol)
    const currentDatasetId = computed(() => playerStore.currentDatasetId)

    // Computed property for team logo URL for gradient background
    const teamLogoUrl = computed(() => {
      if (!selectedTeamName.value) return null
      // We'll use the same API endpoint that TeamLogo component uses
      return `/api/logos?teamId=${encodeURIComponent(selectedTeamName.value)}&size=256`
    })

    const playerForDetailView = ref(null)
    const showPlayerDetailDialog = ref(false)

    const showRecommendSigningDialog = ref(false)
    const recommendSigningSlotRole = ref('')
    const recommendSigningSlotPositions = ref([])

    onMounted(() => {
      const datasetIdFromQuery = route.query.datasetId
      const datasetIdFromRoute = route.params.datasetId
      const teamFromQuery = route.query.team
      const finalDatasetId =
        datasetIdFromRoute || datasetIdFromQuery || sessionStorage.getItem('currentDatasetId')

      if (finalDatasetId) {
        if (
          datasetIdFromQuery &&
          datasetIdFromQuery !== sessionStorage.getItem('currentDatasetId')
        ) {
          sessionStorage.setItem('currentDatasetId', datasetIdFromQuery)
        } else if (!datasetIdFromQuery && sessionStorage.getItem('currentDatasetId')) {
          // If loading from session, ensure query param is updated for consistency/bookmarking
          router.replace({ query: { datasetId: finalDatasetId } })
        }
        playerStore.setCurrentDatasetId(finalDatasetId)
        pageLoading.value = false
      } else {
        pageLoadingError.value =
          'No player dataset ID found. Please upload a file on the main page.'
        pageLoading.value = false
      }

      if (!pageLoadingError.value) {
        // If a team was specified in the query params, select it
        if (teamFromQuery && teamFromQuery.trim() !== '') {
          selectedTeamName.value = teamFromQuery
          loadTeamPlayers()
        }
      }
    })

    const loadTeamPlayersImmediate = async () => {
      if (!selectedTeamName.value) {
        lineup.clearSquad()
        loadingTeam.value = false
        return
      }
      const team = selectedTeamName.value
      loadingTeam.value = true
      try {
        const { data } = await fetchTeamData(currentDatasetId.value, 'team', team)
        if (team !== selectedTeamName.value) return // another team was chosen meanwhile
        if (!data?.players) throw new Error('Invalid team data response')
        if (data.currency_symbol) playerStore.setCurrencySymbol(data.currency_symbol)
        lineup.setSquad(data.players)
      } catch (error) {
        if (team !== selectedTeamName.value) return
        console.error('Error loading team players:', error)
        lineup.clearSquad(`Failed to load team players: ${error.message}`)
      }
      loadingTeam.value = false
    }

    const loadTeamPlayers = debounce(loadTeamPlayersImmediate, 300)

    // Simplified team clearing - now just resets the team name since navigation is handled by URL
    const clearTeamSelection = () => {
      selectedTeamName.value = null
      lineup.clearSquad()
    }

    const teamDivision = computed(() => {
      // Get the division from the first player in the team
      if (teamPlayers.value.length > 0) {
        return teamPlayers.value[0].division
      }
      return null
    })

    const getStarClass = (overall, position) => `star-${getStarFill(overall, position)}`

    const handlePlayerSelectedFromTeam = (player) => {
      playerForDetailView.value = player
      showPlayerDetailDialog.value = true
    }

    const getDepthAlertClass = (slotId) => {
      const count = lineup.squadComposition.value[slotId]?.length || 0
      if (count === 0) return 'depth-alert-critical'
      if (count === 1) return 'depth-alert-thin'
      return ''
    }

    const openRecommendSigning = (slot) => {
      recommendSigningSlotRole.value = slot.role
      recommendSigningSlotPositions.value = getSlotExactPositions(slot.role)
      showRecommendSigningDialog.value = true
    }

    const handleTeamSelected = (teamName) => {
      // Navigate to team view page with the selected team
      const datasetId = currentDatasetId.value || sessionStorage.getItem('currentDatasetId')
      if (datasetId && teamName && teamName !== selectedTeamName.value) {
        // Update the URL to reflect the new team selection
        router.push({
          path: '/team-view',
          query: {
            datasetId: datasetId,
            team: teamName,
          },
        })
      }
    }

    const getOverallClass = (overall) => ratingColourClass(overall, 100)

    watch(
      () => route.query.datasetId,
      (newId, oldId) => {
        if (!newId || newId === oldId) return
        sessionStorage.setItem('currentDatasetId', newId)
        playerStore.setCurrentDatasetId(newId)
        clearTeamSelection() // another dataset, so other players
        if (route.query.team?.trim()) {
          selectedTeamName.value = route.query.team
          loadTeamPlayers()
        }
      }
    )

    watch(
      () => route.query.team,
      (newTeam) => {
        if (newTeam && newTeam !== selectedTeamName.value) {
          selectedTeamName.value = newTeam
          loadTeamPlayers()
        } else if (!newTeam && selectedTeamName.value) {
          clearTeamSelection()
        }
      }
    )

    const copyShareLink = useShareLink()
    const shareDataset = () => copyShareLink(`/team-view/${currentDatasetId.value}`)

    const shortToDisplayPosition = {
      GK: 'GK',
      DC: 'CB',
      DR: 'RB',
      DL: 'LB',
      WBR: 'RB',
      WBL: 'LB',
      DM: 'CDM',
      MR: 'RM',
      ML: 'LM',
      MC: 'CM',
      AMR: 'RW',
      AML: 'LW',
      AMC: 'CAM',
      ST: 'ST',
    }

    const getDisplayPosition = (player) => {
      if (!player) return 'CM'
      const positions = player.shortPositions || player.short_positions || []
      for (const pos of positions) {
        const mapped = shortToDisplayPosition[pos]
        if (mapped) return mapped
      }
      return 'CM'
    }

    const createPrestigePlayer = (player, boostAmount, minOverall = 0) => {
      const baseOverall = getOverallValue(player)
      const displayPosition = getDisplayPosition(player)
      return boostPlayer(player, {
        displayPosition,
        targetOverall: Math.min(99, Math.max(baseOverall + boostAmount, minOverall)),
        positionBonus: displayPosition === 'GK' ? 0 : 1,
        defaultRelevance: 0.5,
      })
    }

    const iconCardPlayer = computed(() => {
      if (!teamPlayers.value.length) return null
      const best = teamPlayers.value.reduce((prev, curr) =>
        getOverallValue(curr) > getOverallValue(prev) ? curr : prev
      )
      return {
        ...createPrestigePlayer(best, 10, 85),
        isIcon: true,
        originalOverall: getOverallValue(best),
      }
    })

    const heroCardPlayer = computed(() => {
      if (!teamPlayers.value.length) return null
      const withApps = teamPlayers.value.filter((p) => {
        const apps = Number(p.Apps ?? p.apps ?? p.Ap ?? 0)
        return !Number.isNaN(apps) && apps >= 10
      })
      const pool = withApps.length > 0 ? withApps : teamPlayers.value
      const oldest = pool.reduce((prev, curr) => {
        const prevAge = Number(prev.age ?? prev.Age ?? 0)
        const currAge = Number(curr.age ?? curr.Age ?? 0)
        return currAge > prevAge ? curr : prev
      })
      return {
        ...createPrestigePlayer(oldest, 8),
        originalOverall: getOverallValue(oldest),
        originalAge: Number(oldest.age ?? oldest.Age ?? 0),
      }
    })

    const motmCardPlayer = computed(() => {
      if (!teamPlayers.value.length) return null
      const withRating = teamPlayers.value.filter((p) => {
        const rating = Number(p['Av Rat'] ?? p.avRat ?? 0)
        return !Number.isNaN(rating) && rating > 0
      })
      let chosen
      if (withRating.length > 0) {
        chosen = withRating.reduce((prev, curr) => {
          const prevRat = Number(prev['Av Rat'] ?? prev.avRat ?? 0)
          const currRat = Number(curr['Av Rat'] ?? curr.avRat ?? 0)
          return currRat > prevRat ? curr : prev
        })
      } else {
        const sorted = [...teamPlayers.value].sort(
          (a, b) => getOverallValue(b) - getOverallValue(a)
        )
        chosen = sorted[1] ?? sorted[0]
      }
      const avRat = Number(chosen['Av Rat'] ?? chosen.avRat ?? 0)
      return {
        ...createPrestigePlayer(chosen, 5),
        originalAvgRating: avRat > 0 ? avRat : getOverallValue(chosen),
      }
    })

    return {
      selectedTeamName,
      teamPlayers,
      loadingTeam,
      pageLoading,
      pageLoadingError,
      selectedFormationKey: lineup.selectedFormationKey,
      formationOptions: lineup.formationOptions,
      currentFormationLayout: lineup.currentFormationLayout,
      squadComposition: lineup.squadComposition,
      bestTeamPlayersForPitch: lineup.starters,
      bestTeamAverageOverall: lineup.averageOverall,
      currentTeamSectionRatings: lineup.lineRatings,
      calculationMessage: lineup.calculationMessage,
      calculationMessageClass: lineup.calculationMessageClass,
      playerForDetailView,
      showPlayerDetailDialog,
      handlePlayerSelectedFromTeam,
      handleTeamSelected,
      getDepthAlertClass,
      openRecommendSigning,
      showRecommendSigningDialog,
      recommendSigningSlotRole,
      recommendSigningSlotPositions,
      teamIsGoalkeeperView: lineup.isGoalkeeperView,
      teamDivision,
      getStarClass,
      getOverallClass,
      getSlotDisplayName,
      handlePlayerMovedOnPitch: lineup.movePlayer,
      quasarInstance,
      router,
      detectedCurrencySymbol, // Expose currency symbol
      currentDatasetId,
      shareDataset,
      teamLogoUrl,
      iconCardPlayer,
      heroCardPlayer,
      motmCardPlayer,
      getDisplayPosition,
    }
  },
}
</script>

<style lang="scss" scoped>
// Local aliases onto the shared token system: geometry/elevation follow
// --radius-*/--shadow-* so they track density/theme without per-component
// dark-mode overrides. Decorative gradients (hero, prestige cards, pitch
// turf) are intentionally left as bespoke hardcoded values — see the
// tokens.scss precedent notes for why decorative/semantic colors stay put.
$card-shadow: var(--shadow-2);
$card-shadow-hover: var(--shadow-3);
$border-radius: var(--radius-lg);
$border-radius-small: var(--radius-sm);

// Page Layout
.page-container {
    max-width: var(--content-max-width);
    margin: 0 auto;
    padding: var(--page-gutter);

    @media (max-width: 768px) {
        padding: var(--page-gutter-sm);
    }
}

// Loading States
.loading-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 4rem 2rem;

    .loading-text {
        margin-top: 1.5rem;
        font-size: 1.1rem;
        color: var(--text-secondary);
    }
}

// Team Dashboard
.team-dashboard {
    display: flex;
    flex-direction: column;
    gap: 2rem;
}

// Team Hero Section (replaces the hero section)
.team-hero-section {
    color: white;
    border-radius: $border-radius;
    padding: 3rem;
    margin-bottom: 2rem;
    position: relative;
    overflow: hidden;
    
    .team-hero-content {
        position: relative;
        z-index: 2;
        display: grid;
        grid-template-columns: 1fr auto;
        gap: 3rem;
        align-items: center;
        
        @media (max-width: 1024px) {
            grid-template-columns: 1fr;
            gap: 2rem;
            text-align: center;
        }
        
        .team-primary-info {
            display: flex;
            flex-direction: column;
            gap: 1.5rem;
            
            .team-name-section {
                .team-title-with-logo {
                    display: flex;
                    align-items: center;
                    gap: 1rem;
                    justify-content: center;
                    
                    @media (max-width: 768px) {
                        gap: 0.75rem;
                    }
                    
                    .team-logo-header {
                        width: 48px;
                        height: 48px;
                        flex-shrink: 0;
                        
                        @media (max-width: 768px) {
                            width: 36px;
                            height: 36px;
                        }
                    }
                }
                
                .team-name-hero {
                    font-size: 3.5rem;
                    font-weight: 800;
                    margin: 0;
                    color: white;
                    text-shadow: 0 2px 4px rgba(0, 0, 0, 0.3);
                    
                    @media (max-width: 768px) {
                        font-size: 2.5rem;
                    }
                }
                
                .team-division-hero {
                    display: flex;
                    align-items: center;
                    gap: 0.75rem;
                    font-size: 1.2rem;
                    font-weight: 500;
                    color: rgba(255, 255, 255, 0.9);
                    
                    .q-icon {
                        color: #ffd700;
                    }
                    
                    @media (max-width: 1024px) {
                        justify-content: center;
                    }
                }
            }
            
            .star-rating-display {
                display: flex;
                align-items: center;
                gap: 1rem;
                
                @media (max-width: 1024px) {
                    justify-content: center;
                }
                
                .overall-score {
                    font-size: 3rem;
                    font-weight: 800;
                    color: #ffd700;
                    text-shadow: 0 2px 4px rgba(0, 0, 0, 0.3);
                }
                
                .star-container {
                    display: flex;
                    gap: 4px;
                    
                    .star-modern {
                        font-size: 2rem;
                        transition: all 0.2s ease;
                        
                        &.star-full {
                            color: #ffd700;
                            text-shadow: 0 0 8px rgba(255, 215, 0, 0.6);
                        }
                        
                        &.star-half {
                            color: #ffd700;
                            opacity: 0.6;
                        }
                        
                        &.star-empty {
                            color: rgba(255, 255, 255, 0.3);
                        }
                    }
                }
                
                .rating-label {
                    font-size: 0.9rem;
                    color: rgba(255, 255, 255, 0.8);
                    font-weight: 500;
                }
            }
        }
        
        .performance-metrics {
            .metrics-grid {
                display: grid;
                grid-template-columns: repeat(3, 1fr);
                gap: 1rem;
                
                @media (max-width: 768px) {
                    grid-template-columns: repeat(3, 1fr);
                    gap: 0.75rem;
                }
                
                .metric-card {
                    display: flex;
                    flex-direction: column;
                    align-items: center;
                    gap: 0.5rem;
                    padding: 1.5rem 1rem;
                    border-radius: $border-radius-small;
                    background: rgba(255, 255, 255, 0.15);
                    border: 2px solid rgba(255, 255, 255, 0.2);
                    transition: all 0.3s ease;
                    backdrop-filter: blur(10px);
                    
                    &:hover {
                        transform: translateY(-2px);
                        background: rgba(255, 255, 255, 0.2);
                    }
                    
                    .metric-icon {
                        font-size: 2rem;
                        margin-bottom: 0.25rem;
                    }
                    
                    .metric-value {
                        font-size: 2rem;
                        font-weight: 800;
                        margin: 0.25rem 0;
                        color: white;
                        text-shadow: 0 2px 4px rgba(0, 0, 0, 0.3);
                    }
                    
                    .metric-label {
                        font-size: 0.85rem;
                        font-weight: 600;
                        text-transform: uppercase;
                        letter-spacing: 0.5px;
                        color: rgba(255, 255, 255, 0.9);
                    }
                    
                    @media (max-width: 768px) {
                        padding: 1rem 0.75rem;
                        
                        .metric-icon {
                            font-size: 1.5rem;
                        }
                        
                        .metric-value {
                            font-size: 1.5rem;
                        }
                        
                        .metric-label {
                            font-size: 0.75rem;
                        }
                    }
                }
            }
        }
    }
}

@keyframes float {
    0%, 100% { transform: translateY(0px) rotate(0deg); }
    33% { transform: translateY(-20px) rotate(1deg); }
    66% { transform: translateY(-10px) rotate(-1deg); }
}

.formation-tactics-layout {
    display: flex;
    flex-direction: column;
    gap: 2rem;
    margin-bottom: 2rem;
}

.formation-controls-panel {
    display: flex;
    flex-direction: column;
    gap: 2rem;
}

.formation-display-panel {
    display: flex;
    flex-direction: column;
}

// Card hover-lift — background/border/shadow/padding/title come from
// SectionCard itself; this just layers a subtle hover affordance on top.
.formation-card,
.squad-depth-card,
.pitch-card,
.players-table-card {
    transition:
        box-shadow 0.3s ease,
        transform 0.3s ease;

    &:hover {
        box-shadow: $card-shadow-hover;
        transform: translateY(-2px);
    }
}

.card-subtitle {
    font-size: 1rem;
    color: var(--text-secondary);
    margin: 0 0 var(--section-gap) 0;
}

// Formation Controls
.formation-controls {
    display: grid;
    grid-template-columns: minmax(260px, 380px) minmax(0, 1fr);
    gap: 1rem;
    align-items: start;

    .formation-select {
        margin-bottom: 0;
    }
    
    .calculation-banner {
        border-radius: $border-radius-small;
        font-weight: 500;
    }

    @media (max-width: 768px) {
        grid-template-columns: 1fr;
    }
}

.squad-depth-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 1rem;
    
    @media (max-width: 768px) {
        grid-template-columns: 1fr;
        gap: 0.75rem;
    }
    
    .depth-position-modern {
        background: var(--surface-raised);
        border-radius: $border-radius-small;
        padding: 1rem;
        border: 1px solid var(--surface-border);
        transition: all 0.3s ease;

        &:hover {
            transform: translateY(-1px);
            box-shadow: var(--shadow-2);
        }

        // Alert-state colors are semantic (red = critical, amber = thin
        // coverage) — kept as bespoke colors, same precedent as the
        // rating-tier palette, rather than tokenized.
        &.depth-alert-critical {
            border-color: rgba(239, 68, 68, 0.4);
            background: rgba(239, 68, 68, 0.05);

            .body--dark & {
                border-color: rgba(239, 68, 68, 0.3);
                background: rgba(239, 68, 68, 0.08);
            }
        }

        &.depth-alert-thin {
            border-color: rgba(245, 158, 11, 0.4);
            background: rgba(245, 158, 11, 0.05);

            .body--dark & {
                border-color: rgba(245, 158, 11, 0.3);
                background: rgba(245, 158, 11, 0.08);
            }
        }

        .position-header {
            display: flex;
            justify-content: space-between;
            align-items: center;
            margin-bottom: 0.75rem;

            .position-name {
                font-weight: 700;
                font-size: 0.9rem;
                color: var(--text-primary);
            }

            .position-header-right {
                display: flex;
                align-items: center;
                gap: 0.25rem;
            }

            .player-count {
                font-size: 0.75rem;
                color: var(--text-secondary);
                background: var(--surface-border);
                padding: 0.2rem 0.5rem;
                border-radius: 12px;
            }
        }

        .recommend-signing-row {
            margin-top: 0.5rem;

            .recommend-btn {
                border-radius: $border-radius-small;
                font-size: 0.75rem;
                font-weight: 600;
                text-transform: none;
                opacity: 0.85;
                transition: opacity 0.2s ease;

                &:hover {
                    opacity: 1;
                }
            }
        }

        .depth-players-modern {
            display: flex;
            flex-direction: column;
            gap: var(--density-gap);

            .player-card-mini {
                display: grid;
                grid-template-columns: auto 1fr auto;
                gap: var(--density-gap);
                align-items: center;
                padding: var(--density-cell-padding);
                background: var(--surface-card);
                border-radius: $border-radius-small;
                cursor: pointer;
                transition: all 0.2s ease;
                border: 1px solid var(--surface-border);

                // "Starter" indicator is a semantic success color, kept
                // hardcoded like the rating-tier/alert palettes above.
                &.is-starter {
                    background: linear-gradient(135deg, rgba(0, 184, 148, 0.1) 0%, rgba(0, 206, 201, 0.05) 100%);
                    border-color: rgba(0, 184, 148, 0.2);
                    font-weight: 600;
                }

                &:hover {
                    transform: translateX(4px);
                    box-shadow: var(--shadow-1);
                    background: var(--accent-soft);
                }

                .player-rank {
                    display: flex;
                    align-items: center;
                    justify-content: center;
                    width: 20px;
                    height: 20px;
                    background: var(--accent-soft);
                    color: var(--accent);
                    border-radius: 50%;
                    font-size: 0.7rem;
                    font-weight: 700;
                }

                .player-info {
                    min-width: 0;

                    .player-name {
                        font-size: 0.8rem;
                        font-weight: 600;
                        white-space: nowrap;
                        overflow: hidden;
                        text-overflow: ellipsis;
                        color: var(--text-primary);
                    }

                    .player-positions {
                        font-size: 0.65rem;
                        color: var(--text-secondary);
                        margin-top: 0.2rem;
                    }
                }

                .player-rating {
                    font-size: 0.75rem;
                    font-weight: 700;
                    padding: 0.2rem 0.4rem;
                    border-radius: 4px;
                    min-width: 28px;
                    text-align: center;
                    border: 1px solid var(--surface-border-strong);
                }
            }
        }

        .no-players-state {
            display: flex;
            flex-direction: column;
            align-items: center;
            gap: 0.3rem;
            padding: 1rem;
            color: var(--text-muted);
            font-style: italic;
            font-size: 0.8rem;

            .q-icon {
                font-size: 1.2rem;
            }
        }
    }
}

// Pitch Container — decorative turf gradient kept hardcoded, same
// precedent as the Team-of-the-Season pitch palette in LeaguesPage.vue.
.pitch-stage {
    background: linear-gradient(135deg, #00b894 0%, #00cec9 100%);
    border-radius: $border-radius;
    padding: 0.75rem;
    margin-top: 1rem;
    position: relative;
    overflow: hidden;
    
    &::before {
        content: '';
        position: absolute;
        top: 0;
        left: 0;
        right: 0;
        bottom: 0;
        background-image: 
            linear-gradient(90deg, rgba(255, 255, 255, 0.1) 50%, transparent 50%),
            linear-gradient(0deg, rgba(255, 255, 255, 0.1) 50%, transparent 50%);
        background-size: 20px 20px;
        opacity: 0.3;
    }

    :deep(.pitch-container--cards) {
        max-width: min(1280px, 100%);
        min-height: max(820px, calc(var(--formation-rows) * 176px));
        margin: 0 auto;
        padding: 16px 10px;
    }

    :deep(.pitch-container--cards .formation-row) {
        min-height: 166px;
    }

    :deep(.pitch-container--cards .player-slot) {
        min-height: 166px;
    }

    :deep(.player-card-slot) {
        width: 122px;
        aspect-ratio: 1100 / 1870;
    }

    :deep(.pitch-player-card) {
        width: 100%;
    }

    :deep(.empty-card-slot) {
        width: 122px;
        height: 170px;
    }

    @media (max-width: 900px) {
        padding: 0.5rem;

        :deep(.pitch-container--cards) {
            min-height: max(700px, calc(var(--formation-rows) * 146px));
            padding: 12px 6px;
        }

        :deep(.pitch-container--cards .formation-row),
        :deep(.pitch-container--cards .player-slot) {
            min-height: 140px;
        }

        :deep(.player-card-slot) {
            width: 102px;
            aspect-ratio: 1100 / 1870;
        }

        :deep(.pitch-player-card) {
            width: 100%;
        }

        :deep(.empty-card-slot) {
            width: 102px;
            height: 142px;
        }
    }
}

// Table Container
.table-container {
    .modern-table {
        border-radius: $border-radius-small;
        overflow: hidden;
        box-shadow: var(--shadow-1);
    }
}

// Responsive Design
@media (max-width: 1200px) {
    .formation-tactics-layout {
        gap: 1.5rem;
    }

    .formation-controls-panel {
        gap: 1.5rem;
    }
}

@media (max-width: 768px) {
    .team-dashboard {
        gap: 1.5rem;
    }

    .team-hero-section {
        padding: 2rem;
    }

    .formation-tactics-layout {
        gap: 1rem;
    }

    .formation-controls-panel {
        gap: 1rem;
    }
}

// Utility classes for rating colors — intentionally hardcoded (decorative
// semantic tier palette, same precedent as TeamsPage/LeaguesPage). Note:
// this local palette diverges from the shared .rating-tier-* palette in
// src/css/app.scss (translucent tints here vs. solid fills there) — a
// pre-existing inconsistency, flagged for ticket 13 rather than changed
// here since fixing it would alter visuals beyond this reskin's scope.
.rating-tier-6 { color: #8e24aa; background-color: rgba(142, 36, 170, 0.1); }
.rating-tier-5 { color: #1976d2; background-color: rgba(25, 118, 210, 0.1); }
.rating-tier-4 { color: #388e3c; background-color: rgba(56, 142, 60, 0.1); }
.rating-tier-3 { color: #f57c00; background-color: rgba(245, 124, 0, 0.1); }
.rating-tier-2 { color: #d32f2f; background-color: rgba(211, 47, 47, 0.1); }
.rating-tier-1 { color: #616161; background-color: rgba(97, 97, 97, 0.1); }

// Prestige Player Cards Section
.prestige-cards-section {
    margin: 2.5rem 0;

    .prestige-cards-row {
        display: flex;
        justify-content: center;
        align-items: flex-start;
        gap: 3rem;
        flex-wrap: wrap;
    }

    .prestige-card-wrapper {
        display: flex;
        flex-direction: column;
        align-items: center;
        gap: 0.75rem;
    }

    .prestige-card-label {
        font-size: 0.75rem;
        font-weight: 700;
        letter-spacing: 0.12em;
        text-transform: uppercase;
        padding: 0.3rem 1rem;
        border-radius: 20px;

        &.icon-label {
            background: linear-gradient(135deg, #e9d8b4 0%, #ad8432 100%);
            color: #35240f;
        }

        &.hero-label {
            background: linear-gradient(135deg, #26204b 0%, #f2bf4d 100%);
            color: #fff2df;
        }

        &.motm-label {
            background: linear-gradient(135deg, #2d0d08 0%, #ff7f26 100%);
            color: #fff2e8;
        }
    }

    @media (max-width: 768px) {
        margin: 1.5rem 0;

        .prestige-cards-row {
            gap: 1.5rem;
        }
    }
}
</style>
