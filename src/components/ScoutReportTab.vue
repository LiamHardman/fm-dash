<template>
    <section>
        <h3 class="detail-heading">AI scout report</h3>

        <div v-if="managedTeamMissing" class="detail-empty">
            <b>Set your managed team first</b>
            The report compares this player with your own squad. Choose your team with
            "Set managed team" on the page of the dataset.
        </div>
        <template v-else>
            <div v-if="positionOptions.length > 1" class="scout-position">
                As
                <SegmentedControl
                    v-model="position"
                    :options="positionOptions"
                    label="Position to scout"
                    @update:model-value="onPositionChange"
                />
            </div>

            <div class="scout-report">
                <p v-if="loading" role="status">{{ loadingMessage }}</p>
                <template v-else-if="report">
                    <div class="scout-report__grade">
                        <span class="grade" :style="{ background: gradeColor(report.subjectGrade) }">{{ report.subjectGrade }}</span>
                        <p>{{ report.subjectGradeRationale }}</p>
                    </div>
                    <div class="scout-report__points">
                        <div v-for="{ title, points } in reportPoints" :key="title">
                            <h4>{{ title }}</h4>
                            <ul>
                                <li v-for="(point, i) in points" :key="i">{{ point }}</li>
                            </ul>
                        </div>
                    </div>
                </template>
                <p v-else-if="!error">
                    No report as {{ position }} yet. It gives a grade with the reasoning, pros and cons, and graded
                    alternatives.
                </p>
                <p v-if="error" role="alert" class="scout-report__error">{{ error }}</p>
                <div v-if="!loading" class="scout-report__actions">
                    <button
                        type="button"
                        class="detail-button"
                        :class="{ 'detail-button--primary': !report }"
                        :disabled="regenerating"
                        @click="generateReport"
                    >
                        {{ buttonLabel }}
                    </button>
                    <span v-if="report?.generatedAt">Scouted {{ relativeTime(report.generatedAt) }}</span>
                </div>
            </div>

            <dl class="scout-stars">
                <div>
                    <dt>Against your squad</dt>
                    <dd><StarRating :stars="stars.squadStars" /></dd>
                </div>
                <div>
                    <dt>Against their division</dt>
                    <dd><StarRating :stars="stars.divisionStars" /></dd>
                </div>
            </dl>

            <template v-if="report">
                <h3 class="detail-heading">Alternatives in the report</h3>
                <p v-if="report.comparablePlayers.length === 0" class="detail-note">None were found.</p>
                <div v-else class="detail-table">
                    <table>
                        <thead>
                            <tr>
                                <th class="text-left">Player</th>
                                <th>Age</th>
                                <th>Value</th>
                                <th>Weekly wage</th>
                                <th class="text-left">Squad</th>
                                <th class="text-left">Division</th>
                                <th>Grade</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="p in report.comparablePlayers" :key="p.uid">
                                <td class="text-left">
                                    <button type="button" class="detail-link" @click="openComparablePlayer(p.uid)">{{ p.name }}</button>
                                    <small>{{ p.club }}</small>
                                </td>
                                <td>{{ p.age }}</td>
                                <td>{{ valueText(p, currencySymbol) }}</td>
                                <td>{{ wageText(p, currencySymbol) }}</td>
                                <td><StarRating :stars="p.squadStars" /></td>
                                <td><StarRating :stars="p.divisionStars" /></td>
                                <td><span class="grade grade--small" :style="{ background: gradeColor(p.grade) }">{{ p.grade }}</span></td>
                            </tr>
                        </tbody>
                    </table>
                </div>
            </template>
        </template>
    </section>
</template>

<script>
import { computed, defineComponent, onMounted, onUnmounted, ref, watch } from 'vue'
import SegmentedControl from '../pages/performance/components/SegmentedControl.vue'
import { usePlayerStore } from '../stores/playerStore'
import { useScoutReportStore } from '../stores/scoutReportStore'
import { useUiStore } from '../stores/uiStore'
import { llmRequestHeaders } from '../utils/llmHeaders'
import { valueText, wageText } from '../utils/playerFacts'
import { consumeSSEStream } from '../utils/sseClient'
import StarRating from './StarRating.vue'

const FUNNY_LOADING_MESSAGES = [
  'Finding the next robotic striker...',
  'Checking the wage demands...',
  'Asking around the boot room...',
  'Cross-referencing scouting reports...',
  'Arguing with the chairman about the budget...',
  'Timing a sprint over 30 metres...',
  'Watching one more clip, just to be sure...',
]

const GRADE_COLORS = {
  'A+': '#16a34a',
  A: '#22c55e',
  'B+': '#3b82f6',
  B: '#60a5fa',
  'C+': '#f59e0b',
  C: '#f97316',
  D: '#ef4444',
}

export default defineComponent({
  name: 'ScoutReportTab',
  components: { SegmentedControl, StarRating },
  props: {
    player: { type: Object, required: true },
    datasetId: { type: String, required: true },
    currencySymbol: { type: String, default: '$' },
    // Optional: short position code to open on, e.g. from the Scouting Book's "open full
    // report" action (a book row is keyed by player+position, so it should land on that
    // exact position, not just the player's own default one). Falls back to the player's
    // own default position when omitted.
    initialPosition: { type: String, default: '' },
  },
  emits: ['open'],
  setup(props, { emit }) {
    const uiStore = useUiStore()
    const scoutReportStore = useScoutReportStore()
    const playerStore = usePlayerStore()

    const playerUid = computed(() => props.player.uid ?? props.player.UID)
    const positionOptions = computed(() => {
      const shorts = props.player.shortPositions || props.player.ShortPositions || []
      return shorts.map((p) => ({ label: p, value: p }))
    })

    function defaultPosition() {
      if (props.initialPosition) return props.initialPosition
      const shorts = props.player.shortPositions || props.player.ShortPositions || []
      return shorts[0] || ''
    }

    const position = ref(defaultPosition())
    const stars = ref({ squadStars: 0, divisionStars: 0 })
    const report = ref(null)
    const loading = ref(false)
    const regenerating = ref(false)
    const error = ref(null)
    const managedTeamMissing = ref(false)
    const loadingMessage = ref(FUNNY_LOADING_MESSAGES[0])
    let loadingMessageTimer = null

    function relativeTime(iso) {
      const diffMs = Date.now() - new Date(iso).getTime()
      const days = Math.floor(diffMs / 86400000)
      if (days <= 0) {
        const hours = Math.floor(diffMs / 3600000)
        if (hours <= 0) return 'just now'
        return hours === 1 ? '1 hour ago' : `${hours} hours ago`
      }
      if (days === 1) return 'yesterday'
      return `${days} days ago`
    }

    // The user may choose another player or position while a request runs.
    const isShown = (uid, pos) => uid === playerUid.value && pos === position.value

    // fetchPersistedReport reads the backend's saved report (Scout Report v2 map ticket
    // 01's GET /api/scout-report/{datasetId}) — the source of truth for both initial
    // mount and position toggles (ticket 04), replacing what used to be an
    // in-session-only cache check. Returns null on any non-2xx (typically 404, "never
    // scouted at this position").
    async function fetchPersistedReport(uid, pos) {
      if (!uid || !pos) return null
      try {
        const params = new URLSearchParams({ playerUid: uid, position: pos })
        const res = await fetch(`/api/scout-report/${props.datasetId}?${params}`)
        if (!res.ok) return null
        return await res.json()
      } catch (e) {
        console.error('[ScoutReportTab] failed to fetch persisted report', e)
        return null
      }
    }

    // loadReportFor checks the session cache first (a pure request-dedup layer in front
    // of the backend now, not the source of truth — ticket 04), then falls back to the
    // backend GET. Returns true if a report was found and set, false otherwise.
    async function loadReportFor(uid, pos) {
      const cached = scoutReportStore.get(props.datasetId, uid, pos)
      if (cached) {
        report.value = cached
        return true
      }
      const persisted = await fetchPersistedReport(uid, pos)
      if (persisted) {
        if (isShown(uid, pos)) report.value = persisted
        scoutReportStore.set(props.datasetId, uid, pos, persisted)
        return true
      }
      return false
    }

    const reportPoints = computed(() => [
      { title: 'Pros', points: report.value.pros },
      { title: 'Cons', points: report.value.cons },
    ])
    const buttonLabel = computed(() => {
      if (regenerating.value) return 'Generating…'
      if (report.value) return 'Generate again'
      return error.value ? 'Try again' : 'Generate report'
    })

    function gradeColor(grade) {
      return GRADE_COLORS[grade] || '#64748b'
    }

    function openComparablePlayer(uid) {
      const target = String(uid)
      const found = (playerStore.allPlayers || []).find((p) => String(p.uid ?? p.UID) === target)
      if (found) emit('open', found)
    }

    function startLoadingMessages() {
      let idx = 0
      loadingMessageTimer = setInterval(() => {
        idx = (idx + 1) % FUNNY_LOADING_MESSAGES.length
        loadingMessage.value = FUNNY_LOADING_MESSAGES[idx]
      }, 1400)
    }
    function stopLoadingMessages() {
      clearInterval(loadingMessageTimer)
    }

    async function fetchStars() {
      if (!playerUid.value || !position.value) return
      try {
        const params = new URLSearchParams({ playerUid: playerUid.value, position: position.value })
        const res = await fetch(`/api/scout-report-stars/${props.datasetId}?${params}`)
        if (res.status === 400) {
          managedTeamMissing.value = true
          return
        }
        if (!res.ok) return
        managedTeamMissing.value = false
        stars.value = await res.json()
      } catch (e) {
        console.error('[ScoutReportTab] failed to fetch stars', e)
      }
    }

    async function generateReport() {
      if (!playerUid.value || !position.value || managedTeamMissing.value) return
      // A report already on screen stays visible with an in-place "Regenerating…"
      // indicator (ticket 04's UX upgrade) rather than blanking to the full skeleton —
      // that skeleton is now reserved for the genuine first-generation case.
      const uid = playerUid.value
      const pos = position.value
      const hasExistingReport = !!report.value
      if (hasExistingReport) {
        regenerating.value = true
      } else {
        loading.value = true
      }
      error.value = null
      startLoadingMessages()
      try {
        const res = await fetch(`/api/scout-report/${props.datasetId}`, {
          method: 'POST',
          headers: llmRequestHeaders(uiStore),
          body: JSON.stringify({ playerUid: String(uid), position: pos }),
        })
        if (!res.ok || !res.body) {
          let message = `Unexpected error (${res.status}).`
          try {
            const body = await res.json()
            if (body?.error) message = body.error
          } catch (_e) {}
          error.value = message
          return
        }
        await consumeSSEStream(res, {
          done: (data) => {
            if (isShown(uid, pos)) report.value = data
            scoutReportStore.set(props.datasetId, uid, pos, data)
          },
          error: (payload) => {
            error.value = payload.message || 'Something went wrong.'
          },
        })
      } catch (e) {
        console.error('[ScoutReportTab] request threw', e)
        error.value = 'Could not reach the server. Check your connection and try again.'
      } finally {
        loading.value = false
        regenerating.value = false
        stopLoadingMessages()
      }
    }

    async function onPositionChange() {
      fetchStars()
      error.value = null
      report.value = null
      // Backend-GET-first (ticket 04): a persisted report for this position — from any
      // prior session, or from a chat-triggered generation — now shows instantly. Still
      // no auto-generate when nothing's been scouted at this position yet (decided:
      // explicit Regenerate only) — the dashboard just shows the controls until pressed.
      await loadReportFor(playerUid.value, position.value)
    }

    onMounted(async () => {
      await fetchStars()
      if (managedTeamMissing.value) return
      await loadReportFor(playerUid.value, position.value)
    })
    onUnmounted(stopLoadingMessages)

    watch(
      () => [playerUid.value, props.datasetId],
      () => {
        position.value = defaultPosition()
        report.value = null
        onPositionChange()
      }
    )

    return {
      position,
      positionOptions,
      stars,
      report,
      loading,
      regenerating,
      error,
      managedTeamMissing,
      loadingMessage,
      reportPoints,
      buttonLabel,
      gradeColor,
      relativeTime,
      generateReport,
      onPositionChange,
      valueText,
      wageText,
      openComparablePlayer,
    }
  },
})
</script>

<style lang="scss" scoped>
.scout-position {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 8px 0;
    color: var(--text-secondary);
}

.scout-report {
    margin: 10px 0 16px;
    padding: 16px;
    border: 1px solid var(--surface-border-strong);
    border-radius: var(--radius-md);

    p {
        max-width: 66ch;
        margin: 0;
    }

    &__grade {
        display: flex;
        align-items: center;
        gap: 16px;
        margin-bottom: 14px;
    }

    &__points {
        display: grid;
        grid-template-columns: 1fr 1fr;
        gap: 20px;

        h4 {
            margin: 0 0 4px;
            font-size: 0.9375rem;
            font-weight: 650;
            line-height: 1.4;
            letter-spacing: normal;
        }

        ul {
            margin: 0;
            padding-left: 18px;
        }

        @media (max-width: 600px) {
            grid-template-columns: 1fr;
        }
    }

    &__error {
        color: var(--q-negative);
    }

    &__actions {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 12px;
        margin-top: 12px;
        color: var(--text-secondary);
        font-size: 0.8125rem;
    }
}

.scout-stars {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 26px;
    margin: 0 0 18px;

    dt {
        color: var(--text-secondary);
        font-size: 0.8125rem;
    }

    dd {
        margin: 0;
    }
}

.grade {
    padding: 10px 16px;
    border-radius: 12px;
    color: #0b1120;
    font-size: 1.375rem;
    font-weight: 700;
    line-height: 1;

    &--small {
        padding: 3px 7px;
        border-radius: 6px;
        font-size: 0.6875rem;
    }
}
</style>
