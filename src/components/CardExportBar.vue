<!-- Runs the squad card export (cardExportStore) and shows its progress in a small floating bar.
     Mounted once in App.vue, so the export carries on while the user uses the rest of the app.
     Cards are prepared here a few at a time; workers draw, compress and zip them (see
     cards/export-pool.mjs), so the page stays responsive throughout. -->
<template>
    <q-page-sticky v-if="job" position="top" :offset="[0, 12]" class="card-export-sticky">
        <div class="card-export" :class="{ 'card-export--failed': finished && !exported }" role="status" aria-live="polite">
            <div class="card-export__preview" aria-hidden="true">
                <img v-if="previewUrl" :src="previewUrl" alt="" />
                <q-icon v-else-if="finished" name="error_outline" color="negative" size="20px" />
                <q-spinner v-else color="primary" size="18px" />
            </div>

            <div class="card-export__status">
                <div class="card-export__line">
                    <span class="card-export__title">{{ title }}</span>
                    <span class="card-export__count">{{ done }} / {{ total }}</span>
                    <span v-if="remaining && !finished && !cancelling" class="card-export__eta">· about {{ remaining }} left</span>
                </div>
                <q-linear-progress
                    :value="total ? done / total : 0"
                    :indeterminate="!done && !finished"
                    :color="finished && !exported ? 'negative' : 'primary'"
                    rounded
                    size="4px"
                    class="card-export__bar"
                />
                <div class="card-export__detail">
                    <template v-if="finished && !exported">None of the cards could be exported.</template>
                    <template v-else-if="finished">{{ zipName }} has been downloaded.</template>
                    <template v-else-if="zipping">Building the ZIP…</template>
                    <template v-else-if="cancelling">Stopping after the cards in progress…</template>
                    <template v-else-if="inProgress.length">{{ inProgress.join(', ') }}</template>
                    <template v-else>Preparing…</template>
                </div>
            </div>

            <span v-if="failed.length" class="card-export__failed">
                <q-icon name="warning" size="16px" />
                {{ failed.length }}
                <q-tooltip max-width="320px">Could not be exported: {{ failed.join(', ') }}</q-tooltip>
            </span>

            <q-btn
                v-if="finished"
                flat
                round
                dense
                size="sm"
                icon="close"
                aria-label="Dismiss"
                @click="store.clear()"
            />
            <q-btn
                v-else
                flat
                dense
                no-caps
                size="sm"
                label="Cancel"
                :disable="cancelling || zipping"
                @click="cancelling = true"
            />
        </div>
    </q-page-sticky>

    <!-- Never seen: these load each card's data and images, and export it. -->
    <div v-if="job" class="card-export-stage" aria-hidden="true">
        <template v-for="(player, index) in slots" :key="index">
            <PlayerCards
                v-if="player"
                :ref="(card) => (cards[index] = card)"
                :key="`${index}-${player.uid ?? player.UID ?? player.name}`"
                :player="player"
                :currency-symbol="job.currencySymbol"
                :dataset-id="job.datasetId"
                export-only
            />
        </template>
    </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, shallowReactive, watch } from 'vue'
import { POOL_SIZE } from '../cards/export-pool.mjs'
import { useCardExportStore } from '../stores/cardExportStore'
import { cardFileName } from '../utils/squadCardExport'
import { zipCards } from '../utils/zipCards'
// biome-ignore lint/correctness/noUnusedImports: used in template
import PlayerCards from './PlayerCards.vue'

// One more than the workers can draw at once, so that the next card is ready when one frees up.
const PARALLEL_CARDS = POOL_SIZE + 1
// A successful export's bar clears itself after this long; one with failures stays until dismissed.
const SUCCESS_DISMISS_MS = 8000

const store = useCardExportStore()
// biome-ignore lint/correctness/noUnusedVariables: used in template
const job = computed(() => store.job)

const slots = shallowReactive([])
// The rendered card in each slot; plain, as component instances need no reactivity.
const cards = []
const done = ref(0)
const total = ref(0)
const failed = ref([])
const zipName = ref('')
const previewUrl = ref('')
const cancelling = ref(false)
const zipping = ref(false)
const finished = ref(false)
const startedAt = ref(0)
const now = ref(0)
let run = 0
let clock = null
let dismissTimer = null

const exported = computed(() => done.value - failed.value.length)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const title = computed(() => {
  if (!finished.value) return 'Exporting cards'
  return exported.value ? 'Cards ready' : 'Export failed'
})
// biome-ignore lint/correctness/noUnusedVariables: used in template
const inProgress = computed(() => slots.filter(Boolean).map((player) => player.name))
// biome-ignore lint/correctness/noUnusedVariables: used in template
const remaining = computed(() => {
  if (done.value < 2 || !startedAt.value) return ''
  const seconds = Math.round(
    ((now.value - startedAt.value) / 1000 / done.value) * (total.value - done.value)
  )
  if (seconds < 5) return ''
  return seconds < 60 ? `${seconds}s` : `${Math.ceil(seconds / 60)} min`
})

function setPreview(blob) {
  if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
  previewUrl.value = blob ? URL.createObjectURL(blob) : ''
}

function download(zip, name) {
  const url = URL.createObjectURL(zip)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = name
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  setTimeout(() => URL.revokeObjectURL(url), 10000)
}

async function start({ players, zipName: name }) {
  const current = ++run
  const isCurrent = () => current === run
  const roster = [...players]
  const files = []
  let next = 0
  reset({ keepRun: true })
  total.value = roster.length
  zipName.value = name
  startedAt.value = now.value = Date.now()
  clock = setInterval(() => {
    now.value = Date.now()
  }, 1000)

  const worker = async (slot) => {
    while (isCurrent() && !cancelling.value && next < roster.length) {
      const index = next++
      const player = roster[index]
      slots[slot] = player
      await nextTick()
      try {
        if (!cards[slot]) throw new Error('The card did not render.')
        const blob = await cards[slot].exportCard()
        if (!isCurrent()) return
        files.push({ index, name: cardFileName(player), blob })
        setPreview(blob)
      } catch {
        if (isCurrent()) failed.value = [...failed.value, player.name]
      }
      if (!isCurrent()) return
      done.value++
      slots[slot] = null
      // Let the page paint between cards.
      await new Promise((resolve) => setTimeout(resolve))
    }
  }
  await Promise.all(
    Array.from({ length: Math.min(PARALLEL_CARDS, roster.length) }, (_, slot) => worker(slot))
  )
  if (!isCurrent()) return
  clearInterval(clock)
  if (cancelling.value) {
    store.clear()
    return
  }
  if (files.length) {
    zipping.value = true
    files.sort((a, b) => a.index - b.index)
    const zip = await zipCards(files.map(({ name, blob }) => ({ name, blob })))
    if (!isCurrent()) return
    download(zip, zipName.value)
    zipping.value = false
  }
  finished.value = true
  if (files.length && !failed.value.length) {
    dismissTimer = setTimeout(() => isCurrent() && store.clear(), SUCCESS_DISMISS_MS)
  }
}

function reset({ keepRun = false } = {}) {
  if (!keepRun) run++
  clearInterval(clock)
  clearTimeout(dismissTimer)
  slots.splice(0)
  cards.length = 0
  done.value = 0
  total.value = 0
  failed.value = []
  cancelling.value = false
  zipping.value = false
  finished.value = false
  startedAt.value = 0
  setPreview(null)
}

watch(
  () => store.job,
  (request) => {
    if (request) start(request)
    else reset()
  },
  { immediate: true }
)
onBeforeUnmount(() => reset())
</script>

<style lang="scss" scoped>
.card-export-sticky {
    z-index: 2100;
}
.card-export {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 420px;
    max-width: calc(100vw - 32px);
    padding: 8px 10px 8px 8px;
    border-radius: 12px;
    background: var(--q-dark-page, #1d1d1d);
    color: #fff;
    box-shadow: 0 8px 28px rgba(0, 0, 0, 0.35);
    font-size: 0.8rem;
}
.card-export--failed {
    outline: 1px solid var(--q-negative);
}
.card-export__preview {
    width: 30px;
    aspect-ratio: 1100 / 1536;
    flex-shrink: 0;
    display: grid;
    place-items: center;
    img {
        width: 100%;
        height: 100%;
        object-fit: contain;
    }
}
.card-export__status {
    flex: 1;
    min-width: 0;
}
.card-export__line {
    display: flex;
    align-items: baseline;
    gap: 6px;
    white-space: nowrap;
}
.card-export__title {
    font-weight: 600;
    font-size: 0.85rem;
}
.card-export__count {
    font-variant-numeric: tabular-nums;
}
.card-export__eta {
    opacity: 0.7;
    overflow: hidden;
    text-overflow: ellipsis;
}
.card-export__bar {
    margin: 4px 0 3px;
}
.card-export__detail {
    opacity: 0.7;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}
.card-export__failed {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    color: var(--q-warning);
    font-weight: 600;
    cursor: default;
}
.card-export-stage {
    position: fixed;
    visibility: hidden;
    width: 0;
    height: 0;
    overflow: hidden;
    contain: strict;
}
</style>
