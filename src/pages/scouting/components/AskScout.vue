<template>
  <section class="scout">
    <div v-if="phase === 'loading'" class="scout__wait" role="status">
      <q-spinner color="primary" size="48px" />
      <h2>Your scout is looking</h2>
      <p>Checking the market against your brief. This can take up to a minute.</p>
    </div>

    <ScoutReport
      v-else-if="report"
      ref="reportView"
      :report="report"
      :budget="reportBudget"
      :team="team.club"
      :players="reportPlayers"
      :currency-symbol="currencySymbol"
      :dataset-id="datasetId"
      @open="$emit('open', $event)"
      @compare="$emit('compare', $event)"
      @restart="report = null"
    />

    <div v-else class="scout__form">
      <form @submit.prevent="ask">
        <h2>Ask the scout</h2>
        <p>Uses your squad and the fee and wage above. With no positions, the scout decides what the squad needs.</p>

        <div class="scout__field">
          <span>Squad status</span>
          <SegmentedControl v-model="brief.squadStatus" :options="SQUAD_STATUSES" label="Squad status" />
        </div>

        <div class="scout__field">
          <span>Positions, and up to five attributes that matter most in each</span>
          <div v-for="(row, i) in brief.positions" :key="i" class="scout__position">
            <q-select
              v-model="row.position"
              v-bind="selectStyle"
              :options="POSITION_OPTIONS"
              label="Position"
              emit-value
              map-options
              options-dense
            />
            <q-select
              v-model="row.attributes"
              v-bind="selectStyle"
              :options="ATTRIBUTES"
              label="Attributes"
              multiple
              use-chips
              :max-values="5"
              options-dense
            />
            <q-btn flat no-caps label="Remove" :aria-label="`Remove position ${i + 1}`" @click="brief.positions.splice(i, 1)" />
          </div>
          <q-btn outline no-caps label="Add a position" @click="addPosition(null)" />
        </div>

        <label class="scout__field">
          <span>Kind of player</span>
          <q-input v-model="brief.playerProfile" outlined dense placeholder="e.g. proven, a wonderkid, great value" />
        </label>
        <label class="scout__field">
          <span>Anything else?</span>
          <q-input v-model="brief.freeText" outlined dense autogrow type="textarea" />
        </label>

        <div class="scout__submit">
          <q-btn unelevated no-caps color="primary" type="submit" label="Ask the scout" :disable="Boolean(blocker)" />
          <p v-if="blocker">{{ blocker }}</p>
          <p v-else-if="error" role="alert" class="scout__error">{{ error }}</p>
        </div>
      </form>

      <aside>
        <template v-if="!hasApiKey">
          <b>This one needs an OpenAI key</b>
          <p>None is saved in this browser. It still works if your server has its own. The other four views never need one.</p>
          <q-btn v-if="openSettings" outline no-caps label="Add a key in Settings" @click="openSettings" />
        </template>
        <p>You get back, for each position:</p>
        <ul>
          <li>One main pick with a verdict out of 100</li>
          <li>Strengths and watch-outs</li>
          <li>Fee and wage against your budget</li>
          <li>A comparison with your closest player</li>
          <li>Runners-up and the full list considered</li>
        </ul>
      </aside>
    </div>
  </section>
</template>

<script>
import { computed, defineComponent, inject, reactive, ref, shallowRef } from 'vue'
import { useSelectStyle } from '../../../composables/useSelectStyle'
import { fetchPlayersByUid } from '../../../services/datasetPlayers'
import { useUiStore } from '../../../stores/uiStore'
import { apiUrl } from '../../../utils/apiEndpoint'
import { llmRequestHeaders } from '../../../utils/llmHeaders'
import { consumeSSEStream } from '../../../utils/sseClient'
import SegmentedControl from '../../performance/components/SegmentedControl.vue'
import { POSITION_OPTIONS } from '../need'
import ScoutReport from './ScoutReport.vue'

const SQUAD_STATUSES = [
  { label: 'Star player', value: 'star' },
  { label: 'Regular starter', value: 'regular_starter' },
  { label: 'Rotation option', value: 'rotation' },
]

const ATTRIBUTES = [
  'Acceleration',
  'Pace',
  'Strength',
  'Stamina',
  'Natural Fitness',
  'Balance',
  'Jumping Reach',
  'Agility',
  'Aggression',
  'Anticipation',
  'Bravery',
  'Composure',
  'Concentration',
  'Decisions',
  'Determination',
  'Flair',
  'Leadership',
  'Off The Ball',
  'Positioning',
  'Team Work',
  'Vision',
  'Work Rate',
  'Corners',
  'Crossing',
  'Dribbling',
  'Finishing',
  'First Touch',
  'Free Kick Taking',
  'Heading',
  'Long Shots',
  'Long Throws',
  'Marking',
  'Passing',
  'Penalty Taking',
  'Tackling',
  'Technique',
  'Aerial Reach',
  'Command Of Area',
  'Communication',
  'Eccentricity',
  'Handling',
  'Kicking',
  'One On Ones',
  'Reflexes',
  'Rushing Out (Tendency)',
  'Throwing',
  'Punching',
]

export default defineComponent({
  name: 'AskScout',
  components: { ScoutReport, SegmentedControl },
  props: {
    datasetId: { type: String, required: true },
    team: { type: Object, default: null },
    teamFromFile: { type: Boolean, default: false },
    position: { type: String, default: null }, // what the page is looking at
    fee: { type: Number, default: null },
    wage: { type: Number, default: null },
    maxFee: { type: Number, required: true },
    maxWage: { type: Number, required: true },
    currencySymbol: { type: String, required: true },
  },
  emits: ['open', 'compare'],
  setup(props) {
    const uiStore = useUiStore()
    const phase = ref('form')
    const error = ref('')
    const report = shallowRef(null)
    const reportView = ref(null)
    const reportBudget = shallowRef(null)
    const reportPlayers = shallowRef(new Map()) // those the report names, by uid
    const brief = reactive({
      squadStatus: 'regular_starter',
      positions: [],
      playerProfile: '',
      freeText: '',
    })
    const addPosition = (position) => brief.positions.push({ position, attributes: [] })
    if (props.position) addPosition(props.position)

    // What the server would refuse.
    const blocker = computed(() => {
      if (props.teamFromFile) return "The scout can only see this save's teams."
      if (!props.team) return 'Choose your team first, at the top of the page.'
      if (props.wage === 0) return 'The scout needs a wage above zero.'
      return ''
    })

    // The texts of the report stand on their own when the players cannot be loaded.
    async function loadReportPlayers() {
      const uids = report.value.recommendations
        .flatMap((r) => [
          r.mainPick,
          r.closestSquadPlayer,
          ...(r.runnersUp || []),
          ...(r.playersConsidered || []),
        ])
        .flatMap((named) => named?.uid ?? [])
      try {
        reportPlayers.value = await fetchPlayersByUid(props.datasetId, uids)
      } catch (e) {
        console.error('The players of the report could not be loaded', e)
      }
    }

    async function ask() {
      if (blocker.value || phase.value === 'loading') return
      phase.value = 'loading'
      error.value = ''
      // The server wants numbers, so no limit is the highest amount in the save. A fee of 0 asks for free agents only.
      const budget = {
        fee: Math.round(props.fee ?? Math.max(1, props.maxFee)),
        wage: Math.round(props.wage ?? Math.max(1, props.maxWage)),
      }
      const fail = (message) => {
        error.value = message
      }
      try {
        const url = apiUrl(`/api/who-to-sign/${encodeURIComponent(props.datasetId)}`)
        const response = await fetch(url, {
          method: 'POST',
          headers: llmRequestHeaders(uiStore),
          body: JSON.stringify({
            team: props.team.club,
            maxTransferBudget: budget.fee,
            maxWageBudget: budget.wage,
            squadStatus: brief.squadStatus,
            positions: brief.positions.filter(({ position }) => position),
            playerProfile: brief.playerProfile,
            freeText: brief.freeText,
          }),
        })
        if (!response.ok || !response.body) {
          const body = await response.json().catch(() => null)
          fail(body?.error || `The scout could not answer (error ${response.status}).`)
          return
        }
        let answered = false
        await consumeSSEStream(response, {
          done: (data) => {
            answered = true
            if (data?.recommendations?.length) {
              reportPlayers.value = new Map()
              report.value = data
              reportBudget.value = budget
            } else fail('The scout found nobody to recommend. Try a wider brief.')
          },
          error: (payload) => {
            answered = true
            fail(payload.message || 'Something went wrong.')
          },
        })
        if (report.value && !error.value) await loadReportPlayers()
        if (!answered) fail('The scout stopped before answering. Try again.')
      } catch (e) {
        console.error('Asking the scout failed', e)
        fail('Could not reach the server. Check your connection and try again.')
      } finally {
        phase.value = 'form'
      }
    }

    return {
      ATTRIBUTES,
      POSITION_OPTIONS,
      SQUAD_STATUSES,
      hasApiKey: computed(() => Boolean(uiStore.openaiApiKey)),
      openSettings: inject('openSettings', null),
      selectStyle: useSelectStyle(),
      phase,
      error,
      report,
      reportView,
      openBeside: (player, step) => reportView.value?.openBeside(player, step),
      reportBudget,
      reportPlayers,
      brief,
      addPosition,
      blocker,
      ask,
    }
  },
})
</script>

<style lang="scss" scoped>
.scout {
  container-type: inline-size;
  padding: 20px;
  border: 1px solid var(--surface-border);
  border-radius: var(--radius-md);
  background: var(--surface-card);
  color: var(--text-secondary);

  h2 {
    margin: 0 0 4px;
    font-size: 1.15rem;
    font-weight: 700;
    line-height: 1.3;
    color: var(--text-primary);
  }

  &__wait {
    display: grid;
    justify-items: center;
    padding: 72px 16px;
    text-align: center;

    h2 {
      margin-top: 16px;
    }
  }

  &__form {
    display: grid;
    grid-template-columns: minmax(0, 1.8fr) minmax(0, 1fr);
    gap: 40px;
  }

  form {
    display: grid;
    gap: 18px;

    > p {
      margin: -14px 0 0;
    }
  }

  &__field {
    display: grid;
    justify-items: start;
    gap: 6px;

    > span {
      font-size: 0.82rem;
    }

    > .q-field {
      width: 100%;
    }
  }

  &__position {
    display: grid;
    grid-template-columns: minmax(150px, 1fr) minmax(0, 2fr) auto;
    gap: 10px;
    width: 100%;
  }

  &__submit {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;

    p {
      margin: 0;
      font-size: 0.85rem;
    }
  }

  &__error {
    color: var(--scout-worse);
  }

  aside {
    align-self: start;
    padding-left: 18px;
    border-left: 1px solid var(--surface-border-strong);

    b {
      color: var(--text-primary);
    }

    p {
      margin: 4px 0 12px;
    }

    .q-btn {
      margin-bottom: 18px;
    }
  }

  ul {
    margin: 0;
    padding-left: 18px;
    line-height: 1.7;
  }

  @container (max-width: 760px) {
    &__form {
      grid-template-columns: minmax(0, 1fr);
      gap: 24px;
    }

    aside {
      padding: 18px 0 0;
      border-top: 1px solid var(--surface-border-strong);
      border-left: 0;
    }
  }

  @container (max-width: 480px) {
    &__position {
      grid-template-columns: minmax(0, 1fr) auto;

      > :nth-child(2) {
        grid-row: 2;
        grid-column: 1 / -1;
      }
    }
  }
}
</style>
