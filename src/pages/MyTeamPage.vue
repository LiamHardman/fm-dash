<template>
    <q-page class="my-team-page">
        <div class="page-container">
            <PageHeader title="My Team" subtitle="Your club at a glance." icon="sports_soccer">
                <template v-if="team" #actions>
                    <q-btn
                        flat
                        no-caps
                        color="primary"
                        icon="edit"
                        label="Change club"
                        :loading="openingPicker"
                        :disable="importing"
                        @click="openClubPicker"
                    />
                    <q-btn
                        outline
                        no-caps
                        color="primary"
                        icon="stadium"
                        label="Tactics & best XI"
                        :to="teamViewLink(team.club)"
                    />
                    <q-btn
                        unelevated
                        no-caps
                        color="primary"
                        icon="groups"
                        label="All players"
                        :disable="importing"
                        :to="`/dataset/${datasetId}`"
                    />
                </template>
            </PageHeader>

            <q-banner v-if="importing && team" class="import-banner q-mb-md" rounded>
                <template #avatar>
                    <q-spinner color="primary" size="1.5em" />
                </template>
                Showing your squad while the rest of your save imports. Season statistics fill in,
                and the rest of the database opens up, when it finishes.
            </q-banner>

            <div v-if="loading" class="loading-state" role="status">
                <q-spinner-dots color="primary" size="3em" />
                <div>Loading your team…</div>
            </div>

            <EmptyState
                v-else-if="errorMessage"
                icon="error"
                title="Couldn't load your team"
                :description="errorMessage"
            >
                <template #actions>
                    <q-btn unelevated no-caps color="primary" label="Try again" @click="loadTeam" />
                    <q-btn flat no-caps color="primary" label="Choose another club" :loading="openingPicker" @click="openClubPicker" />
                </template>
            </EmptyState>

            <EmptyState
                v-else-if="!team"
                icon="shield"
                title="Which club do you manage?"
                description="No managed club is set for this dataset. Choose one to see its ratings, value and squad here."
            >
                <template #actions>
                    <q-btn unelevated no-caps color="primary" label="Choose your club" :loading="openingPicker" @click="openClubPicker" />
                </template>
            </EmptyState>

            <template v-else>
                <SectionCard class="team-pane">
                    <div class="team-pane__top">
                        <div class="team-identity">
                            <TeamLogo :team-name="team.club" :size="72" />
                            <div class="team-identity__text">
                                <h2 class="team-name">{{ team.club }}</h2>
                                <div class="team-division">{{ team.division || 'Division unknown' }}</div>
                            </div>
                        </div>

                        <div class="team-value">
                            <div class="team-value__amount">{{ money(totals.totalValue) }}</div>
                            <div class="figure-label">Total squad value</div>
                        </div>

                        <div v-if="ratings" class="team-ratings">
                            <div v-for="rating in ratings" :key="rating.label" class="team-rating">
                                <div class="figure-label">{{ rating.label }}</div>
                                <div class="team-rating__value" :class="getOverallClass(rating.value)">{{ rating.value }}</div>
                                <StarRating :stars="getStarRating(rating.value)" :show-label="false" />
                            </div>
                        </div>
                        <div v-else class="ratings-missing">
                            Not enough players to rate this squad (11 needed).
                        </div>
                    </div>

                    <dl class="team-figures">
                        <div><dt class="figure-label">Players</dt><dd>{{ totals.size }}</dd></div>
                        <div v-if="totals.averageAge"><dt class="figure-label">Average age</dt><dd>{{ totals.averageAge.toFixed(1) }}</dd></div>
                        <div v-if="totals.wageBill"><dt class="figure-label">Wage bill</dt><dd>{{ money(totals.wageBill) }} p/w</dd></div>
                    </dl>
                </SectionCard>

                <q-tabs v-model="view" class="view-tabs" align="left" no-caps active-color="primary" indicator-color="primary">
                    <q-tab name="overview" icon="dashboard" label="Overview" />
                    <q-tab name="matchday" icon="event" label="Matchday" />
                </q-tabs>

                <MatchdayPanel
                    v-if="view === 'matchday'"
                    :players="players"
                    :currency-symbol="currencySymbol"
                    :dataset-id="datasetId"
                    @player-click="openPlayer"
                />

                <template v-else>
                    <div v-if="leaders.length || fromSave" class="insights">
                        <SectionCard title="Season leaders" icon="leaderboard">
                            <q-list v-if="leaders.length" dense>
                                <q-item
                                    v-for="leader in leaders"
                                    :key="leader.key"
                                    clickable
                                    class="insight-row"
                                    @click="openPlayer(leader.player)"
                                >
                                    <q-item-section>
                                        <q-item-label>{{ leader.player.name }}</q-item-label>
                                        <q-item-label caption>{{ leader.label }}</q-item-label>
                                    </q-item-section>
                                    <q-item-section side class="insight-value">{{ leader.value }}</q-item-section>
                                </q-item>
                            </q-list>
                            <p v-else class="insight-empty">Nobody has played this season yet.</p>
                        </SectionCard>

                        <SectionCard v-if="fromSave" title="Availability" icon="medical_services">
                            <div v-for="group in availability" :key="group.code" class="availability-group">
                                <div class="figure-label">
                                    <q-icon :name="group.icon" :color="group.color" />
                                    {{ group.label }} ({{ group.players.length }})
                                </div>
                                <div class="availability-players">
                                    <q-chip
                                        v-for="player in group.players"
                                        :key="player.uid"
                                        clickable
                                        dense
                                        outline
                                        @click="openPlayer(player)"
                                    >
                                        {{ player.name }}
                                    </q-chip>
                                </div>
                            </div>
                            <p v-if="!availability.length" class="insight-empty">No injuries, and nobody is listed for loan.</p>
                        </SectionCard>

                        <SectionCard v-if="contractsKnown" title="Contracts ending within 12 months" icon="event_busy">
                            <q-list v-if="expiring.length" dense class="contract-list">
                                <q-item
                                    v-for="player in expiring"
                                    :key="player.uid"
                                    clickable
                                    class="insight-row"
                                    @click="openPlayer(player)"
                                >
                                    <q-item-section>
                                        <q-item-label>{{ player.name }}</q-item-label>
                                        <q-item-label caption>{{ player.age }} · {{ player.position }}</q-item-label>
                                    </q-item-section>
                                    <q-item-section side class="insight-value">
                                        {{ contractDate(player.contractEnd) }}
                                        <span class="contract-left">{{ timeLeft(player.contractDays) }}</span>
                                    </q-item-section>
                                </q-item>
                            </q-list>
                            <p v-else class="insight-empty">No contracts end in the next 12 months.</p>
                        </SectionCard>

                        <SectionCard v-if="showProspects" title="Top prospects" icon="trending_up">
                            <q-list v-if="prospects.length" dense>
                                <q-item
                                    v-for="player in prospects"
                                    :key="player.uid"
                                    clickable
                                    class="insight-row"
                                    @click="openPlayer(player)"
                                >
                                    <q-item-section>
                                        <q-item-label>{{ player.name }}</q-item-label>
                                        <q-item-label caption>{{ player.age }} · {{ player.position }}</q-item-label>
                                    </q-item-section>
                                    <q-item-section side class="insight-value">PA {{ player.pa }}</q-item-section>
                                </q-item>
                            </q-list>
                            <p v-else class="insight-empty">No players aged {{ PROSPECT_MAX_AGE }} or under have room to grow.</p>
                        </SectionCard>
                    </div>

                    <SectionCard :title="`Squad (${squadShown.length})`" icon="groups" class="squad-card">
                        <template v-if="teams" #actions>
                            <q-btn-toggle
                                v-model="squadFilter"
                                no-caps
                                unelevated
                                toggle-color="primary"
                                aria-label="Team"
                                :options="[
                                    { label: `All (${players.length})`, value: 'all' },
                                    { label: `First team (${teams.firstTeam.length})`, value: 'firstTeam' },
                                    { label: `Youth & reserves (${teams.others.length})`, value: 'others' },
                                ]"
                            />
                        </template>
                        <PlayerDataTable
                            :players="squadShown"
                            :currency-symbol="currencySymbol"
                            :dataset-id="datasetId"
                            @player-selected="openPlayer"
                            @team-selected="(club) => router.push(teamViewLink(club))"
                        />
                    </SectionCard>
                </template>
            </template>
        </div>

        <PlayerDetailDialog
            :player="selectedPlayer"
            :show="showPlayer"
            :currency-symbol="currencySymbol"
            :dataset-id="datasetId"
            @close="showPlayer = false"
        />
        <ManagedTeamDialog
            :show="showClubPicker"
            :dataset-id="datasetId"
            :clubs="playerStore.uniqueClubs"
            :players="playerStore.allPlayers"
            :initial-club="managedClub?.club ?? ''"
            :initial-division="managedClub?.division ?? ''"
            @close="showClubPicker = false"
            @skip="showClubPicker = false"
            @saved="onClubSaved"
        />
    </q-page>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import EmptyState from '../components/layout/EmptyState.vue'
import PageHeader from '../components/layout/PageHeader.vue'
import SectionCard from '../components/layout/SectionCard.vue'
import ManagedTeamDialog from '../components/ManagedTeamDialog.vue'
import MatchdayPanel from '../components/MatchdayPanel.vue'
import PlayerDataTable from '../components/PlayerDataTable.vue'
import PlayerDetailDialog from '../components/PlayerDetailDialog.vue'
import StarRating from '../components/StarRating.vue'
import TeamLogo from '../components/TeamLogo.vue'
import { fetchTeamData } from '../services/playerService'
import { usePlayerStore } from '../stores/playerStore'
import { useSaveImportStore } from '../stores/saveImportStore'
import { useUiStore } from '../stores/uiStore'
import { apiUrl } from '../utils/apiEndpoint'
import { caSourceOf } from '../utils/caSource'
import { getUnifiedRatingClass } from '../utils/colourSets'
import { formatCurrency } from '../utils/currencyUtils'
import {
  expiringContracts,
  hasContractDates,
  PROSPECT_MAX_AGE,
  seasonLeaders,
  squadAvailability,
  squadByTeam,
  squadTotals,
  topProspects,
} from '../utils/squadSummary'
import { getStarRating } from '../utils/starRating'

export default {
  name: 'MyTeamPage',
  components: {
    EmptyState,
    ManagedTeamDialog,
    MatchdayPanel,
    PageHeader,
    PlayerDataTable,
    PlayerDetailDialog,
    SectionCard,
    StarRating,
    TeamLogo,
  },
  props: {
    datasetId: { type: String, required: true },
  },
  setup(props) {
    const $q = useQuasar()
    const router = useRouter()
    const playerStore = usePlayerStore()
    const uiStore = useUiStore()
    const saveImport = useSaveImportStore()
    // True while this dataset holds only the managed club's squad (a save import in progress).
    const importing = computed(() => saveImport.partial && saveImport.datasetId === props.datasetId)

    const loading = ref(true)
    const errorMessage = ref('')
    const managedClub = ref(null) // the stored { club, division }, or null
    const team = ref(null) // { club, division, ratings } once its squad has loaded
    const players = shallowRef([])
    const view = ref('overview') // or 'matchday'
    const squadFilter = ref('all') // or a key of squadByTeam's split
    let latestLoad = 0

    // Only the squad is requested: a save import's full player list is over 100,000 players.
    // A quiet load keeps the team on screen until the new one has arrived.
    const loadTeam = async ({ quiet = false } = {}) => {
      const load = ++latestLoad
      const { datasetId } = props
      const isCurrent = () => load === latestLoad
      errorMessage.value = ''
      if (!quiet) {
        loading.value = true
        managedClub.value = null
        team.value = null
        players.value = []
        squadFilter.value = 'all'
      }
      playerStore.setCurrentDatasetId(datasetId)
      try {
        const response = await fetch(apiUrl(`/api/managed-team/${encodeURIComponent(datasetId)}`))
        if (!isCurrent() || response.status === 404) return
        if (!response.ok)
          throw new Error(`The managed club could not be read (${response.status}).`)
        const stored = await response.json()
        if (!isCurrent()) return
        managedClub.value = stored

        const { data } = await fetchTeamData(datasetId, 'team', stored.club, stored.division)
        if (!isCurrent()) return
        if (data.currency_symbol) playerStore.setCurrencySymbol(data.currency_symbol)
        players.value = playerStore.processPlayersFromAPI(data.players)
        team.value = {
          club: stored.club,
          division: stored.division || data.division,
          ratings: data.ratings,
        }
        nextTick(() => saveImport.markMyTeamVisible(datasetId))
      } catch (error) {
        if (!isCurrent()) return
        errorMessage.value = error.message?.includes('404')
          ? `No players were found for ${managedClub.value?.club}. The dataset may have expired, or the club may not be in it.`
          : error.message || 'Unknown server error.'
      } finally {
        if (isCurrent()) loading.value = false
      }
    }
    watch(
      () => props.datasetId,
      () => loadTeam(),
      { immediate: true }
    )
    // The save import replaced this dataset's squad with the whole save: reload in place.
    watch(
      () => saveImport.completedVersion,
      () => {
        if (saveImport.datasetId === props.datasetId) loadTeam({ quiet: Boolean(team.value) })
      }
    )

    const totals = computed(() => squadTotals(players.value))
    const ratings = computed(() => {
      const { attRating, midRating, defRating, bestOverall } = team.value?.ratings ?? {}
      if (!bestOverall) return null
      return [
        { label: 'ATT', value: attRating },
        { label: 'MID', value: midRating },
        { label: 'DEF', value: defRating },
        { label: 'Overall', value: bestOverall },
      ]
    })
    const fromSave = computed(() => caSourceOf(players.value) === 'save')
    const leaders = computed(() => seasonLeaders(players.value))
    const availability = computed(() => squadAvailability(players.value))
    const contractsKnown = computed(() => hasContractDates(players.value))
    const expiring = computed(() => expiringContracts(players.value))
    const contractDate = (iso) =>
      new Date(iso).toLocaleDateString(undefined, {
        day: 'numeric',
        month: 'short',
        year: 'numeric',
        timeZone: 'UTC',
      })
    const timeLeft = (days = 0) => {
      const count = days < 60 ? days : Math.round(days / 30.4)
      return `${count} ${days < 60 ? 'day' : 'month'}${count === 1 ? '' : 's'} left`
    }
    const teams = computed(() => squadByTeam(players.value))
    const squadShown = computed(() => teams.value?.[squadFilter.value] ?? players.value)
    // True PA is a spoiler: it follows the same Settings toggle as the PA column.
    const showProspects = computed(() => fromSave.value && uiStore.showPA)
    const prospects = computed(() => topProspects(players.value))

    const currencySymbol = computed(() => playerStore.detectedCurrencySymbol)
    const money = (amount) => formatCurrency(amount, currencySymbol.value)
    const getOverallClass = (overall) => getUnifiedRatingClass(overall, 100)
    const teamViewLink = (club) => ({
      path: '/team-view',
      query: { datasetId: props.datasetId, team: club },
    })

    const selectedPlayer = shallowRef(null)
    const showPlayer = ref(false)
    const openPlayer = (player) => {
      selectedPlayer.value = player
      showPlayer.value = true
    }

    // The picker lists every club in the Dataset, so it needs the full player list.
    const showClubPicker = ref(false)
    const openingPicker = ref(false)
    const openClubPicker = async () => {
      openingPicker.value = true
      try {
        if (!playerStore.allPlayers.length) {
          await playerStore.fetchPlayersByDatasetId(props.datasetId)
        }
        showClubPicker.value = true
      } catch (error) {
        $q.notify({
          type: 'negative',
          message: `Couldn't load the list of clubs: ${error.message}`,
          position: 'top',
        })
      } finally {
        openingPicker.value = false
      }
    }
    const onClubSaved = () => {
      showClubPicker.value = false
      loadTeam()
    }

    return {
      PROSPECT_MAX_AGE,
      availability,
      contractDate,
      contractsKnown,
      currencySymbol,
      errorMessage,
      importing,
      expiring,
      fromSave,
      getOverallClass,
      getStarRating,
      leaders,
      loadTeam,
      loading,
      managedClub,
      money,
      onClubSaved,
      openClubPicker,
      openingPicker,
      openPlayer,
      playerStore,
      players,
      prospects,
      ratings,
      router,
      selectedPlayer,
      showClubPicker,
      showPlayer,
      showProspects,
      squadFilter,
      squadShown,
      team,
      teams,
      teamViewLink,
      timeLeft,
      totals,
      view,
    }
  },
}
</script>

<style lang="scss" scoped>
.my-team-page {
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

.import-banner {
    background: var(--surface-elevated, rgba(127, 127, 127, 0.08));
    color: var(--text-secondary);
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

.figure-label {
    font-size: 0.8rem;
    color: var(--text-secondary);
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
    overflow-wrap: anywhere;
}

.team-division {
    color: var(--text-secondary);
}

.team-value__amount {
    font-size: 1.75rem;
    font-weight: 700;
    line-height: 1.2;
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

.ratings-missing,
.insight-empty {
    margin: 0;
    color: var(--text-secondary);
}

.team-figures {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem 3rem;
    margin: 1.25rem 0 0;
    padding-top: 1rem;
    border-top: 1px solid var(--surface-border);

    dd {
        margin: 0;
        font-size: 1.1rem;
        font-weight: 600;
    }
}

.insights {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(280px, 100%), 1fr));
    gap: var(--section-gap);
    margin-top: var(--section-gap);
}

.insight-row {
    padding-left: 0.5rem;
    padding-right: 0.5rem;
    border-radius: var(--radius-sm);
}

.insight-value {
    font-weight: 700;
    color: var(--text-primary);
}

.contract-list {
    max-height: 22rem;
    overflow-y: auto;
}

.contract-left {
    font-size: 0.8rem;
    font-weight: 400;
    color: var(--text-secondary);
}

.view-tabs {
    margin-top: var(--section-gap);
    border-bottom: 1px solid var(--surface-border);
}

.availability-group + .availability-group {
    margin-top: 0.75rem;
}

.availability-players {
    display: flex;
    flex-wrap: wrap;
}

.squad-card {
    margin-top: var(--section-gap);
}
</style>
