<!-- Exports a list of players as PNG cards in one ZIP, with progress. Cards are rendered off
     screen a few at a time; PNG compression runs on workers (see cards/png-encode-pool.mjs), so
     the page stays responsive throughout. -->
<template>
    <q-dialog :model-value="Boolean(job)" persistent @hide="reset">
        <q-card class="card-export">
            <q-card-section class="card-export__header">
                <q-icon name="photo_library" size="1.4rem" color="primary" />
                <div class="card-export__title">{{ finished ? (exported ? 'Cards ready' : 'Export failed') : 'Exporting cards' }}</div>
            </q-card-section>

            <q-card-section class="card-export__body">
                <div class="card-export__preview" aria-hidden="true">
                    <img v-if="previewUrl" :src="previewUrl" alt="" />
                    <q-spinner v-else color="primary" size="2rem" />
                </div>
                <div class="card-export__status" role="status" aria-live="polite">
                    <div class="card-export__count">{{ done }} of {{ total }} cards</div>
                    <q-linear-progress
                        :value="total ? done / total : 0"
                        color="primary"
                        track-color="grey-4"
                        rounded
                        size="10px"
                        :indeterminate="!done && !finished"
                        class="q-my-sm"
                    />
                    <div class="card-export__detail">
                        <template v-if="finished && !exported">None of the cards could be exported.</template>
                        <template v-else-if="finished">{{ zipName }} has been downloaded.</template>
                        <template v-else-if="zipping">Building the ZIP…</template>
                        <template v-else-if="cancelling">Stopping after the cards in progress…</template>
                        <template v-else-if="inProgress.length">Now: {{ inProgress.join(', ') }}</template>
                        <template v-else>Preparing…</template>
                    </div>
                    <div v-if="remaining && !finished" class="card-export__detail">About {{ remaining }} left</div>
                    <div v-if="failed.length" class="card-export__failed">
                        {{ failed.length }} could not be exported: {{ failed.join(', ') }}
                    </div>
                </div>
            </q-card-section>

            <q-card-actions align="right">
                <q-btn v-if="finished" unelevated no-caps color="primary" label="Close" @click="emit('close')" />
                <q-btn v-else flat no-caps color="primary" label="Cancel" :disable="cancelling || zipping" @click="cancelling = true" />
            </q-card-actions>
        </q-card>
    </q-dialog>

    <!-- Off screen: cards must be in the document to render, but are never seen. -->
    <div v-if="job" class="card-export-stage" aria-hidden="true">
        <template v-for="(player, index) in slots" :key="index">
            <PlayerCards
                v-if="player"
                :ref="(card) => (cards[index] = card)"
                :key="`${index}-${player.uid ?? player.UID ?? player.name}`"
                :player="player"
                :currency-symbol="currencySymbol"
                :dataset-id="datasetId"
            />
        </template>
    </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, shallowReactive, watch } from 'vue'
import { zipPngs } from '../utils/squadCardExport'
// biome-ignore lint/correctness/noUnusedImports: used in template
import PlayerCards from './PlayerCards.vue'

const props = defineProps({
  // { players, zipName } starts an export; null closes the dialog.
  job: { type: Object, default: null },
  datasetId: { type: String, default: null },
  currencySymbol: { type: String, default: '\u00a3' },
})
const emit = defineEmits(['close'])

// Cards rendered at once. Rendering is the main thread's share; more just queues on the workers.
const PARALLEL_CARDS = 3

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

// biome-ignore lint/correctness/noUnusedVariables: used in template
const exported = computed(() => done.value - failed.value.length)
// biome-ignore lint/correctness/noUnusedVariables: used in template
const inProgress = computed(() => slots.filter(Boolean).map((player) => player.name))
// biome-ignore lint/correctness/noUnusedVariables: used in template
const remaining = computed(() => {
  if (done.value < 2 || !startedAt.value) return ''
  const seconds = Math.round(
    ((now.value - startedAt.value) / done.value) * (total.value - done.value)
  )
  if (seconds < 5) return ''
  return seconds < 60 ? `${seconds} seconds` : `${Math.ceil(seconds / 60)} min`
})

function setPreview(blob) {
  if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
  previewUrl.value = blob ? URL.createObjectURL(blob) : ''
}

function download(bytes, name) {
  const url = URL.createObjectURL(new Blob([bytes], { type: 'application/zip' }))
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
        const blob = await cards[slot].exportPng()
        if (!isCurrent()) return
        files.push({ index, name: player.name, data: new Uint8Array(await blob.arrayBuffer()) })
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
    emit('close')
    return
  }
  if (!files.length) {
    finished.value = true
    return
  }
  zipping.value = true
  await new Promise((resolve) => setTimeout(resolve))
  files.sort((a, b) => a.index - b.index)
  download(zipPngs(files), zipName.value)
  zipping.value = false
  finished.value = true
}

function reset({ keepRun = false } = {}) {
  if (!keepRun) run++
  clearInterval(clock)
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
  () => props.job,
  (job) => {
    if (job) start(job)
  }
)
onBeforeUnmount(() => reset())
</script>

<style lang="scss" scoped>
.card-export {
    width: 460px;
    max-width: 95vw;
}
.card-export__header {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding-bottom: 0;
}
.card-export__title {
    font-size: 1.1rem;
    font-weight: 600;
}
.card-export__body {
    display: flex;
    gap: 16px;
    align-items: center;
}
.card-export__preview {
    width: 96px;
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
.card-export__count {
    font-size: 1.2rem;
    font-weight: 600;
}
.card-export__detail {
    font-size: 0.85rem;
    opacity: 0.75;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}
.card-export__failed {
    margin-top: 6px;
    font-size: 0.85rem;
    color: var(--q-negative);
}
.card-export-stage {
    position: fixed;
    left: -10000px;
    top: 0;
    width: 280px;
    pointer-events: none;
}
</style>
