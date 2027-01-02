<!-- Generates a player's dynamic card image: pick a pose, see what the model is told, and confirm
     before replacing an image that exists. Nothing is generated until the button is pressed. -->
<template>
    <q-dialog :model-value="show" @hide="$emit('close')">
        <q-card class="dynamic-image" :aria-label="`Dynamic image of ${player.name}`">
            <header class="dynamic-image__header">
                <h2>Dynamic image</h2>
                <span>{{ player.name }}</span>
                <q-btn v-close-popup flat round dense icon="close" aria-label="Close" />
            </header>

            <div class="dynamic-image__body">
                <div class="dynamic-image__preview" :aria-busy="state.isGenerating">
                    <PlayerCards v-bind="cardProps" :player-face-url="state.imageUrl || cardProps.playerFaceUrl" />
                    <div v-if="state.isGenerating" class="dynamic-image__progress" role="status">
                        <q-spinner size="32px" />
                        Drawing {{ player.name }}. This usually takes 10 to 30 seconds.
                    </div>
                </div>

                <div class="dynamic-image__options">
                    <p v-if="state.loadError" role="alert" class="dynamic-image__error">
                        {{ state.loadError }}
                        <button type="button" class="dynamic-image__link" @click="state.load()">Try again</button>
                    </p>
                    <template v-else-if="state.info">
                        <section>
                            <div class="dynamic-image__face">
                                <img v-if="!faceMissing" :src="faceUrl" alt="" @load="onFaceLoad" @error="onFaceError" />
                                <q-toggle
                                    v-model="useFace"
                                    label="Use current player face"
                                    :disable="faceMissing || state.isGenerating"
                                />
                            </div>
                            <p class="dynamic-image__note">
                                <template v-if="faceMissing">This player has no face picture to use.</template>
                                <template v-else-if="useFace">
                                    This picture is sent to OpenAI instead of the player's age, nationality and looks.
                                </template>
                                <template v-else>Draw from the player's picture instead of the details below.</template>
                            </p>
                        </section>

                        <section v-if="!useFace">
                            <h3>From the save</h3>
                            <dl class="dynamic-image__facts">
                                <div v-for="[name, value] in facts" :key="name">
                                    <dt>{{ name }}</dt>
                                    <dd>{{ value }}</dd>
                                </div>
                            </dl>
                            <p v-if="!hasAppearance" class="dynamic-image__note">
                                This dataset has no ethnicity or hair, so the model only knows the nationality and age.
                                Import the save again to add them.
                            </p>
                        </section>

                        <section>
                            <h3 id="dynamic-image-pose">Pose</h3>
                            <div class="dynamic-image__choices" role="radiogroup" aria-labelledby="dynamic-image-pose">
                                <label v-for="option in state.info.poses" :key="option.id">
                                    <input v-model="pose" type="radio" name="dynamic-image-pose" :value="option.id" :disabled="state.isGenerating" />
                                    <span>{{ option.label }}</span>
                                </label>
                            </div>
                        </section>

                        <section v-if="state.image && !useFace">
                            <h3 id="dynamic-image-mode">Face</h3>
                            <div class="dynamic-image__choices" role="radiogroup" aria-labelledby="dynamic-image-mode">
                                <label v-for="option in MODES" :key="option.value">
                                    <input v-model="mode" type="radio" name="dynamic-image-mode" :value="option.value" :disabled="state.isGenerating" />
                                    <span>{{ option.label }}</span>
                                </label>
                            </div>
                            <p v-if="mode === 'edit'" class="dynamic-image__note">
                                <template v-if="yearsOlder">
                                    This image shows {{ player.name }} at {{ state.image.age }}. The new one ages the face to {{ player.age }}.
                                </template>
                                Small details can still change.
                            </p>
                        </section>

                        <p v-if="state.generateError" role="alert" class="dynamic-image__error">{{ state.generateError }}</p>

                        <div v-if="isConfirming" class="dynamic-image__confirm" role="alertdialog" aria-labelledby="dynamic-image-confirm">
                            <p id="dynamic-image-confirm">
                                <b>{{ player.name }} already has a dynamic image.</b>
                                <template v-if="state.info.carriedOver">
                                    It comes from an earlier version of this save, which keeps it. Generating another one replaces it here.
                                </template>
                                <template v-else>
                                    Generating another one replaces it, and the current one can't be brought back.
                                </template>
                            </p>
                            <q-btn flat no-caps label="Keep current image" @click="isConfirming = false" />
                            <q-btn unelevated no-caps color="negative" label="Replace image" @click="generate(true)" />
                        </div>
                        <footer v-else>
                            <q-btn
                                unelevated
                                no-caps
                                color="primary"
                                icon="auto_awesome"
                                :label="state.image ? 'Generate again' : 'Generate Dynamic Image'"
                                :disable="state.isGenerating || !pose"
                                @click="state.image ? (isConfirming = true) : generate(false)"
                            />
                            <span class="dynamic-image__note">{{ costNote }}</span>
                        </footer>
                    </template>
                    <q-skeleton v-else height="220px" />
                </div>
            </div>
        </q-card>
    </q-dialog>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { playerFaceUrl } from '../services/playerImageService'
import { useUiStore } from '../stores/uiStore'
import PlayerCards from './PlayerCards.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
  player: { type: Object, required: true },
  // The props of PlayerCards, to preview the image on the player's own card.
  cardProps: { type: Object, required: true },
  // reactive(usePlayerImage())
  state: { type: Object, required: true },
})
defineEmits(['close'])

const MODES = [
  { value: 'edit', label: 'Keep this face' },
  { value: 'new', label: 'Draw a new face' },
]

const uiStore = useUiStore()
const pose = ref('')
const mode = ref('edit')
const isConfirming = ref(false)
// Draw from the player's face picture, rather than from what the save says of them.
const useFace = ref(false)
const faceMissing = ref(false)
const faceUrl = computed(() => playerFaceUrl(props.player, props.cardProps.datasetId))
watch(faceUrl, () => {
  useFace.value = false
  faceMissing.value = false
})

// The external image service answers with a single pixel for a player it has no face of.
function onFaceLoad({ target }) {
  if (target.naturalWidth === 1) onFaceError()
}

function onFaceError() {
  useFace.value = false
  faceMissing.value = true
}

const costNote = computed(() =>
  uiStore.openaiApiKey
    ? 'Uses your OpenAI key, about 3 cents an image.'
    : 'Needs an OpenAI API key, which you can add in Settings.'
)

const LOOKS = [
  ['Ethnicity', 'ethnicity'],
  ['Skin', 'skinTone'],
  ['Hair colour', 'hairColour'],
  ['Hair length', 'hairLength'],
]
const hasAppearance = computed(() => LOOKS.some(([, key]) => props.state.info?.appearance[key]))
const facts = computed(() => {
  const { nationality, appearance } = props.state.info
  return [
    ['Nationality', nationality],
    ['Age', props.player.age],
    ...LOOKS.map(([name, key]) => [name, appearance[key]]),
  ].filter(([, value]) => value)
})

const yearsOlder = computed(() => {
  const drawnAt = props.state.image?.age
  return drawnAt ? Math.max(Number(props.player.age) - drawnAt, 0) || 0 : 0
})

// Start from the pose of the image there is, if this player can still have it, else the first.
watch(
  () => props.state.info,
  (info) => {
    isConfirming.value = false
    if (!info) pose.value = ''
    else if (!info.poses.some(({ id }) => id === pose.value)) {
      pose.value = (info.poses.find(({ id }) => id === info.image?.pose) ?? info.poses[0]).id
    }
  },
  { immediate: true }
)
watch(
  () => props.show,
  () => {
    isConfirming.value = false
  }
)

function generate(replace) {
  isConfirming.value = false
  const drawFrom = replace ? mode.value : 'new'
  props.state.generate({ pose: pose.value, mode: useFace.value ? 'face' : drawFrom, replace })
}
</script>

<style lang="scss" scoped>
.dynamic-image {
    width: 780px;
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
            margin: 0;
            font-size: 1.0625rem;
            line-height: 1.4;
            font-weight: 600;
        }

        span {
            flex: 1;
            color: var(--text-secondary);
        }
    }

    &__body {
        display: grid;
        grid-template-columns: 280px minmax(0, 1fr);
        gap: 24px;
        padding: 20px;
    }

    &__preview {
        position: relative;
        justify-self: center;
    }

    &__progress {
        position: absolute;
        inset: 0;
        display: grid;
        place-content: center;
        justify-items: center;
        gap: 12px;
        padding: 24px;
        border-radius: 8px;
        background: rgb(0 0 0 / 70%);
        color: #fff;
        text-align: center;
    }

    &__options {
        display: grid;
        align-content: start;
        gap: 18px;

        h3 {
            margin: 0 0 8px;
            font-size: 0.8125rem;
            line-height: 1.4;
            font-weight: 600;
        }

        p {
            margin: 0;
        }

        footer {
            display: flex;
            flex-wrap: wrap;
            align-items: center;
            gap: 12px;
        }
    }

    &__face {
        display: flex;
        align-items: center;
        gap: 8px;

        img {
            width: 48px;
            height: 48px;
            border-radius: 6px;
            object-fit: contain;
            background: var(--surface-border);
        }

        & + p {
            margin-top: 4px;
        }
    }

    &__facts {
        display: grid;
        grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
        gap: 8px 16px;
        margin: 0;

        dt {
            font-size: 0.75rem;
            color: var(--text-secondary);
        }

        dd {
            margin: 0;
        }
    }

    &__choices {
        display: flex;
        flex-wrap: wrap;
        gap: 8px;

        label {
            cursor: pointer;
        }

        input {
            position: absolute;
            opacity: 0;
        }

        span {
            display: block;
            padding: 6px 12px;
            border: 1px solid var(--surface-border-strong);
            border-radius: 6px;
            font-size: 0.8125rem;
        }

        input:checked + span {
            border-color: var(--accent);
            box-shadow: inset 0 0 0 1px var(--accent);
        }

        input:focus-visible + span {
            outline: 2px solid var(--accent);
            outline-offset: 2px;
        }

        input:disabled + span {
            opacity: 0.6;
        }
    }

    &__note {
        font-size: 0.8125rem;
        color: var(--text-secondary);

        .dynamic-image__facts + & {
            margin-top: 8px;
        }
    }

    &__error {
        color: var(--q-negative);
    }

    &__link {
        padding: 0;
        border: 0;
        background: none;
        color: var(--accent);
        text-decoration: underline;
        cursor: pointer;
    }

    &__confirm {
        display: flex;
        flex-wrap: wrap;
        justify-content: flex-end;
        gap: 8px;
        padding: 14px;
        border: 1px solid var(--q-negative);
        border-radius: 8px;

        p {
            flex: 1 0 100%;
        }
    }

    @media (max-width: 680px) {
        &__body {
            grid-template-columns: 1fr;
        }
    }
}
</style>
