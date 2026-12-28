<template>
    <q-page class="team-view-page">
        <div class="page-container">
            <PageHeader
                v-if="!selectedTeamName || pageLoadingError"
                title="Team View"
                subtitle="A team's best XI, squad depth and players."
                icon="groups"
            >
                <template #actions>
                    <q-btn
                        v-if="!pageLoadingError && currentDatasetId"
                        outline
                        no-caps
                        color="primary"
                        icon="share"
                        label="Share dataset"
                        @click="shareDataset"
                    />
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
                
                <SectionCard class="team-pane">
                    <div class="team-pane__top">
                        <div class="team-identity">
                            <TeamLogo :team-name="selectedTeamName" :size="72" />
                            <div class="team-identity__text">
                                <h1 class="team-name">{{ selectedTeamName }}</h1>
                                <div v-if="teamDivision" class="team-division">{{ teamDivision }}</div>
                            </div>
                        </div>

                        <div v-if="ratings.length" class="team-ratings">
                            <div v-for="rating in ratings" :key="rating.label" class="team-rating">
                                <div class="team-rating__label">{{ rating.label }}</div>
                                <div class="team-rating__value" :class="getOverallClass(rating.value)">{{ rating.value }}</div>
                                <StarRating :stars="getStarRating(rating.value)" :show-label="false" />
                            </div>
                        </div>

                        <q-btn
                            v-if="currentDatasetId"
                            outline
                            no-caps
                            color="primary"
                            icon="share"
                            label="Share dataset"
                            @click="shareDataset"
                        />
                    </div>
                </SectionCard>

                <EmptyState
                    v-if="!teamPlayers.length"
                    icon="person_off"
                    title="No Players Found"
                    :description="calculationMessage"
                />

                <template v-else>
                    <q-tabs v-model="view" class="view-tabs" align="left" no-caps active-color="primary" indicator-color="primary">
                        <q-tab name="overview" icon="dashboard" label="Overview" />
                        <q-tab name="lineup" icon="stadium" label="Lineup and depth" />
                        <q-tab name="squad" icon="groups" :label="`Squad (${teamPlayers.length})`" />
                    </q-tabs>

                    <template v-if="view === 'overview'">
                        <div class="overview">
                            <SectionCard title="Best XI" icon="stadium">
                                <template #actions>
                                    <q-btn outline dense no-caps color="primary" class="q-px-sm" label="Edit lineup" @click="view = 'lineup'" />
                                </template>
                                <p class="card-note">{{ selectedFormationKey ? formationName : calculationMessage }}</p>
                                <PitchDisplay
                                    v-if="selectedFormationKey"
                                    class="overview-pitch"
                                    :formation="currentFormationLayout"
                                    :players="bestTeamPlayersForPitch"
                                    disable-drag
                                    @player-click="handlePlayerSelectedFromTeam"
                                />
                            </SectionCard>

                            <SectionCard title="Standout players" icon="star">
                                <div class="standouts">
                                    <figure v-for="standout in standouts" :key="standout.edition" class="standout">
                                        <PlayerCards
                                            interactive
                                            :player="standout.card"
                                            :edition="standout.edition"
                                            :position-override="getDisplayPosition(standout.card)"
                                            :dataset-id="currentDatasetId"
                                            :currency-symbol="detectedCurrencySymbol"
                                            :aria-label="`${standout.label}: ${standout.player.name}`"
                                            @click="handlePlayerSelectedFromTeam(standout.player)"
                                        />
                                        <figcaption>
                                            <div class="standout__label">{{ standout.label }}</div>
                                            <div class="standout__value">{{ standout.value }}</div>
                                            <div class="standout__detail">{{ standout.detail }}</div>
                                        </figcaption>
                                    </figure>
                                </div>
                            </SectionCard>
                        </div>

                        <SectionCard v-if="depth.length" title="Depth by position" icon="groups_3">
                            <p class="card-note">The starter's rating, then the next best option's.</p>
                            <div class="cover-grid">
                                <div v-for="slot in depth" :key="slot.id" class="cover" :class="slot.alert">
                                    <div class="depth-header">
                                        <span class="depth-name">{{ slot.name }}</span>
                                        <span class="depth-count" :class="slot.alert">{{ slot.countLabel }}</span>
                                    </div>
                                    <div class="cover__ratings">
                                        <template v-if="slot.entries.length">
                                            <span class="rating-chip" :class="getOverallClass(slot.entries[0].overallInRole)">{{ slot.entries[0].overallInRole }}</span>
                                            then
                                            <span v-if="slot.entries[1]" class="rating-chip" :class="getOverallClass(slot.entries[1].overallInRole)">{{ slot.entries[1].overallInRole }}</span>
                                            <template v-else>nobody</template>
                                        </template>
                                        <template v-else>No suitable players</template>
                                    </div>
                                    <q-btn v-if="slot.alert" outline dense no-caps size="sm" icon="person_add" label="Recommend signing" @click="openRecommendSigning(slot)" />
                                </div>
                            </div>
                        </SectionCard>
                    </template>

                    <SectionCard v-else-if="view === 'lineup'">
                        <div class="formation-controls">
                            <q-select
                                v-model="selectedFormationKey"
                                :options="formationOptions"
                                label="Formation"
                                outlined
                                dense
                                emit-value
                                map-options
                                class="formation-select"
                            />
                            <p class="formation-message" role="status">{{ calculationMessage }}</p>
                            <q-btn v-if="lineupMoved" outline no-caps color="primary" icon="restart_alt" label="Reset to best XI" @click="resetLineup" />
                        </div>

                        <div v-if="selectedFormationKey" class="lineup">
                            <PitchDisplay
                                class="lineup-pitch"
                                :formation="currentFormationLayout"
                                :players="bestTeamPlayersForPitch"
                                display-mode="cards"
                                :currency-symbol="detectedCurrencySymbol"
                                :dataset-id="currentDatasetId"
                                @player-click="handlePlayerSelectedFromTeam"
                                @player-moved="handlePlayerMovedOnPitch"
                            />

                            <div class="depth-grid">
                                <section v-for="slot in depth" :key="slot.id" class="depth-slot" :class="slot.alert">
                                    <header class="depth-header">
                                        <h3 class="depth-name">{{ slot.name }}</h3>
                                        <span class="depth-count" :class="slot.alert">{{ slot.countLabel }}</span>
                                    </header>
                                    <ol v-if="slot.entries.length" class="depth-players">
                                        <li v-for="(entry, index) in slot.entries" :key="entry.player.uid ?? entry.player.name">
                                            <button type="button" class="depth-player" @click="handlePlayerSelectedFromTeam(entry.player)">
                                                <span class="depth-player__rank">{{ index + 1 }}</span>
                                                <span class="depth-player__text">
                                                    <span class="depth-player__name">{{ entry.player.name }}</span>
                                                    <span class="depth-player__positions">{{ entry.player.shortPositions?.slice(0, 2).join(', ') || 'N/A' }}</span>
                                                </span>
                                                <span class="rating-chip" :class="getOverallClass(entry.overallInRole)">{{ entry.overallInRole }}</span>
                                            </button>
                                        </li>
                                    </ol>
                                    <p v-else class="card-note">No suitable players</p>
                                    <q-btn v-if="slot.alert" outline dense no-caps size="sm" icon="person_add" label="Recommend signing" class="full-width" @click="openRecommendSigning(slot)" />
                                </section>
                            </div>
                        </div>
                    </SectionCard>

                    <SectionCard v-else :title="`Squad (${teamPlayers.length})`" icon="groups">
                        <PlayerDataTable
                            ref="playerTable"
                            :players="teamPlayers"
                            :exclude-columns="['club']"
                            :is-goalkeeper-view="teamIsGoalkeeperView"
                            :currency-symbol="detectedCurrencySymbol"
                            :dataset-id="currentDatasetId"
                            @player-selected="handlePlayerSelectedFromTeam"
                            @team-selected="handleTeamSelected"
                        />
                    </SectionCard>
                </template>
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
            :open-beside="openBeside"
            :show="showPlayerDetailDialog"
            @close="showPlayerDetailDialog = false"
            :currency-symbol="detectedCurrencySymbol"
        />
    </q-page>
</template>

<script>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import EmptyState from '../components/layout/EmptyState.vue'
import PageHeader from '../components/layout/PageHeader.vue'
import SectionCard from '../components/layout/SectionCard.vue'
import PitchDisplay from '../components/PitchDisplay.vue'
import PlayerCards from '../components/PlayerCards.vue'
import PlayerDataTable from '../components/PlayerDataTable.vue'
import StarRating from '../components/StarRating.vue'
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
import { getStarRating } from '../utils/starRating'

// Currency utils are not directly used here for formatting,
// but PlayerDataTable and PlayerDetailDialog will use them with the passed symbol.

export default {
  name: 'TeamViewPage',
  components: {
    PlayerDataTable,
    PlayerDetailDialog,
    PitchDisplay,
    PlayerCards,
    StarRating,
    TeamLogo,
    PageHeader,
    SectionCard,
    EmptyState,
  },
  setup() {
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

    const view = ref('overview') // or 'lineup' or 'squad'
    const playerTable = ref(null)

    const playerForDetailView = ref(null)
    const showPlayerDetailDialog = ref(false)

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

    const ratings = computed(() => {
      const { attRating, midRating, defRating } = lineup.lineRatings.value
      return [
        { label: 'Overall', value: lineup.averageOverall.value },
        { label: 'Attack', value: attRating },
        { label: 'Midfield', value: midRating },
        { label: 'Defence', value: defRating },
      ].filter(({ value }) => value > 0)
    })

    const formationName = computed(
      () =>
        lineup.formationOptions.find(({ value }) => value === lineup.selectedFormationKey.value)
          ?.label
    )

    const handlePlayerSelectedFromTeam = (player) => {
      playerForDetailView.value = player
      showPlayerDetailDialog.value = true
    }

    // For the arrow keys of the player dialog: the squad table's own order while it is shown,
    // and otherwise the squad from best to worst.
    const openBeside = (step) => {
      const current = playerForDetailView.value
      if (playerTable.value) {
        playerTable.value.openBeside(current, step)
        return
      }
      const uidOf = (player) => String(player.uid ?? player.UID ?? player.name)
      const squad = [...teamPlayers.value].sort((a, b) => getOverallValue(b) - getOverallValue(a))
      const index = squad.findIndex((player) => uidOf(player) === uidOf(current))
      const beside = index === -1 ? null : squad[index + step]
      if (beside) playerForDetailView.value = beside
    }

    // The options in each slot of the formation, flagged when fewer than two can play there.
    const depth = computed(() => {
      const slots = lineup.currentFormationLayout.value.flatMap((row) => row.positions)
      return slots.map((slot) => {
        const entries = lineup.squadComposition.value[slot.id] ?? []
        const count = entries.length
        return {
          ...slot,
          name: getSlotDisplayName(slot, slots),
          entries,
          countLabel: count === 0 ? 'No cover' : count === 1 ? '1 player' : `${count} players`,
          alert: { 0: 'is-critical', 1: 'is-thin' }[count] ?? '',
        }
      })
    })

    // The Scouting page compares the market with this team in the thin position.
    const openRecommendSigning = (slot) => {
      router.push({
        path: `/scouting/${currentDatasetId.value}`,
        query: { position: getSlotExactPositions(slot.role)[0], team: selectedTeamName.value },
      })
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

    // Three special cards. A card shows a boosted player, and its caption the real figures.
    const standouts = computed(() => {
      const squad = teamPlayers.value
      if (!squad.length) return []
      const best = (players, scoreOf) =>
        players.reduce((prev, curr) => (scoreOf(curr) > scoreOf(prev) ? curr : prev))
      const ageOf = (player) => Number(player.age ?? player.Age ?? 0)
      const averageRatingOf = (player) => Number(player['Av Rat'] ?? player.avRat ?? 0) || 0

      const highest = best(squad, getOverallValue)

      const regulars = squad.filter((p) => Number(p.Apps ?? p.apps ?? p.Ap ?? 0) >= 10)
      const oldest = best(regulars.length ? regulars : squad, ageOf)

      const rated = squad.filter((p) => averageRatingOf(p) > 0)
      const byOverall = [...squad].sort((a, b) => getOverallValue(b) - getOverallValue(a))
      const performer = rated.length ? best(rated, averageRatingOf) : (byOverall[1] ?? byOverall[0])
      const averageRating = averageRatingOf(performer)

      return [
        {
          edition: 'icon',
          label: 'Highest rating',
          player: highest,
          card: { ...createPrestigePlayer(highest, 10, 85), isIcon: true },
          value: getOverallValue(highest),
          detail: 'overall',
        },
        {
          edition: 'hero',
          label: 'Old but gold',
          player: oldest,
          card: createPrestigePlayer(oldest, 8),
          value: getOverallValue(oldest),
          detail: `overall at age ${ageOf(oldest)}`,
        },
        {
          edition: 'motm',
          label: 'Top performer',
          player: performer,
          card: createPrestigePlayer(performer, 5),
          value: averageRating > 0 ? averageRating.toFixed(2) : getOverallValue(performer),
          detail: averageRating > 0 ? 'average rating' : 'overall',
        },
      ]
    })

    return {
      view,
      playerTable,
      ratings,
      formationName,
      depth,
      standouts,
      openBeside,
      lineupMoved: lineup.isMoved,
      resetLineup: lineup.reset,
      getStarRating,
      selectedTeamName,
      teamPlayers,
      loadingTeam,
      pageLoading,
      pageLoadingError,
      selectedFormationKey: lineup.selectedFormationKey,
      formationOptions: lineup.formationOptions,
      currentFormationLayout: lineup.currentFormationLayout,
      bestTeamPlayersForPitch: lineup.starters,
      calculationMessage: lineup.calculationMessage,
      playerForDetailView,
      showPlayerDetailDialog,
      handlePlayerSelectedFromTeam,
      handleTeamSelected,
      openRecommendSigning,
      teamIsGoalkeeperView: lineup.isGoalkeeperView,
      teamDivision,
      getOverallClass,
      handlePlayerMovedOnPitch: lineup.movePlayer,
      router,
      detectedCurrencySymbol, // Expose currency symbol
      currentDatasetId,
      shareDataset,
      getDisplayPosition,
    }
  },
}
</script>

<style lang="scss" scoped>
.team-view-page {
    background: var(--surface-page);
}

.page-container {
    // As wide as My Team: the squad table has as many columns as the Players page.
    max-width: max(var(--content-max-width), 1600px);
    margin: 0 auto;
    padding: var(--page-gutter);

    @media (max-width: 768px) {
        padding: var(--page-gutter-sm);
    }
}

.loading-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 1rem;
    min-height: 40vh;
    color: var(--text-secondary);
}

.team-dashboard {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--section-gap);
}

.team-pane__top {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 1.5rem 3rem;
}

.team-identity {
    display: flex;
    align-items: center;
    gap: 1rem;
    flex: 1 1 280px;
    min-width: 0;

    &__text {
        min-width: 0;
    }
}

.team-name {
    margin: 0;
    font-size: 1.75rem;
    font-weight: 700;
    line-height: 1.2;
    letter-spacing: normal;
    overflow-wrap: anywhere;
}

.team-division {
    color: var(--text-secondary);
}

.team-ratings {
    display: flex;
    flex-wrap: wrap;
    gap: 1rem 1.5rem;
}

.team-rating {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.3rem;

    &__label {
        font-size: 0.8rem;
        color: var(--text-secondary);
    }

    &__value {
        min-width: 3.25rem;
        padding: 0.3rem 0.6rem;
        border-radius: var(--radius-sm);
        font-size: 1.4rem;
        font-weight: 700;
        line-height: 1.2;
        text-align: center;
    }
}

.view-tabs {
    border-bottom: 1px solid var(--surface-border);
}

.card-note {
    margin: 0 0 0.75rem;
    color: var(--text-secondary);
}

.overview {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.5fr);
    gap: var(--section-gap);

    @media (max-width: 1100px) {
        grid-template-columns: minmax(0, 1fr);
    }
}

.overview-pitch {
    max-width: none;
    aspect-ratio: auto;
    min-height: 520px;
    margin: 0;
    // The turf of the lineup pitch, which is dark in both themes, so its text is always light.
    border-color: rgba(255, 255, 255, 0.36);
    background: linear-gradient(120deg, #073b3d 0%, #0b5a4f 54%, #456236 100%);

    :deep(.position-label),
    :deep(.player-name-label),
    :deep(.player-best-role-label) {
        color: #fff;
    }

    :deep(.player-name-label) {
        font-size: 0.75rem;
    }
}

.standouts {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 1rem;
}

.standout {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.75rem;
    min-width: 0;
    margin: 0;
    text-align: center;

    :deep(.fm-player-card) {
        width: 100%;
        max-width: 250px;
    }

    &__label,
    &__detail {
        font-size: 0.8rem;
        color: var(--text-secondary);
    }

    &__value {
        font-size: 1.6rem;
        font-weight: 700;
        line-height: 1.2;
        font-variant-numeric: tabular-nums;
    }
}

.rating-chip {
    display: inline-block;
    min-width: 2rem;
    padding: 0.1rem 0.35rem;
    border-radius: 6px;
    font-weight: 700;
    text-align: center;
}

.cover-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(172px, 1fr));
    gap: 0.5rem;
}

.cover,
.depth-slot {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    min-width: 0;
    padding: 0.65rem 0.75rem;
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-md);

    &.is-thin {
        border-color: var(--q-warning);
    }

    &.is-critical {
        border-color: var(--q-negative);
    }
}

.cover__ratings {
    color: var(--text-secondary);
}

.depth-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
}

.depth-name {
    margin: 0;
    font-size: 0.9rem;
    font-weight: 700;
    line-height: 1.4;
    letter-spacing: normal;
}

.depth-count {
    padding: 0.05rem 0.5rem;
    border-radius: 999px;
    background: var(--surface-raised);
    font-size: 0.75rem;
    font-weight: 600;
    white-space: nowrap;

    &.is-thin {
        background: color-mix(in srgb, var(--q-warning) 24%, transparent);
    }

    &.is-critical {
        background: color-mix(in srgb, var(--q-negative) 24%, transparent);
    }
}

.formation-controls {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.75rem 1rem;
    margin-bottom: 1rem;
}

.formation-select {
    flex: 0 1 320px;
    min-width: min(240px, 100%);
}

.formation-message {
    flex: 1 1 240px;
    margin: 0;
    color: var(--text-secondary);
}

.lineup {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 460px);
    gap: 1rem;
    align-items: start;

    @media (max-width: 1300px) {
        grid-template-columns: minmax(0, 1fr);
    }
}

.lineup-pitch {
    // A card is 1.7 times as tall as it is wide, and a row a little taller than a card.
    --card-width: 112px;

    max-width: none;
    min-height: 0;
    margin: 0;
    padding: 12px 6px;

    :deep(.formation-row),
    :deep(.player-slot) {
        min-height: calc(var(--card-width) * 1.75);
    }

    :deep(.player-card-slot) {
        width: min(var(--card-width), 100%);
    }

    :deep(.empty-card-slot) {
        width: min(var(--card-width), 100%);
        height: calc(var(--card-width) * 1.4);
    }

    @media (max-width: 700px) {
        --card-width: 72px;

        padding: 8px 2px;
    }
}

.depth-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(200px, 100%), 1fr));
    gap: 0.75rem;
}

.depth-players {
    margin: 0;
    padding: 0;
    list-style: none;
}

.depth-player {
    display: grid;
    grid-template-columns: 1rem minmax(0, 1fr) auto;
    align-items: center;
    gap: 0.4rem;
    width: 100%;
    padding: 0.3rem 0.25rem;
    border: 0;
    border-radius: 6px;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;

    &:hover {
        background: var(--accent-soft);
    }

    &:focus-visible {
        outline: 2px solid var(--accent);
    }

    &__rank,
    &__positions {
        font-size: 0.75rem;
        color: var(--text-secondary);
    }

    &__text {
        display: flex;
        flex-direction: column;
        min-width: 0;
        line-height: 1.3;
    }

    &__name {
        overflow: hidden;
        font-size: 0.85rem;
        font-weight: 600;
        text-overflow: ellipsis;
        white-space: nowrap;
    }
}
</style>
