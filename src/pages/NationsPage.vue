<template>
    <q-page class="nation-view-page">
        <div class="page-container">
            <PageHeader
                title="Nations"
                subtitle="Tactical analysis, formation optimization, and squad insights for any national team."
                icon="flag"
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
                title="Couldn't load nation"
                :description="pageLoadingError"
            >
                <template #actions>
                    <q-btn unelevated color="primary" label="Import a save" @click="router.push('/save-import')" />
                </template>
            </EmptyState>

            <!-- No Nation Selected State -->
            <EmptyState
                v-if="!pageLoadingError && !selectedNationName && !pageLoading"
                icon="flag"
                title="Select a Nation to Begin"
                description="Choose a nation from the search above to unlock detailed tactical analysis, formation optimization, and squad insights."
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
            
            <div v-else-if="loadingNation" class="loading-state">
                <q-spinner-dots color="primary" size="3em" />
                <div class="loading-text">Analyzing nation composition...</div>
            </div>

            <!-- Main Nation Content -->
            <div v-if="!pageLoading && !pageLoadingError && selectedNationName && !loadingNation" class="nation-dashboard">
                
                <!-- Nation Header Section (replaces hero) -->
                <GradientBackground
                    :image-url="currentNationFlagISO ? `https://flagcdn.com/w80/${currentNationFlagISO.toLowerCase()}.png` : null"
                    :fallback-gradient="'var(--brand-gradient)'"
                    :intensity="0.4"
                    class="nation-hero-section"
                >
                    <div class="nation-hero-content">
                        <div class="nation-primary-info">
                            <div class="nation-name-section">
                                <h1 class="nation-name-hero">{{ selectedNationName }}</h1>
                                <div class="nation-flag-hero">
                                    <img
                                        v-if="currentNationFlagISO"
                                        :src="`https://flagcdn.com/w20/${currentNationFlagISO.toLowerCase()}.png`"
                                        :alt="selectedNationName"
                                        width="24"
                                        height="16"
                                        class="nationality-flag"
                                    />
                                    <q-icon v-else name="flag" size="1.2rem" />
                                    <span>{{ nationPlayers.length }} Players</span>
                                </div>
                            </div>
                            
                            <!-- Star Rating Display -->
                            <div v-if="bestNationAverageOverall !== null" class="star-rating-display">
                                <div class="overall-score">{{ bestNationAverageOverall }}</div>
                                <div class="star-container">
                                    <span
                                        v-for="star in 5"
                                        :key="star"
                                        class="star-modern"
                                        :class="getStarClass(bestNationAverageOverall, star)"
                                    >
                                        ★
                                    </span>
                                </div>
                                <div class="rating-label">Overall Rating</div>
                            </div>
                        </div>
                        
                        <!-- Performance Metrics -->
                        <div v-if="currentNationSectionRatings.attRating > 0 || currentNationSectionRatings.midRating > 0 || currentNationSectionRatings.defRating > 0" class="performance-metrics">
                            <div class="metrics-grid">
                                <div v-if="currentNationSectionRatings.attRating > 0" class="metric-card attack">
                                    <div class="metric-icon">⚔️</div>
                                    <div class="metric-value" :class="getOverallClass(currentNationSectionRatings.attRating)">
                                        {{ currentNationSectionRatings.attRating }}
                                    </div>
                                    <div class="metric-label">Attack</div>
                                </div>
                                <div v-if="currentNationSectionRatings.midRating > 0" class="metric-card midfield">
                                    <div class="metric-icon">⚽</div>
                                    <div class="metric-value" :class="getOverallClass(currentNationSectionRatings.midRating)">
                                        {{ currentNationSectionRatings.midRating }}
                                    </div>
                                    <div class="metric-label">Midfield</div>
                                </div>
                                <div v-if="currentNationSectionRatings.defRating > 0" class="metric-card defense">
                                    <div class="metric-icon">🛡️</div>
                                    <div class="metric-value" :class="getOverallClass(currentNationSectionRatings.defRating)">
                                        {{ currentNationSectionRatings.defRating }}
                                    </div>
                                    <div class="metric-label">Defense</div>
                                </div>
                            </div>
                        </div>
                    </div>
                </GradientBackground>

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
                                :players="bestNationPlayersForPitch"
                                display-mode="cards"
                                :currency-symbol="detectedCurrencySymbol"
                                :dataset-id="currentDatasetId"
                                @player-click="handlePlayerSelectedFromNation"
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
                        <p class="card-subtitle">Player availability by position</p>

                        <div class="squad-depth-grid">
                                <div
                                    v-for="slot in currentFormationLayout.flatMap(row => row.positions)"
                                    :key="slot.id"
                                    class="depth-position-modern"
                                >
                                    <div class="position-header">
                                        <span class="position-name">
                                            {{ getSlotDisplayName(slot, currentFormationLayout.flatMap(r => r.positions)) }}
                                        </span>
                                        <span class="player-count">
                                            {{ squadComposition[slot.id]?.length || 0 }} players
                                        </span>
                                    </div>

                                    <div v-if="squadComposition[slot.id] && squadComposition[slot.id].length > 0" class="depth-players-modern">
                                        <div
                                            v-for="(playerEntry, index) in squadComposition[slot.id].slice(0, 3)"
                                            :key="playerEntry.player.name + '-' + slot.id + '-' + index"
                                            class="player-card-mini"
                                            :class="{ 'is-starter': index === 0 }"
                                            @click="handlePlayerSelectedFromNation(playerEntry.player)"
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
                                </div>
                            </div>
                    </SectionCard>
                </div>

                <!-- Players Table -->
                <SectionCard title="Squad Overview" icon="group" class="players-table-card">
                    <p class="card-subtitle">
                        All {{ nationPlayers.length }} players from {{ selectedNationName }}
                    </p>

                    <div class="table-container">
                        <PlayerDataTable
                            ref="playerTable"
                            v-if="nationPlayers.length > 0"
                            :players="nationPlayers"
                            :loading="false"
                            @player-selected="handlePlayerSelectedFromNation"
                            @team-selected="handleTeamSelected"
                            :is-goalkeeper-view="nationIsGoalkeeperView"
                            :currency-symbol="detectedCurrencySymbol"
                            :dataset-id="currentDatasetId"
                            class="modern-table"
                        />
                        <EmptyState
                            v-else
                            icon="person_off"
                            title="No Players Found"
                            description="No players found for this nation with the current data filters."
                        />
                    </div>
                </SectionCard>
            </div>

            <!-- Nations Overview Card - When no nation is selected -->
            <SectionCard
                v-if="!pageLoading && !pageLoadingError && !selectedNationName && !loadingNation && nationsData.length > 0"
                title="Nations Overview"
                icon="public"
                class="nations-overview-card"
            >
                    <p class="card-subtitle">Select a nation to analyze player talents and distributions</p>

                    <div class="modern-filter-section">
                        <q-select
                            v-model="selectedNationName"
                            :options="nationOptions"
                            label="Search and Select Nation"
                            outlined
                            dense
                            use-input
                            hide-selected
                            fill-input
                            input-debounce="300"
                            @filter="filterNationOptions"
                            @update:model-value="loadNationPlayers"
                            :label-color="quasarInstance.dark.isActive ? 'grey-4' : ''"
                            :popup-content-class="quasarInstance.dark.isActive ? 'bg-grey-8 text-white' : 'bg-white text-dark'"
                            clearable
                            @clear="clearNationSelection"
                            :disable="pageLoading || nationsData.length === 0"
                            class="nation-select"
                        >
                            <template v-slot:no-option>
                                <q-item>
                                    <q-item-section class="text-grey">
                                        No nations found.
                                    </q-item-section>
                                </q-item>
                            </template>
                        </q-select>
                    </div>
                    
                    <div class="nations-list">
                        <div
                            v-for="nation in nationsWithRatings"
                            :key="nation.name"
                            class="nation-row"
                            @click="selectNation(nation.name)"
                        >
                            <div class="nation-flag-container">
                                <q-avatar size="20px" class="q-mr-sm">
                                  <img 
                                    v-if="nation.nationalityIso"
                                    :src="`https://flagcdn.com/w20/${nation.nationalityIso.toLowerCase()}.png`"
                                    :alt="`${nation.name} flag`"
                                    @error="($event) => $event.target.style.display = 'none'"
                                  />
                                </q-avatar>
                            </div>
                            <div class="nation-info">
                                <div class="nation-name">{{ nation.name }}</div>
                                <div class="player-count">{{ nation.playerCount }} players</div>
                            </div>
                            <div class="nation-section-ratings">
                                <div
                                    v-if="nation.bestFormationOverall > 0 && (nation.attRating > 0 || nation.midRating > 0 || nation.defRating > 0)"
                                    class="section-ratings-large"
                                    :title="`${nation.name} - ATT: ${nation.attRating}, MID: ${nation.midRating}, DEF: ${nation.defRating}`"
                                >
                                    <div class="section-rating-large att">
                                        <span class="section-label-large">ATT</span>
                                        <span 
                                            class="section-value-large"
                                            :class="getOverallClass(nation.attRating)"
                                        >
                                            {{ nation.attRating }}
                                        </span>
                                    </div>
                                    <div class="section-rating-large mid">
                                        <span class="section-label-large">MID</span>
                                        <span 
                                            class="section-value-large"
                                            :class="getOverallClass(nation.midRating)"
                                        >
                                            {{ nation.midRating }}
                                        </span>
                                    </div>
                                    <div class="section-rating-large def">
                                        <span class="section-label-large">DEF</span>
                                        <span 
                                            class="section-value-large"
                                            :class="getOverallClass(nation.defRating)"
                                        >
                                            {{ nation.defRating }}
                                        </span>
                                    </div>
                                </div>
                                <!-- Show incomplete squad for nations with calculated 0 rating -->
                                <div 
                                    v-else
                                    class="no-rating-message"
                                >
                                    Incomplete Squad
                                </div>
                            </div>
                            <div class="nation-overall">
                                <div v-if="nation.bestFormationOverall > 0" class="nation-rating" :title="`${nation.name} - Overall: ${nation.bestFormationOverall}`">
                                    <div 
                                        class="highest-overall-large"
                                        :class="getOverallClass(nation.bestFormationOverall)"
                                    >
                                        {{ nation.bestFormationOverall }} AVG
                                    </div>
                                    <div class="star-rating-large">
                                        <span
                                            v-for="star in 5"
                                            :key="star"
                                            class="star-large"
                                            :class="getStarClass(nation.bestFormationOverall, star)"
                                        >
                                            ★
                                        </span>
                                    </div>
                                </div>
                                <div v-else class="nation-rating">
                                    <div class="pending-overall">
                                        <q-icon name="schedule" size="1em" />
                                        <div class="pending-stars">- - -</div>
                                    </div>
                                </div>
                            </div>
                        </div>
                    </div>
                    
                    <!-- Show More Button -->
                    <div v-if="hasMoreNations" class="text-center q-mt-md">
                        <q-btn
                            flat
                            color="primary"
                            @click="showAllNations = true"
                            class="show-more-btn"
                        >
                            Show All Nations
                            <q-icon name="expand_more" class="q-ml-sm" />
                        </q-btn>
                    </div>
            </SectionCard>

            <!-- Additional Banners -->
            <EmptyState
                v-else-if="!pageLoading && !loadingNation && nationsData.length > 0 && !selectedNationName"
                icon="info"
                title="Select a nation"
                description="Please select a nation to view its players and analyze formations."
            />

            <EmptyState
                v-else-if="!pageLoading && !loadingNation && !selectedNationName && nationsData.length === 0 && !pageLoadingError"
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
            :open-beside="(step) => $refs.playerTable?.openBeside(playerForDetailView, step)"
            :show="showPlayerDetailDialog"
            @close="showPlayerDetailDialog = false"
            :currency-symbol="detectedCurrencySymbol"
        />
    </q-page>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import GradientBackground from '../components/GradientBackground.vue'
import EmptyState from '../components/layout/EmptyState.vue'
import PageHeader from '../components/layout/PageHeader.vue'
import SectionCard from '../components/layout/SectionCard.vue'
import PitchDisplay from '../components/PitchDisplay.vue'
import PlayerDataTable from '../components/PlayerDataTable.vue'
import { getSlotDisplayName } from '../composables/useBestXI'
import { useLineup } from '../composables/useLineup'
import { useShareLink } from '../composables/useShareLink'
import { fetchNationsSummary, fetchNationTopPlayers } from '../services/playerService'
import { usePlayerStore } from '../stores/playerStore'
import { getUnifiedRatingClass as ratingColourClass } from '../utils/colourSets'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '../utils/lazyDialog'
import { getStarFill } from '../utils/starRating'

// Enough for an XI three deep, with some choice.
const NATION_PLAYER_LIMIT = 35
const INITIAL_NATIONS_LIMIT = 10

export default {
  name: 'NationsPage',
  components: {
    PlayerDataTable,
    PlayerDetailDialog,
    PitchDisplay,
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

    const selectedNationName = ref(null)
    const nationsData = shallowRef([])
    const nationOptions = ref([])
    const loadingNation = ref(false)
    const pageLoading = ref(true)
    const pageLoadingError = ref('')
    const showAllNations = ref(false)
    const playerForDetailView = ref(null)
    const showPlayerDetailDialog = ref(false)

    const detectedCurrencySymbol = computed(() => playerStore.detectedCurrencySymbol)
    const currentDatasetId = computed(() => playerStore.currentDatasetId)

    // A small nation may have only a few players, so any formation will do.
    const lineup = useLineup({ subject: 'nation', minStarters: 1 })
    const nationPlayers = lineup.players

    const nationNames = computed(() =>
      nationsData.value
        .map((nation) => nation.name)
        .filter(Boolean)
        .sort()
    )
    const nationsWithRatings = computed(() => {
      const nations = [...nationsData.value].sort(
        (a, b) => (b.bestFormationOverall || 0) - (a.bestFormationOverall || 0)
      )
      return showAllNations.value ? nations : nations.slice(0, INITIAL_NATIONS_LIMIT)
    })
    const hasMoreNations = computed(
      () => !showAllNations.value && nationsData.value.length > INITIAL_NATIONS_LIMIT
    )

    // Only the latest request may change the page: an older, slower one must not replace it.
    let overviewRequest = 0
    let nationRequest = 0
    onUnmounted(() => {
      overviewRequest++
      nationRequest++
    })

    const loadNations = async (datasetId) => {
      const request = ++overviewRequest
      pageLoading.value = true
      pageLoadingError.value = ''
      try {
        const summaries = await fetchNationsSummary(datasetId)
        if (request !== overviewRequest) return
        nationsData.value = Array.isArray(summaries) ? summaries : []
      } catch (err) {
        if (request !== overviewRequest) return
        pageLoadingError.value = `Failed to load nations summary: ${err.message || 'Unknown server error'}. Please try uploading again.`
        nationsData.value = []
      }
      nationOptions.value = nationNames.value
      pageLoading.value = false
    }

    const loadNationPlayers = async () => {
      const request = ++nationRequest
      if (!selectedNationName.value) {
        lineup.clearSquad()
        loadingNation.value = false
        return
      }
      loadingNation.value = true
      try {
        const { data } = await fetchNationTopPlayers(
          currentDatasetId.value,
          selectedNationName.value,
          NATION_PLAYER_LIMIT
        )
        if (request !== nationRequest) return
        if (!data?.players) throw new Error('Invalid nation data response')
        if (data.currency_symbol) playerStore.setCurrencySymbol(data.currency_symbol)
        lineup.setSquad(data.players)
      } catch (error) {
        if (request !== nationRequest) return
        console.error('Error loading nation players:', error)
        lineup.clearSquad(`Failed to load nation players: ${error.message}`)
      }
      loadingNation.value = false
    }

    const selectNation = (nationName) => {
      selectedNationName.value = nationName
      return loadNationPlayers()
    }
    const clearNationSelection = () => selectNation(null)

    // Shows one nation when the URL names it, and otherwise the list of all nations.
    const showDataset = async (datasetId) => {
      sessionStorage.setItem('currentDatasetId', datasetId)
      playerStore.setCurrentDatasetId(datasetId)
      const nation = route.query.nation?.trim() ? route.query.nation : null
      if (nation) {
        overviewRequest++
        nationsData.value = []
        pageLoadingError.value = ''
        pageLoading.value = false
        await selectNation(nation)
      } else {
        clearNationSelection()
        nationsData.value = []
        await loadNations(datasetId)
      }
    }

    onMounted(async () => {
      const datasetId =
        route.params.datasetId ||
        route.query.datasetId ||
        sessionStorage.getItem('currentDatasetId')
      if (!datasetId) {
        pageLoadingError.value =
          'No player dataset ID found. Please upload a file on the main page.'
        pageLoading.value = false
        return
      }
      if (!route.query.datasetId) {
        router.replace({ query: { ...route.query, datasetId } })
      }
      await showDataset(datasetId)
    })

    watch(
      () => route.query.datasetId,
      (datasetId) => {
        // The mount handler adds this query param itself; that dataset is already loading.
        if (datasetId && datasetId !== currentDatasetId.value) showDataset(datasetId)
      }
    )
    watch(
      () => route.query.nation,
      (nation, previous) => {
        if (nation?.trim()) {
          if (nation !== selectedNationName.value) selectNation(nation)
        } else if (previous && route.query.datasetId === currentDatasetId.value) {
          showDataset(currentDatasetId.value) // back to the list
        }
      }
    )

    const filterNationOptions = (val, update) => {
      update(() => {
        const needle = val.toLowerCase()
        nationOptions.value = nationNames.value.filter((name) =>
          name.toLowerCase().includes(needle)
        )
      })
    }

    const currentNationFlagISO = computed(() => {
      if (!selectedNationName.value) return null
      const { nationalityIso } =
        nationPlayers.value.find((player) => player.nationalityIso) ||
        nationsData.value.find((nation) => nation.name === selectedNationName.value) ||
        {}
      return nationalityIso || null
    })

    const handlePlayerSelectedFromNation = (player) => {
      playerForDetailView.value = player
      showPlayerDetailDialog.value = true
    }

    const handleTeamSelected = (teamName) => {
      router.push(`/team-view/${currentDatasetId.value}?team=${encodeURIComponent(teamName)}`)
    }

    const getOverallClass = (overall) => ratingColourClass(overall, 100)
    const getStarClass = (overall, position) => {
      const fill = getStarFill(overall, position)
      return fill === 'full' ? 'filled' : fill
    }

    const copyShareLink = useShareLink()
    const shareDataset = () => copyShareLink(`/nations/${currentDatasetId.value}`)

    return {
      selectedNationName,
      nationOptions,
      filterNationOptions,
      loadNationPlayers,
      clearNationSelection,
      selectNation,
      nationPlayers,
      loadingNation,
      pageLoading,
      pageLoadingError,
      selectedFormationKey: lineup.selectedFormationKey,
      formationOptions: lineup.formationOptions,
      currentFormationLayout: lineup.currentFormationLayout,
      squadComposition: lineup.squadComposition,
      bestNationPlayersForPitch: lineup.starters,
      bestNationAverageOverall: lineup.averageOverall,
      currentNationSectionRatings: lineup.lineRatings,
      calculationMessage: lineup.calculationMessage,
      calculationMessageClass: lineup.calculationMessageClass,
      nationIsGoalkeeperView: lineup.isGoalkeeperView,
      handlePlayerMovedOnPitch: lineup.movePlayer,
      playerForDetailView,
      showPlayerDetailDialog,
      handlePlayerSelectedFromNation,
      getOverallClass,
      getStarClass,
      getSlotDisplayName,
      quasarInstance,
      router,
      detectedCurrencySymbol,
      currentDatasetId,
      shareDataset,
      nationsWithRatings,
      hasMoreNations,
      showAllNations,
      currentNationFlagISO,
      handleTeamSelected,
      nationsData,
    }
  },
}
</script>

<style lang="scss" scoped>
// Local aliases onto the shared token system: geometry/elevation follow
// --radius-*/--shadow-* so they track density/theme without per-component
// dark-mode overrides. Decorative gradients (hero, pitch turf) are
// intentionally left as bespoke hardcoded values — see the tokens.scss
// precedent notes for why decorative/semantic colors stay put.
$border-radius: var(--radius-md);
$border-radius-small: var(--radius-sm);
$card-shadow: var(--shadow-1);
$card-shadow-hover: var(--shadow-2);

// Base Page Layout
.nation-view-page {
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

// Loading States
.loading-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    min-height: 40vh;
    gap: 1.5rem;
    
    .loading-text {
        font-size: 1.1rem;
        color: var(--text-secondary);
        font-weight: 500;
    }
}

// Nation Dashboard
.nation-dashboard {
    display: flex;
    flex-direction: column;
    gap: 2rem;
}

// Nation Hero Section
.nation-hero-section {
    border-radius: $border-radius;
    padding: 3rem;
    color: white;
    position: relative;
    overflow: hidden;
    box-shadow: $card-shadow;
    
    .nation-hero-content {
        position: relative;
        z-index: 1;
        display: flex;
        justify-content: space-between;
        align-items: flex-start;
        gap: 2rem;
        
        @media (max-width: 1200px) {
            flex-direction: column;
            gap: 2rem;
        }
    }
    
    .nation-primary-info {
        display: flex;
        align-items: center;
        gap: 2rem;
        flex: 1;
        
        @media (max-width: 768px) {
            flex-direction: column;
            align-items: flex-start;
            gap: 1rem;
        }
    }
    
    .nation-name-section {
        .nation-name-hero {
            font-size: 3rem;
            font-weight: 800;
            margin: 0 0 0.5rem 0;
            line-height: 1.1;
            text-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
            
            @media (max-width: 768px) {
                font-size: 2.2rem;
            }
        }
        
        .nation-flag-hero {
            display: flex;
            align-items: center;
            gap: 0.75rem;
            font-size: 1.1rem;
            font-weight: 600;
            opacity: 0.9;
            
            .nationality-flag {
                border-radius: 4px;
                box-shadow: 0 1px 3px rgba(0, 0, 0, 0.2);
            }
        }
    }
    
    .star-rating-display {
        display: flex;
        flex-direction: column;
        align-items: center;
        text-align: center;
        background: rgba(255, 255, 255, 0.1);
        border-radius: $border-radius-small;
        padding: 1.5rem;
        backdrop-filter: blur(10px);
        
        .overall-score {
            font-size: 2.5rem;
            font-weight: 800;
            margin-bottom: 0.5rem;
            text-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);
        }
        
        .star-container {
            margin-bottom: 0.5rem;
            
            .star-modern {
                font-size: 1.5rem;
                margin: 0 0.1rem;
                transition: all 0.2s ease;
                
                &.filled {
                    color: #fbbf24;
                    text-shadow: 0 0 10px rgba(251, 191, 36, 0.5);
                }
                
                &.half {
                    background: linear-gradient(90deg, #fbbf24 50%, rgba(255, 255, 255, 0.3) 50%);
                    -webkit-background-clip: text;
                    -webkit-text-fill-color: transparent;
                    background-clip: text;
                }
                
                &.empty {
                    color: rgba(255, 255, 255, 0.3);
                }
            }
        }
        
        .rating-label {
            font-size: 0.9rem;
            font-weight: 600;
            opacity: 0.8;
            text-transform: uppercase;
            letter-spacing: 0.5px;
        }
    }
    
    .performance-metrics {
        .metrics-grid {
            display: grid;
            grid-template-columns: repeat(3, 1fr);
            gap: 1rem;
            
            @media (max-width: 768px) {
                grid-template-columns: 1fr;
                gap: 0.75rem;
            }
            
            .metric-card {
                background: rgba(255, 255, 255, 0.1);
                border-radius: $border-radius-small;
                padding: 1.5rem;
                text-align: center;
                backdrop-filter: blur(10px);
                border: 1px solid rgba(255, 255, 255, 0.2);
                transition: transform 0.2s ease;
                
                &:hover {
                    transform: translateY(-2px);
                }
                
                .metric-icon {
                    font-size: 2rem;
                    margin-bottom: 0.5rem;
                }
                
                .metric-value {
                    font-size: 1.8rem;
                    font-weight: 800;
                    margin-bottom: 0.25rem;
                    text-shadow: 0 1px 2px rgba(0, 0, 0, 0.1);
                }
                
                .metric-label {
                    font-size: 0.9rem;
                    font-weight: 600;
                    opacity: 0.9;
                    text-transform: uppercase;
                    letter-spacing: 0.5px;
                }
            }
        }
    }
}

// Formation & Tactics Layout
.formation-tactics-layout {
    display: flex;
    flex-direction: column;
    gap: 2rem;
    margin-bottom: 2rem;
    
    @media (max-width: 1200px) {
        gap: 1.5rem;
    }
}

.formation-controls-panel {
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
}

// Card hover-lift — background/border/shadow/padding/title come from
// SectionCard itself; this just layers a subtle hover affordance on top.
.formation-card,
.squad-depth-card,
.pitch-card,
.players-table-card,
.nations-overview-card {
    transition: box-shadow 0.3s ease;

    &:hover {
        box-shadow: $card-shadow-hover;
    }
}

.card-subtitle {
    font-size: 0.95rem;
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
        
        .q-field__control {
            border-radius: $border-radius-small;
        }
    }
    
    .calculation-banner {
        border-radius: $border-radius-small;
        border: none;
        font-weight: 500;
    }

    @media (max-width: 768px) {
        grid-template-columns: 1fr;
    }
}

// Squad Depth Grid
.squad-depth-card {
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

                .player-count {
                    font-size: 0.75rem;
                    color: var(--text-secondary);
                    background: var(--surface-border);
                    padding: 0.2rem 0.5rem;
                    border-radius: 12px;
                }
            }

            .depth-players-modern {
                display: flex;
                flex-direction: column;
                gap: 0.5rem;

                .player-card-mini {
                    display: grid;
                    grid-template-columns: auto 1fr auto;
                    gap: 0.5rem;
                    align-items: center;
                    padding: 0.5rem;
                    background: var(--surface-card);
                    border-radius: $border-radius-small;
                    cursor: pointer;
                    transition: all 0.2s ease;
                    border: 1px solid var(--surface-border);

                    // "Starter" indicator is a semantic success color, kept
                    // hardcoded like the rating-tier palette elsewhere.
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

// Nations Overview Card specific styles
.nations-overview-card {
    .modern-filter-section {
        margin-bottom: 2rem;
        
        .nation-select {
            .q-field__control {
                border-radius: $border-radius-small;
            }
        }
    }
    
    // NEW: Calculation Progress Section
    .calculation-progress-section {
        margin-bottom: 2rem;
        padding: 1.5rem;
        background: var(--accent-soft);
        border-radius: $border-radius-small;
        border: 1px solid var(--accent-soft-strong);

        .progress-header {
            display: flex;
            justify-content: space-between;
            align-items: center;
            margin-bottom: 1rem;

            .progress-title {
                display: flex;
                align-items: center;
                font-weight: 600;
                color: var(--accent);
                font-size: 1rem;
            }

            .progress-stats {
                font-size: 0.9rem;
                font-weight: 500;
                color: var(--text-secondary);
                background: var(--surface-card);
                padding: 0.25rem 0.75rem;
                border-radius: 15px;
            }
        }

        .progress-bar {
            height: 8px;
            border-radius: 4px;
            margin-bottom: 0.75rem;

            &.progress-bar-dark {
                .q-linear-progress__track {
                    background: rgba(255, 255, 255, 0.1);
                }
            }
        }

        .progress-description {
            font-size: 0.85rem;
            color: var(--text-secondary);
            text-align: center;
            font-style: italic;
        }
    }

    .nations-list {
        .nation-row {
            display: grid;
            grid-template-columns: auto 1fr auto auto;
            gap: var(--density-gap);
            align-items: center;
            padding: var(--density-cell-padding);
            border-radius: $border-radius-small;
            cursor: pointer;
            transition: all 0.2s ease;
            border: 1px solid var(--surface-border);
            margin-bottom: var(--density-gap);

            &.calculating {
                background: var(--accent-soft);
                border-color: var(--accent-soft-strong);
            }

            &:hover {
                transform: translateY(-1px);
                box-shadow: var(--shadow-2);
                background: var(--accent-soft);
            }

            .nation-flag-container {
                display: flex;
                align-items: center;
                justify-content: center;
                width: 32px;

                .nationality-flag {
                    border-radius: 4px;
                    box-shadow: var(--shadow-1);
                }
            }

            .nation-info {
                .nation-name {
                    font-weight: 700;
                    font-size: 1rem;
                    color: var(--text-primary);
                }

                .player-count {
                    font-size: 0.85rem;
                    color: var(--text-secondary);
                    margin-top: 0.2rem;
                }
            }

            .nation-section-ratings {
                // NEW: Calculating state styles
                .calculating-ratings {
                    display: flex;
                    align-items: center;
                    gap: 0.5rem;

                    .calculating-text {
                        font-size: 0.85rem;
                        color: var(--accent);
                        font-weight: 500;
                    }
                }

                // NEW: Pending state styles
                .pending-calculation {
                    display: flex;
                    align-items: center;
                    color: var(--text-muted);
                    font-size: 0.85rem;

                    .pending-text {
                        font-style: italic;
                    }
                }

                .section-ratings-large {
                    display: flex;
                    gap: 0.5rem;

                    .section-rating-large {
                        display: flex;
                        flex-direction: column;
                        align-items: center;

                        .section-label-large {
                            font-size: 0.7rem;
                            font-weight: 600;
                            text-transform: uppercase;
                            letter-spacing: 0.5px;
                            margin-bottom: 0.2rem;
                        }

                        .section-value-large {
                            font-size: 0.8rem;
                            font-weight: 700;
                            padding: 0.2rem 0.4rem;
                            border-radius: 4px;
                            min-width: 24px;
                            text-align: center;
                        }
                    }
                }

                .no-rating-message {
                    font-size: 0.8rem;
                    color: var(--text-muted);
                    font-style: italic;
                }
            }

            .nation-overall {
                text-align: center;

                .nation-rating {
                    // NEW: Calculating state styles
                    .calculating-overall {
                        display: flex;
                        justify-content: center;
                        align-items: center;
                        min-height: 2rem;
                    }

                    // NEW: Pending state styles
                    .pending-overall {
                        display: flex;
                        flex-direction: column;
                        align-items: center;
                        gap: 0.25rem;
                        color: var(--text-muted);

                        .pending-stars {
                            font-size: 0.8rem;
                            font-style: italic;
                        }
                    }

                    .highest-overall-large {
                        font-size: 0.9rem;
                        font-weight: 700;
                        margin-bottom: 0.3rem;
                    }

                    // Star colors are decorative/semantic (gold = filled),
                    // same precedent as the rating-tier palette.
                    .star-rating-large {
                        .star-large {
                            font-size: 0.8rem;
                            margin: 0 0.05rem;

                            &.filled {
                                color: #fbbf24;
                            }

                            &.half {
                                color: #fbbf24;
                                opacity: 0.5;
                            }

                            &.empty {
                                color: var(--text-muted);
                            }
                        }
                    }
                }
            }
        }
    }

    .show-more-btn {
        font-weight: 500;
        border-radius: $border-radius-small;
        padding: 0.75rem 2rem;
        transition: all 0.2s ease;

        &:hover {
            transform: translateY(-1px);
            box-shadow: var(--shadow-1);
        }
    }
}

// Overall Class Colors come from the global rating-tier palette in
// src/css/app.scss (.excellent/.very-good/.good/.average/.below-average/.poor
// alias .rating-tier-6…1) so all pages share one rating color language.

// Responsive Design
@media (max-width: 1200px) {
    .formation-tactics-layout {
        grid-template-columns: 1fr;
        gap: 1.5rem;
    }
    
    .formation-controls-panel {
        gap: 1.5rem;
    }
}

@media (max-width: 768px) {
    .nation-dashboard {
        gap: 1.5rem;
    }
    
    .nation-hero-section {
        padding: 2rem;
    }
    
    .performance-metrics .metrics-grid {
        grid-template-columns: 1fr;
        gap: 0.75rem;
    }
    
    .squad-depth-grid {
        grid-template-columns: 1fr !important;
        gap: 0.75rem !important;
    }
    
    .nations-list .nation-row {
        grid-template-columns: auto 1fr auto;
        gap: 0.75rem;
        
        .nation-section-ratings {
            display: none;
        }
    }
}
</style>
