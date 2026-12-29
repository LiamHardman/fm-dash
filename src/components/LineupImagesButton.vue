<!-- Generates the dynamic images of a whole lineup. Players who have one keep it: replacing an
     image is asked for one player at a time, in DynamicImageDialog. -->
<template>
    <q-btn
        v-if="players.length || isRunning"
        unelevated
        no-caps
        color="primary"
        icon="auto_awesome"
        :label="isRunning ? `Generating images: ${finished} of ${jobs.length}` : 'Generate all images'"
        @click="open"
    />

    <q-dialog v-model="show">
        <q-card class="lineup-images" aria-labelledby="lineup-images-title">
            <header class="lineup-images__header">
                <h2 id="lineup-images-title">Dynamic images for {{ title }}</h2>
                <q-btn v-close-popup flat round dense icon="close" aria-label="Close" />
            </header>

            <div class="lineup-images__body">
                <p role="status">{{ summary }}</p>

                <ul class="lineup-images__players">
                    <li v-for="row in rows" :key="uidOf(row.player)">
                        <span>{{ row.player.name }}</span>
                        <span class="lineup-images__status" :class="{ 'lineup-images__status--failed': row.status === 'failed' }">
                            <q-spinner v-if="row.status === 'running'" size="14px" />
                            {{ row.error || STATUS[row.status] }}
                        </span>
                    </li>
                </ul>

                <p v-if="isRunning" class="lineup-images__note">
                    You can close this window. Leaving the page or changing league cancels the images that have not started.
                </p>
                <p v-else-if="todo.length" class="lineup-images__note">
                    Each player gets a pose that suits their position. {{ costNote }}
                </p>

                <footer>
                    <q-btn v-if="isRunning" flat no-caps label="Stop" :disable="stopped" @click="stopped = true" />
                    <q-btn
                        v-else-if="todo.length"
                        unelevated
                        no-caps
                        color="primary"
                        icon="auto_awesome"
                        :label="`Generate ${countOf(todo.length)}`"
                        :disable="!isListed"
                        @click="run"
                    />
                </footer>
            </div>
        </q-card>
    </q-dialog>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { fetchPlayerImage, generatePlayerImage } from '../services/playerImageService'
import { usePlayerImageStore } from '../stores/playerImageStore'
import { useUiStore } from '../stores/uiStore'
import { llmRequestHeaders } from '../utils/llmHeaders'

const props = defineProps({
  players: { type: Array, required: true },
  datasetId: { type: String, default: null },
  // What the lineup is called, as in "Dynamic images for the World XI".
  title: { type: String, required: true },
})

const CENTS_PER_IMAGE = 3
// Each takes 10 to 30 seconds. More at once would soon meet OpenAI's limit of images per minute.
const AT_ONCE = 3
const STATUS = {
  exists: 'Has an image',
  missing: 'No image yet',
  waiting: 'Waiting',
  running: 'Drawing',
  done: 'Done',
  failed: 'Failed',
}

const uiStore = useUiStore()
const imageStore = usePlayerImageStore()
const show = ref(false)
const isListed = ref(false) // whether the server has said who has an image
const isRunning = ref(false)
const stopped = ref(false)
// The run in progress or just finished. It keeps its own players: the lineup can change meanwhile.
const jobs = ref([])

const uidOf = (player) => player.uid || player.UID
const countOf = (count) => `${count} ${count === 1 ? 'image' : 'images'}`
const withStatus = (status) => jobs.value.filter((job) => job.status === status).length

const rows = computed(() =>
  jobs.value.length
    ? jobs.value
    : props.players.map((player) => ({
        player,
        status: imageStore.urlOf(props.datasetId, uidOf(player)) ? 'exists' : 'missing',
      }))
)
const todo = computed(() =>
  rows.value.filter(({ status }) => ['missing', 'failed'].includes(status))
)
const finished = computed(() => withStatus('done') + withStatus('failed'))

const summary = computed(() => {
  if (isRunning.value) {
    return stopped.value
      ? 'Stopping after the images being drawn now.'
      : `${finished.value} of ${jobs.value.length} finished.`
  }
  if (jobs.value.length) {
    const failed = withStatus('failed')
    const left = withStatus('missing')
    return [
      `${countOf(withStatus('done'))} ready.`,
      failed && `${failed} failed.`,
      left && `${left} not started.`,
    ]
      .filter(Boolean)
      .join(' ')
  }
  if (!isListed.value) return 'Checking who has an image.'
  if (!todo.value.length) return 'Every player here already has a dynamic image.'
  const kept = rows.value.length - todo.value.length
  return `${todo.value.length} of ${rows.value.length} players have no dynamic image yet.${kept ? ' The others keep theirs.' : ''}`
})
const costNote = computed(() =>
  uiStore.openaiApiKey
    ? `Uses your OpenAI key, about ${todo.value.length * CENTS_PER_IMAGE} cents in total.`
    : 'Needs an OpenAI API key, which you can add in Settings.'
)

async function open() {
  show.value = true
  if (isRunning.value) return
  jobs.value = []
  isListed.value = false
  await imageStore.load(props.datasetId)
  isListed.value = true
}

/** One of the player's poses that this run has used least, so that a lineup is not all alike. */
function pickPose(poses, used) {
  const usesOf = ({ id }) => used.get(id) ?? 0
  const fewest = Math.min(...poses.map(usesOf))
  const fresh = poses.filter((pose) => usesOf(pose) === fewest)
  const { id } = fresh[Math.floor(Math.random() * fresh.length)]
  used.set(id, fewest + 1)
  return id
}

async function run() {
  if (isRunning.value) return
  const datasetId = props.datasetId
  const headers = llmRequestHeaders(uiStore)
  const used = new Map()
  jobs.value = todo.value.map(({ player }) => ({ player, status: 'waiting', error: '' }))
  const queue = [...jobs.value]
  stopped.value = false
  isRunning.value = true

  const draw = async (job) => {
    job.status = 'running'
    const uid = uidOf(job.player)
    try {
      let { image, poses } = await fetchPlayerImage(datasetId, uid)
      // Someone else may have made one since the list was read.
      if (!image) {
        const options = { pose: pickPose(poses, used), mode: 'new', replace: false }
        image = (await generatePlayerImage(datasetId, uid, options, headers)).image
      }
      imageStore.add(datasetId, image)
      job.status = 'done'
    } catch (error) {
      job.status = 'failed'
      job.error = error.message
      // It would fail for everyone else too.
      if (error.code === 'no_api_key') stopped.value = true
    }
  }
  const work = async () => {
    while (queue.length && !stopped.value) await draw(queue.shift())
  }
  await Promise.all(Array.from({ length: AT_ONCE }, work))

  for (const job of queue) job.status = 'missing'
  isRunning.value = false
}

onBeforeUnmount(() => {
  stopped.value = true
})
</script>

<style lang="scss" scoped>
.lineup-images {
    width: 520px;
    max-width: 95vw;
    background: var(--surface-card);
    color: var(--text-primary);

    &__header {
        display: flex;
        align-items: center;
        gap: 10px;
        padding: 12px 12px 12px 20px;
        border-bottom: 1px solid var(--surface-border);

        h2 {
            flex: 1;
            margin: 0;
            font-size: 1.0625rem;
            line-height: 1.4;
            font-weight: 600;
        }
    }

    &__body {
        display: grid;
        gap: 16px;
        padding: 20px;

        p {
            margin: 0;
        }

        footer {
            display: flex;
            justify-content: flex-end;
        }
    }

    &__players {
        margin: 0;
        padding: 0;
        list-style: none;

        li {
            display: flex;
            justify-content: space-between;
            gap: 16px;
            padding: 6px 0;
            border-bottom: 1px solid var(--surface-border);
        }
    }

    &__status {
        font-size: 0.8125rem;
        color: var(--text-secondary);
        text-align: right;

        &--failed {
            color: var(--q-negative);
        }
    }

    &__note {
        font-size: 0.8125rem;
        color: var(--text-secondary);
    }
}
</style>
