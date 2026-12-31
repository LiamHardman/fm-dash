<template>
  <q-page class="scouting-page">
    <div class="page-container">
      <div v-if="pageLoading" class="loading-state">
        <q-spinner-orbit color="primary" size="4em" />
        <div class="loading-text">Loading player database...</div>
      </div>

      <EmptyState
        v-else-if="pageError || !playerStore.summary?.playerCount"
        :icon="pageError ? 'error' : 'warning'"
        :title="pageError ? `Couldn't load the players` : 'No player data found'"
        :description="pageError || 'Please upload a dataset first.'"
      >
        <template #actions>
          <q-btn unelevated color="primary" label="Import a save" to="/save-import" />
        </template>
      </EmptyState>

      <template v-else>
        <PageHeader title="Scouting">
          <template #subtitle>
            <TeamMenu
              :team="team"
              v-model:formation="lineup.selectedFormationKey.value"
              :team-names="teamNames"
              :squad="squad"
              :formation-options="lineup.formationOptions"
              :from-file="Boolean(squadFile)"
              :uploading="isUploadingSquad"
              @update:team="setTeam"
              @upload="uploadSquadFile"
              @clear-file="useSaveTeams"
            />
          </template>
          <template #actions>
            <SegmentedControl v-model="view" :options="viewOptions" label="Look for" />
          </template>
        </PageHeader>

        <SquadStrip
          v-if="strip.length > 0"
          :positions="strip"
          :position="need.position"
          @select="selectPosition"
        />
        <div v-else class="panel no-squad">
          <template v-if="squadFile && !team">Choose a team from the file at the top of the page.</template>
          <template v-else-if="team">{{ lineup.calculationMessage.value }}</template>
          <template v-else>
            <span>Set your club to compare everyone with your own squad. Searching works without it.</span>
            <q-btn outline no-caps label="Set your club" @click="showManagedTeam = true" />
          </template>
        </div>

        <NeedFilters
          class="need-filters"
          :need="need"
          :role-options="roleOptions"
          :depth="depth"
          :base="base"
          :fee-steps="feeSteps"
          :wage-steps="wageSteps"
          :interest-available="interestAvailable"
          :currency-symbol="currencySymbol"
          @select-position="selectPosition"
          @select-base="selectBase"
          @reset-extras="resetExtras"
        />

        <!-- Stays mounted once opened, so that a brief or an answer is not lost. -->
        <AskScout
          v-if="scoutOpened"
          ref="scout"
          v-show="view === 'scout'"
          :key="`${datasetId} ${team?.club}`"
          :dataset-id="datasetId"
          :team="team"
          :team-from-file="Boolean(squadFile)"
          :position="need.position"
          :fee="need.fee"
          :wage="need.wage"
          :max-fee="maxFee"
          :max-wage="maxWage"
          :currency-symbol="currencySymbol"
          @open="openPlayer"
          @compare="comparePlayers"
        />

        <div v-if="view !== 'scout' && !found" class="panel nobody">
          <template v-if="marketError">
            <h2>The players could not be loaded</h2>
            <p>{{ marketError }}</p>
            <q-btn outline no-caps label="Try again" @click="reload" />
          </template>
          <q-spinner v-else color="primary" size="3em" />
        </div>
        <div v-else-if="view !== 'scout'" class="scouting-grid" :class="{ 'scouting-grid--empty': !selected }">
          <section class="panel">
            <div class="say">
              <p :aria-busy="isSlow">
                {{ sentence.text }}
                <b v-if="sentence.own">{{ sentence.own }}</b>
              </p>
              <p v-if="marketError" role="alert">
                These are out of date: {{ marketError }}
                <q-btn flat dense no-caps label="Try again" @click="reload" />
              </p>
              <div v-if="view === 'bargains'" class="tiers" role="group" aria-label="Value score">
                <button
                  v-for="(tier, i) in TIERS"
                  :key="tier.label"
                  type="button"
                  :aria-pressed="need.tiers.includes(i)"
                  @click="toggleTier(i)"
                >
                  {{ tier.label }} {{ tier.from }}+
                </button>
              </div>
              <q-checkbox
                v-if="view === 'free' && hasContracts"
                v-model="need.soon"
                dense
                size="sm"
                label="Include contracts ending within 6 months"
              />
            </div>
            <ResultsTable
              v-if="selected"
              :view="found.view"
              :results="results"
              :total="found.total"
              :search="found.asked.key"
              :sort="sort"
              :base="found.base"
              :selected="selected.player.uid"
              :hovered="hovered"
              :show-contracts="hasContracts"
              :hidden-without-fee="found.hiddenWithoutFee"
              :currency-symbol="currencySymbol"
              @sort="sortBy"
              @select="select"
              @show="showUpTo"
              @hover="hovered = $event"
            />
            <div v-else class="nobody">
              <template v-if="view === 'upgrades' && !need.position">
                <h2>Pick a position to improve</h2>
                <p>Upgrades are compared with your player there.</p>
              </template>
              <template v-else>
                <h2>Nobody fits all of that</h2>
                <p>{{ relaxations.length || coverOffer ? 'Changing one thing would find someone:' : 'No single change helps. Loosen a few filters, or try another position.' }}</p>
                <div>
                  <q-btn
                    v-for="offer in relaxations"
                    :key="offer.label"
                    outline
                    no-caps
                    :label="`Allow ${offer.label} (${offer.count.toLocaleString()})`"
                    @click="Object.assign(need, offer.change)"
                  />
                  <q-btn
                    v-if="coverOffer"
                    outline
                    no-caps
                    :label="`Compare with your cover, ${coverOffer.player.name} ${coverOffer.rating} (${coverOffer.count.toLocaleString()})`"
                    @click="selectBase(coverOffer.player)"
                  />
                </div>
              </template>
            </div>
          </section>

          <div v-if="selected" class="scouting-side">
            <ResultsChart
              :points="found.points"
              :listed="[...results, selected]"
              :by-age="found.view === 'wonderkids' || found.view === 'free'"
              :base="found.base"
              :selected="selected.player.uid"
              :hovered="hovered"
              :currency-symbol="currencySymbol"
              @select="select"
              @hover="hovered = $event"
            />
            <TargetSummary
              :player="selected.player"
              :rating="selected.rating"
              :position="found.need.position"
              :base="found.base"
              :shortlisted="!!shortlistStore.findItem(datasetId, selected.player)"
              :currency-symbol="currencySymbol"
              @open="openPlayer"
              @shortlist="toggleShortlist"
              @compare="comparePlayers([$event, found.base.player])"
            />
          </div>
        </div>
      </template>
    </div>

    <ManagedTeamDialog
      :show="showManagedTeam"
      :dataset-id="datasetId"
      :clubs="playerStore.uniqueClubs"
      @close="showManagedTeam = false"
      @skip="showManagedTeam = false"
      @saved="onManagedTeamSaved"
    />
    <PlayerDetailDialog
      :player="openedPlayer"
      :open-beside="view === 'scout' ? (step) => $refs.scout?.openBeside(openedPlayer, step) : null"
      :show="showPlayer"
      :currency-symbol="currencySymbol"
      :dataset-id="datasetId"
      @close="showPlayer = false"
    />
    <PlayerComparisonDialog
      :show="showComparison"
      :players="compared"
      @close="showComparison = false"
      @remove-player="(player) => (compared = compared.filter((p) => p !== player))"
    />
  </q-page>
</template>

<script>
import { computed, defineComponent, onMounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import EmptyState from '../components/layout/EmptyState.vue'
import PageHeader from '../components/layout/PageHeader.vue'
import ManagedTeamDialog from '../components/ManagedTeamDialog.vue'
import PlayerComparisonDialog from '../components/PlayerComparisonDialog.vue'
import { usePlayerStore } from '../stores/playerStore'
import { useShortlistStore } from '../stores/shortlistStore'
import { apiUrl } from '../utils/apiEndpoint'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '../utils/lazyDialog'
import SegmentedControl from './performance/components/SegmentedControl.vue'
import AskScout from './scouting/components/AskScout.vue'
import NeedFilters from './scouting/components/NeedFilters.vue'
import ResultsChart from './scouting/components/ResultsChart.vue'
import ResultsTable from './scouting/components/ResultsTable.vue'
import SquadStrip from './scouting/components/SquadStrip.vue'
import TargetSummary from './scouting/components/TargetSummary.vue'
import TeamMenu from './scouting/components/TeamMenu.vue'
import { useScouting } from './scouting/composables/useScouting'
import { countPlayers, needToQuery, TIERS, VIEWS } from './scouting/need'

export default defineComponent({
  name: 'ScoutingPage',
  components: {
    AskScout,
    EmptyState,
    ManagedTeamDialog,
    NeedFilters,
    PageHeader,
    PlayerComparisonDialog,
    PlayerDetailDialog,
    ResultsChart,
    ResultsTable,
    SegmentedControl,
    SquadStrip,
    TargetSummary,
    TeamMenu,
  },
  setup() {
    const route = useRoute()
    const router = useRouter()
    const playerStore = usePlayerStore()
    const shortlistStore = useShortlistStore()

    const datasetId = computed(() => playerStore.currentDatasetId || '')
    const scouting = useScouting(() => ({
      id: datasetId.value,
      revision: playerStore.revision,
      summary: playerStore.summary,
    }))
    const { team, setTeam, need, view, basePlayer, found, counts, squadFile } = scouting

    // ── Loading ────────────────────────────────────────────────────────────────
    const pageLoading = ref(true)
    const pageError = ref('')
    const managedTeam = shallowRef(null)

    const fetchManagedTeam = async (id) => {
      try {
        const response = await fetch(apiUrl(`/api/managed-team/${encodeURIComponent(id)}`))
        const saved = response.ok ? await response.json() : null
        // The club may be gone from a newer save.
        return playerStore.uniqueClubs.includes(saved?.club) ? saved : null
      } catch {
        return null // The page works without it.
      }
    }

    let requestedId = null
    const openDataset = async (id) => {
      requestedId = id
      pageLoading.value = true
      pageError.value = ''
      sessionStorage.setItem('currentDatasetId', id)
      try {
        await playerStore.openDataset(id)
        const saved = await fetchManagedTeam(id)
        if (requestedId !== id) return
        managedTeam.value = saved
        await scouting.start(route.query, saved)
      } catch (error) {
        if (requestedId !== id) return
        pageError.value = `${error.message || 'Unknown server error'}. Please try uploading again.`
      }
      pageLoading.value = false
    }
    onMounted(() => {
      const id = route.params.datasetId || sessionStorage.getItem('currentDatasetId')
      if (id) return openDataset(id)
      pageLoading.value = false
    })
    watch(
      () => route.params.datasetId,
      (id) => {
        if (id && id !== requestedId) openDataset(id)
      }
    )

    // ── The address ────────────────────────────────────────────────────────────
    const query = computed(() => {
      const { club, division } = managedTeam.value ?? {}
      const isManaged = club === team.value?.club && division === team.value?.division
      // A team from another file means nothing to whoever opens the link.
      const linkedTeam = isManaged || squadFile.value ? null : team.value
      return needToQuery({
        view: view.value,
        need,
        team: linkedTeam,
        basePlayer: squadFile.value ? null : basePlayer.value,
      })
    })
    // Waits for a slider to rest: browsers limit how often the address may change.
    let timer
    watch(
      () => [pageLoading.value, JSON.stringify(query.value)],
      ([loading], _old, onCleanup) => {
        if (loading || pageError.value || !playerStore.summary?.playerCount) return
        timer = setTimeout(() => router.replace({ query: query.value }), 250)
        onCleanup(() => clearTimeout(timer))
      }
    )

    // ── What the views say ─────────────────────────────────────────────────────
    const viewOptions = computed(() =>
      VIEWS.map((option) => ({ ...option, note: counts.value[option.value]?.toLocaleString() }))
    )
    const sentence = computed(() => {
      const { total, view, need, base } = found.value
      const who = countPlayers(total, need.position)
      if (view === 'bargains') return { text: `${who}, best value first` }
      if (view === 'wonderkids') return { text: `${who} aged 15 to 21, up to ten per age` }
      if (view === 'free') {
        return { text: `${who} ${need.soon ? 'free now or within six months' : 'without a club'}` }
      }
      if (!need.position) return { text: 'Upgrades' }
      if (!base) return { text: who }
      return {
        text: `${who} ${need.gain > 0 ? 'better than' : 'close to or better than'}`,
        own: `${base.player.name} (${base.rating})`,
      }
    })

    const scoutOpened = ref(false)
    watch(view, (value) => {
      if (value === 'scout') scoutOpened.value = true
    })

    // ── Actions ────────────────────────────────────────────────────────────────
    const showManagedTeam = ref(false)
    const onManagedTeamSaved = (saved) => {
      showManagedTeam.value = false
      managedTeam.value = saved
      scouting.limitToBudgets(saved)
      setTeam(saved)
    }
    const showPlayer = ref(false)
    const openedPlayer = shallowRef(null)
    const showComparison = ref(false)
    const compared = shallowRef([])

    return {
      ...scouting,
      TIERS,
      datasetId,
      playerStore,
      shortlistStore,
      currencySymbol: computed(() => playerStore.detectedCurrencySymbol || '£'),
      hasContracts: computed(() => Boolean(playerStore.summary?.contracts)),
      // A squad from another file is of a club this Dataset may not know as it is there.
      interestAvailable: computed(() =>
        Boolean(playerStore.summary?.interest && team.value && !squadFile.value)
      ),
      pageLoading,
      pageError,
      viewOptions,
      sentence,
      scoutOpened,
      hovered: shallowRef(null),
      useSaveTeams: () => {
        scouting.clearSquadFile()
        setTeam(managedTeam.value)
      },
      toggleTier: (tier) => {
        need.tiers = need.tiers.includes(tier)
          ? need.tiers.filter((t) => t !== tier)
          : [...need.tiers, tier]
      },
      toggleShortlist: async (player) => {
        const item = shortlistStore.findItem(datasetId.value, player)
        if (item) await shortlistStore.removeItem(item)
        else
          await shortlistStore.addPlayer(
            datasetId.value,
            player,
            playerStore.detectedCurrencySymbol
          )
      },
      showManagedTeam,
      onManagedTeamSaved,
      showPlayer,
      openedPlayer,
      openPlayer: (player) => {
        openedPlayer.value = player
        showPlayer.value = true
      },
      showComparison,
      compared,
      comparePlayers: (players) => {
        compared.value = players
        showComparison.value = true
      },
    }
  },
})
</script>

<style lang="scss" scoped>
.scouting-page {
  // Your own players, and better or worse than them. Used by the components of the page.
  --scout-own: #c2500f;
  --scout-better: #0f766e;
  --scout-worse: #b42318;

  min-height: 100vh;

  :deep(.gap-better) {
    color: var(--scout-better);
  }

  :deep(.gap-worse) {
    color: var(--scout-worse);
  }
}

.body--dark .scouting-page {
  --scout-own: #f08a45;
  --scout-better: #4fd1b8;
  --scout-worse: #fca5a5;
}

.page-container {
  max-width: 1600px;
  margin: 0 auto;
  padding: var(--page-gutter);

  @media (max-width: 1200px) {
    padding: 1.5rem;
  }

  @media (max-width: 768px) {
    padding: var(--page-gutter-sm);
  }

  // Room to scroll the end of the page clear of the floating chat button.
  & {
    padding-bottom: 96px;
  }
}

.loading-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 50vh;
  gap: 1rem;

  .loading-text {
    font-size: 1.2rem;
    color: var(--text-secondary);
  }
}

.panel {
  min-width: 0;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-md);
  background: var(--surface-card);
}

.no-squad {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 16px;
  color: var(--text-secondary);
}

.need-filters {
  margin: 18px 0;
}

.scouting-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 350px;
  gap: 16px;
  align-items: start;

  &--empty {
    grid-template-columns: minmax(0, 1fr);
  }

  @media (max-width: 1260px) {
    grid-template-columns: minmax(0, 1fr);
  }
}

.scouting-side {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
  gap: 16px;
  align-items: start;
}

.say {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 16px;
  padding: 14px 16px 10px;

  p {
    margin: 0;
    font-size: 0.94rem;
  }

  b {
    color: var(--scout-own);
  }

  .q-checkbox {
    color: var(--text-secondary);
    font-size: 0.82rem;
  }
}

.tiers {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;

  button {
    padding: 4px 9px;
    border: 1px solid var(--surface-border-strong);
    border-radius: 6px;
    background: none;
    color: var(--text-secondary);
    font: inherit;
    font-size: 0.78rem;
    cursor: pointer;

    &[aria-pressed='true'] {
      border-color: var(--accent);
      background: var(--accent-soft-strong);
      color: var(--text-primary);
    }

    &:focus-visible {
      outline: 2px solid var(--accent);
      outline-offset: 1px;
    }
  }
}

.nobody {
  padding: 36px 20px 44px;
  text-align: center;

  h2 {
    margin: 0;
    font-size: 1.05rem;
    font-weight: 700;
    line-height: 1.4;
  }

  p {
    max-width: 46ch;
    margin: 6px auto 16px;
    color: var(--text-secondary);
  }

  div {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
  }
}
</style>
