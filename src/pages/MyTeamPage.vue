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
                    <section v-if="leaders.length || fromSave" class="leaders" aria-label="Season leaders">
                        <button
                            v-for="leader in leaders"
                            :key="leader.key"
                            type="button"
                            class="leader-tile"
                            @click="openPlayer(leader.player)"
                        >
                            <span class="leader-tile__label">
                                <q-icon :name="leaderIcons[leader.key]" />
                                {{ leader.label }}
                            </span>
                            <span class="leader-tile__value">{{ leader.value }}</span>
                            <span class="leader-tile__player">{{ leader.player.name }}</span>
                        </button>
                        <p v-if="!leaders.length" class="insight-empty leaders__empty">
                            <q-icon name="leaderboard" /> Nobody has played this season yet.
                        </p>
                    </section>

                    <div v-if="fromSave || contractsKnown" class="insights">
                        <section v-if="fromSave" class="insight-panel" aria-labelledby="availability-title">
                            <header class="insight-panel__header">
                                <q-icon name="medical_services" class="insight-panel__icon" />
                                <h3 id="availability-title" class="insight-panel__title">Availability</h3>
                                <span class="insight-panel__count">{{ unavailable.length }}</span>
                            </header>
                            <ul v-if="unavailable.length" class="insight-list">
                                <li v-for="entry in shown('availability', unavailable)" :key="entry.key">
                                    <button type="button" class="insight-row" @click="openPlayer(entry.player)">
                                        <q-icon :name="entry.icon" :color="entry.color" class="insight-row__icon" />
                                        <span class="insight-row__main">
                                            <span class="insight-row__name">{{ entry.player.name }}</span>
                                            <span class="insight-row__meta">{{ entry.player.position }}</span>
                                        </span>
                                        <span class="status-pill" :class="`status-pill--${entry.color}`">{{ entry.label }}</span>
                                    </button>
                                </li>
                            </ul>
                            <p v-else class="insight-empty">
                                <q-icon name="check_circle" color="positive" /> Everyone is available.
                            </p>
                            <button
                                v-if="unavailable.length > LIST_LIMIT"
                                type="button"
                                class="insight-more"
                                @click="toggle('availability')"
                            >
                                {{ expanded.availability ? 'Show fewer' : `Show all ${unavailable.length}` }}
                            </button>
                        </section>

                        <section v-if="contractsKnown" class="insight-panel" aria-labelledby="contracts-title">
                            <header class="insight-panel__header">
                                <q-icon name="event_busy" class="insight-panel__icon" />
                                <h3 id="contracts-title" class="insight-panel__title">Contracts ending ≤ 12 months</h3>
                                <span class="insight-panel__count">{{ expiring.length }}</span>
                            </header>
                            <ul v-if="expiring.length" class="insight-list contract-list">
                                <li v-for="player in shown('contracts', expiring)" :key="player.uid">
                                    <button type="button" class="insight-row" @click="openPlayer(player)">
                                        <span class="insight-row__main">
                                            <span class="insight-row__name">{{ player.name }}</span>
                                            <span class="insight-row__meta">
                                                {{ player.age }} · {{ player.position }} · {{ contractDate(player.contractEnd) }}
                                            </span>
                                        </span>
                                        <span class="status-pill" :class="`status-pill--${contractUrgency(player.contractDays)}`">
                                            {{ timeLeft(player.contractDays) }}
                                        </span>
                                    </button>
                                </li>
                            </ul>
                            <p v-else class="insight-empty">
                                <q-icon name="check_circle" color="positive" /> No contracts end in the next 12 months.
                            </p>
                            <button
                                v-if="expiring.length > LIST_LIMIT"
                                type="button"
                                class="insight-more"
                                @click="toggle('contracts')"
                            >
                                {{ expanded.contracts ? 'Show fewer' : `Show all ${expiring.length}` }}
                            </button>
                        </section>

                        <section v-if="showProspects" class="insight-panel" aria-labelledby="prospects-title">
                            <header class="insight-panel__header">
                                <q-icon name="trending_up" class="insight-panel__icon" />
                                <h3 id="prospects-title" class="insight-panel__title">Top prospects</h3>
                                <span class="insight-panel__hint">{{ PROSPECT_MAX_AGE }} and under</span>
                            </header>
                            <ul v-if="prospects.length" class="insight-list">
                                <li v-for="player in prospects" :key="player.uid">
                                    <button type="button" class="insight-row" @click="openPlayer(player)">
                                        <span class="insight-row__main">
                                            <span class="insight-row__name">{{ player.name }}</span>
                                            <span class="insight-row__meta">{{ player.age }} · {{ player.position }}</span>
                                        </span>
                                        <span class="ca-pa">
                                            <span class="ca-pa__bar" :aria-hidden="true">
                                                <span class="ca-pa__ca" :style="{ width: `${(player.saveCa / 200) * 100}%` }" />
                                                <span
                                                    class="ca-pa__pa"
                                                    :style="{ width: `${((player.pa - player.saveCa) / 200) * 100}%` }"
                                                />
                                            </span>
                                            <span class="ca-pa__value">PA {{ player.pa }}</span>
                                        </span>
                                    </button>
                                </li>
                            </ul>
                            <p v-else class="insight-empty">No players aged {{ PROSPECT_MAX_AGE }} or under have room to grow.</p>
                        </section>
                    </div>

                    <SectionCard :title="`Squad (${squadShown.length})`" icon="groups" class="squad-card">
                        <template #actions>
                            <q-btn
                                outline
                                no-caps
                                color="primary"
                                icon="download"
                                :label="exportingCards ? `Exporting ${exportProgress} / ${squadShown.length}…` : 'Download cards'"
                                :loading="exportingCards"
                                :disable="!squadShown.length"
                                @click="downloadSquadCards"
                            >
                                <q-tooltip>Save every player shown in the table as a PNG card, in one ZIP</q-tooltip>
                            </q-btn>
                            <q-btn-toggle
                                v-if="teams"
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
                            :exclude-columns="['club']"
                            :currency-symbol="currencySymbol"
                            :dataset-id="datasetId"
                            @player-selected="openPlayer"
                            @team-selected="(club) => router.push(teamViewLink(club))"
                        />
                    </SectionCard>
                    <!-- Off-screen: each card is rendered here, one at a time, to export it. -->
                    <div v-if="exportingPlayer" class="card-export-stage" aria-hidden="true">
                        <PlayerCards
                            ref="exportCardRef"
                            :key="exportingPlayer.uid"
                            :player="exportingPlayer"
                            :currency-symbol="currencySymbol"
                            :dataset-id="datasetId"
                        />
                    </div>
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
import { computed, nextTick, reactive, ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import EmptyState from '../components/layout/EmptyState.vue'
import PageHeader from '../components/layout/PageHeader.vue'
import SectionCard from '../components/layout/SectionCard.vue'
import ManagedTeamDialog from '../components/ManagedTeamDialog.vue'
import MatchdayPanel from '../components/MatchdayPanel.vue'
import PlayerCards from '../components/PlayerCards.vue'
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
import { inferGameYear, squadZipName, zipPngs } from '../utils/squadCardExport'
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

// Rows an insight panel shows before "Show all".
const LIST_LIMIT = 5
const LEADER_ICONS = {
  goals: 'sports_soccer',
  assists: 'assistant_direction',
  rating: 'star',
  minutes: 'timer',
}

export default {
  name: 'MyTeamPage',
  components: {
    EmptyState,
    ManagedTeamDialog,
    MatchdayPanel,
    PageHeader,
    PlayerCards,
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
    // Six months or less is urgent: that is when other clubs can agree a pre-contract.
    const contractUrgency = (days = 0) => (days <= 182 ? 'negative' : 'warning')
    // One row per player and flag, most serious first, so the panel reads as a single list.
    const unavailable = computed(() =>
      availability.value.flatMap((group) =>
        group.players.map((player) => ({
          key: `${group.code}-${player.uid}`,
          player,
          label: group.label,
          icon: group.icon,
          color: group.color,
        }))
      )
    )
    const expanded = reactive({ availability: false, contracts: false })
    const toggle = (panel) => {
      expanded[panel] = !expanded[panel]
    }
    const shown = (panel, rows) => (expanded[panel] ? rows : rows.slice(0, LIST_LIMIT))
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

    // "Download cards": every player the table shows, as PNG cards in one ZIP.
    const exportingCards = ref(false)
    const exportProgress = ref(0)
    const exportingPlayer = shallowRef(null)
    const exportCardRef = ref(null)
    const downloadSquadCards = async () => {
      if (exportingCards.value || !team.value) return
      const roster = [...squadShown.value]
      const zipName = squadZipName(
        team.value.club,
        inferGameYear(players.value),
        teams.value ? squadFilter.value : 'all'
      )
      exportingCards.value = true
      exportProgress.value = 0
      const files = []
      const failed = []
      try {
        for (const player of roster) {
          exportingPlayer.value = player
          await nextTick()
          try {
            if (!exportCardRef.value) throw new Error('The card did not render.')
            const blob = await exportCardRef.value.exportPng()
            files.push({ name: player.name, data: new Uint8Array(await blob.arrayBuffer()) })
          } catch {
            failed.push(player.name)
          }
          exportProgress.value++
        }
        if (!files.length) throw new Error('None of the cards could be exported.')
        const url = URL.createObjectURL(new Blob([zipPngs(files)], { type: 'application/zip' }))
        const anchor = document.createElement('a')
        anchor.href = url
        anchor.download = zipName
        document.body.appendChild(anchor)
        anchor.click()
        anchor.remove()
        setTimeout(() => URL.revokeObjectURL(url), 10000)
        if (failed.length) {
          $q.notify({
            type: 'warning',
            message: `${failed.length} card${failed.length === 1 ? '' : 's'} could not be exported: ${failed.join(', ')}`,
            position: 'top',
          })
        }
      } catch (error) {
        $q.notify({
          type: 'negative',
          message: `Couldn't export the cards: ${error.message}`,
          position: 'top',
        })
      } finally {
        exportingPlayer.value = null
        exportingCards.value = false
      }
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
      LIST_LIMIT,
      PROSPECT_MAX_AGE,
      contractDate,
      contractUrgency,
      contractsKnown,
      expanded,
      currencySymbol,
      errorMessage,
      downloadSquadCards,
      exportCardRef,
      exportingCards,
      exportingPlayer,
      exportProgress,
      importing,
      expiring,
      fromSave,
      getOverallClass,
      getStarRating,
      leaderIcons: LEADER_ICONS,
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
      shown,
      squadFilter,
      squadShown,
      team,
      teams,
      teamViewLink,
      timeLeft,
      toggle,
      totals,
      unavailable,
      view,
    }
  },
}
</script>

<style lang="scss" scoped>
.card-export-stage {
    position: fixed;
    left: -10000px;
    top: 0;
    width: 280px;
    pointer-events: none;
}

.my-team-page {
    background: var(--surface-page);
}

.page-container {
    // Wider than other pages: the squad table has as many columns as the Players page.
    max-width: max(var(--content-max-width), 1600px);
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

.leaders {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(170px, 100%), 1fr));
    gap: var(--density-gap);
    margin-top: var(--section-gap);

    &__empty {
        grid-column: 1 / -1;
    }
}

.leader-tile {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.15rem;
    min-width: 0;
    padding: 0.75rem 1rem;
    border: 1px solid var(--surface-border);
    border-left: 3px solid var(--accent);
    border-radius: var(--radius-md);
    background: var(--surface-card);
    box-shadow: var(--shadow-1);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    transition: border-color 0.15s, transform 0.15s;

    &:hover {
        border-color: var(--surface-border-strong);
        border-left-color: var(--accent);
        transform: translateY(-1px);
    }

    &:focus-visible {
        outline: 2px solid var(--accent);
        outline-offset: 2px;
    }

    &__label {
        display: flex;
        align-items: center;
        gap: 0.35rem;
        font-size: 0.72rem;
        font-weight: 600;
        letter-spacing: 0.04em;
        text-transform: uppercase;
        color: var(--text-secondary);

        .q-icon {
            font-size: 0.95rem;
            color: var(--accent);
        }
    }

    &__value {
        font-size: 1.6rem;
        font-weight: 700;
        line-height: 1.15;
        font-variant-numeric: tabular-nums;
    }

    &__player {
        max-width: 100%;
        overflow: hidden;
        font-size: 0.85rem;
        color: var(--text-secondary);
        text-overflow: ellipsis;
        white-space: nowrap;
    }
}

.insights {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(300px, 100%), 1fr));
    gap: var(--density-gap);
    margin-top: var(--density-gap);
}

.insight-panel {
    display: flex;
    flex-direction: column;
    min-width: 0;
    padding: 0.75rem;
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-md);
    background: var(--surface-card);
    box-shadow: var(--shadow-1);

    &__header {
        display: flex;
        align-items: center;
        gap: 0.4rem;
        padding: 0 0.25rem 0.5rem;
    }

    &__icon {
        font-size: 1.05rem;
        color: var(--accent);
    }

    &__title {
        flex: 1 1 auto;
        margin: 0;
        font-size: 0.9rem;
        font-weight: 600;
        line-height: 1.3;
    }

    &__count {
        min-width: 1.5rem;
        padding: 0.05rem 0.45rem;
        border-radius: 999px;
        background: var(--accent-soft-strong);
        color: var(--accent);
        font-size: 0.75rem;
        font-weight: 700;
        text-align: center;
    }

    &__hint {
        font-size: 0.75rem;
        color: var(--text-secondary);
    }
}

.insight-list {
    margin: 0;
    padding: 0;
    list-style: none;
}

.insight-row {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    width: 100%;
    padding: 0.4rem 0.25rem;
    border: none;
    border-radius: var(--radius-sm);
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;

    li + li & {
        border-top: 1px solid var(--surface-border);
    }

    &:hover {
        background: var(--accent-soft);
    }

    &:focus-visible {
        outline: 2px solid var(--accent);
        outline-offset: -2px;
    }

    &__icon {
        flex: none;
        font-size: 1.1rem;
    }

    &__main {
        display: flex;
        flex: 1 1 auto;
        flex-direction: column;
        min-width: 0;
    }

    &__name,
    &__meta {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__name {
        font-size: 0.875rem;
        font-weight: 500;
    }

    &__meta {
        font-size: 0.75rem;
        color: var(--text-secondary);
    }
}

.status-pill {
    flex: none;
    padding: 0.1rem 0.55rem;
    border-radius: 999px;
    font-size: 0.72rem;
    font-weight: 600;
    white-space: nowrap;

    &--negative {
        background: color-mix(in srgb, var(--q-negative) 14%, transparent);
        color: var(--q-negative);
    }

    &--warning {
        background: color-mix(in srgb, var(--q-warning) 18%, transparent);
        color: color-mix(in srgb, var(--q-warning) 70%, var(--text-primary));
    }
}

.ca-pa {
    display: flex;
    flex: none;
    align-items: center;
    gap: 0.5rem;

    &__bar {
        display: flex;
        width: 4.5rem;
        height: 6px;
        overflow: hidden;
        border-radius: 999px;
        background: var(--surface-border-strong);
    }

    &__ca {
        background: var(--accent);
    }

    &__pa {
        background: color-mix(in srgb, var(--accent) 35%, transparent);
    }

    &__value {
        min-width: 3.5rem;
        font-size: 0.8rem;
        font-weight: 700;
        text-align: right;
        font-variant-numeric: tabular-nums;
    }
}

.insight-more {
    align-self: flex-start;
    margin-top: 0.35rem;
    padding: 0.2rem 0.25rem;
    border: none;
    background: none;
    color: var(--accent);
    font: inherit;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;

    &:hover {
        text-decoration: underline;
    }
}

.insight-empty {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.25rem;
    font-size: 0.85rem;
}

.view-tabs {
    margin-top: var(--section-gap);
    border-bottom: 1px solid var(--surface-border);
}

.squad-card {
    margin-top: var(--section-gap);
}
</style>
