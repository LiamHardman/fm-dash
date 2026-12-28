<template>
    <q-page class="save-import-page">
        <div class="page-container">
            <PageHeader
                title="Import your FM27 save"
                subtitle="Drop in a Football Manager 27 .fm save and FM-Dash reads every player in it. No in-game export or Steam Workshop view needed."
                icon="save"
            >
                <template #actions>
                    <q-chip dense color="warning" text-color="dark" icon="science" label="Experimental">
                        <q-tooltip max-width="260px">
                            Save reading is new. Saves from other FM27 builds may decode partially.
                        </q-tooltip>
                    </q-chip>
                </template>
            </PageHeader>

            <!-- Where the user is in the flow -->
            <ol class="import-steps" aria-label="Import progress">
                <li
                    v-for="(step, i) in steps"
                    :key="step.label"
                    class="import-step"
                    :class="{
                        'import-step--done': i < currentStep,
                        'import-step--current': i === currentStep,
                    }"
                    :aria-current="i === currentStep ? 'step' : undefined"
                >
                    <span class="import-step__marker">
                        <q-icon v-if="i < currentStep" name="check" />
                        <template v-else>{{ i + 1 }}</template>
                    </span>
                    <span class="import-step__text">
                        <span class="import-step__label">{{ step.label }}</span>
                        <span class="import-step__desc">{{ step.desc }}</span>
                    </span>
                </li>
            </ol>

            <section class="import-card" aria-live="polite">
                <!-- Running -->
                <div v-if="saveImport.running" class="import-progress" role="status">
                    <div class="import-progress__head">
                        <q-spinner-dots size="1.75rem" color="primary" />
                        <div class="import-progress__titles">
                            <div class="import-progress__title">Importing your save…</div>
                            <div class="import-progress__stage">{{ saveImport.stageLabel }}</div>
                        </div>
                        <q-btn flat dense no-caps color="grey-7" label="Cancel" icon="close" @click="cancelImport" />
                    </div>

                    <q-linear-progress
                        :value="saveImport.stageProgress ?? 0"
                        :indeterminate="saveImport.stageProgress === null"
                        color="primary"
                        track-color="grey-3"
                        size="6px"
                        rounded
                    />

                    <ul class="phase-list">
                        <li
                            v-for="(phase, i) in phases"
                            :key="phase.id"
                            class="phase"
                            :class="{
                                'phase--done': i < phaseIndex,
                                'phase--current': i === phaseIndex,
                            }"
                        >
                            <q-icon
                                :name="i < phaseIndex ? 'check_circle' : i === phaseIndex ? 'pending' : 'radio_button_unchecked'"
                                class="phase__icon"
                            />
                            {{ phase.label }}
                        </li>
                    </ul>

                    <div class="import-progress__note">
                        <q-icon name="info_outline" />
                        <span>
                            My Team opens as soon as your squad has been read. The rest of the save keeps
                            importing in the background, so you can carry on browsing. Keep this tab open until it finishes.
                        </span>
                    </div>
                </div>

                <!-- File chosen, ready to import -->
                <div v-else-if="saveFile" class="selected-file">
                    <div class="selected-file__icon">
                        <q-icon name="save" />
                    </div>
                    <div class="selected-file__meta">
                        <div class="selected-file__name">{{ saveFile.name }}</div>
                        <div class="selected-file__size">{{ formatFileSize(saveFile.size) }} · Football Manager save</div>
                    </div>
                    <div class="selected-file__actions">
                        <q-btn flat no-caps color="primary" label="Change file" @click="clearFile" />
                        <q-btn
                            unelevated
                            no-caps
                            color="primary"
                            icon="play_arrow"
                            :label="saveImport.status === 'error' ? 'Try again' : 'Import save'"
                            class="selected-file__import"
                            @click="importSave"
                        />
                    </div>
                    <div class="import-options">
                        <div class="import-option">
                            <span id="import-players-label" class="import-option__label">Players to import</span>
                            <q-btn-toggle
                                v-model="topPercent"
                                :options="playerOptions"
                                role="group"
                                aria-labelledby="import-players-label"
                                no-caps
                                unelevated
                                dense
                                padding="xs md"
                                toggle-color="primary"
                            />
                        </div>
                        <div class="import-option">
                            <span id="import-careers-label" class="import-option__label">Career history for</span>
                            <q-btn-toggle
                                v-model="careerScope"
                                :options="careerOptions"
                                role="group"
                                aria-labelledby="import-careers-label"
                                no-caps
                                unelevated
                                dense
                                padding="xs md"
                                toggle-color="primary"
                            />
                        </div>
                        <p v-if="topPercent < 100" class="import-options__note">
                            Faster, and uses less memory. Everyone at your club is always imported, but other
                            clubs will be missing players, and teams, leagues and percentiles will only count
                            the players you import.
                        </p>
                        <p v-if="careerScope === 'team'" class="import-options__note">
                            Players at other clubs won't have past seasons on their profiles.
                        </p>
                    </div>
                </div>

                <!-- Nothing chosen yet -->
                <FileDropzone
                    v-else
                    accept=".fm"
                    icon="save"
                    title="Drag & drop your .fm save here"
                    hint="or click to browse. The save is read in your browser, so large saves are fine."
                    button-label="Choose save file"
                    :picker-types="savePickerTypes"
                    picker-id="fm-dash-save"
                    :start-in="pickerStartIn"
                    @select="onFileSelected"
                />

                <!-- Wrong file type -->
                <div v-if="fileError" class="notice notice--warning" role="alert">
                    <q-icon name="error_outline" class="notice__icon" />
                    <div class="notice__body">
                        <strong>{{ fileError.title }}</strong>
                        <span>{{ fileError.message }}</span>
                        <router-link v-if="fileError.isExport" to="/upload" class="notice__link">
                            Go to HTML / CSV Import <q-icon name="arrow_forward" />
                        </router-link>
                    </div>
                </div>

                <!-- Import failed -->
                <div v-if="saveImport.status === 'error' && !saveImport.running" class="notice notice--error" role="alert">
                    <q-icon name="report" class="notice__icon" />
                    <div class="notice__body">
                        <strong>The import didn't finish</strong>
                        <span>{{ saveImport.error }}</span>
                        <span class="notice__help">
                            Make sure the save is from Football Manager 27 and was saved recently in-game, then try again.
                        </span>
                    </div>
                </div>

                <!-- Finished (shown when returning to this page afterwards) -->
                <div
                    v-if="saveImport.status === 'done' && saveImport.datasetId && !saveFile"
                    class="notice notice--success"
                >
                    <q-icon name="check_circle" class="notice__icon" />
                    <div class="notice__body">
                        <strong>Your last save finished importing</strong>
                        <span>Pick up where you left off, or drop another save above.</span>
                    </div>
                    <q-btn
                        unelevated
                        no-caps
                        color="positive"
                        label="Open My Team"
                        :to="`/my-team/${saveImport.datasetId}`"
                    />
                </div>
            </section>

            <div class="info-grid">
                <SectionCard title="Finding your save" icon="travel_explore">
                    <p class="save-paths__intro">
                        Each career is a single file ending in <code>.fm</code>. By default it's in:
                    </p>
                    <ul class="save-paths">
                        <li
                            v-for="location in saveLocations"
                            :key="location.label"
                            class="save-path"
                            :class="{ 'save-path--yours': location.os === userOs }"
                        >
                            <div class="save-path__label">
                                <q-icon :name="location.icon" />
                                {{ location.label }}
                                <span v-if="location.os === userOs" class="save-path__tag">Your system</span>
                            </div>
                            <div class="save-path__row">
                                <code class="save-path__value">{{ location.path }}</code>
                                <q-btn
                                    flat
                                    dense
                                    round
                                    size="sm"
                                    icon="content_copy"
                                    class="save-path__copy"
                                    :aria-label="`Copy ${location.label} path`"
                                    @click="copyPath(location.path)"
                                >
                                    <q-tooltip>Copy path</q-tooltip>
                                </q-btn>
                            </div>
                        </li>
                    </ul>
                    <div class="paste-tip">
                        <q-icon name="tips_and_updates" class="paste-tip__icon" />
                        <span v-if="userOs === 'windows'">
                            <strong>Quickest way:</strong> copy a path, click <em>Choose save file</em>, paste it into
                            the <strong>File name</strong> box and press <kbd>Enter</kbd> to jump straight to the folder.
                        </span>
                        <span v-else-if="userOs === 'mac'">
                            <strong>Quickest way:</strong> copy the path, click <em>Choose save file</em>, press
                            <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>G</kbd>, paste it and press <kbd>Return</kbd>.
                            The Library folder is hidden in Finder, so this is the easiest way in.
                        </span>
                        <span v-else>
                            <strong>Quickest way:</strong> copy a path and paste it into the file picker's location
                            bar (<kbd>Ctrl</kbd> <kbd>L</kbd> on most systems, <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>G</kbd> on Mac).
                        </span>
                    </div>
                    <ul class="tip-list">
                        <li>
                            <q-icon name="schedule" />
                            <span>Save your game in FM first, so the file includes your latest transfers and results.</span>
                        </li>
                        <li>
                            <q-icon name="badge" />
                            <span>The file name matches the save name shown on FM's <strong>Load Game</strong> screen.</span>
                        </li>
                    </ul>
                </SectionCard>

                <SectionCard title="Private by design" icon="lock">
                    <ul class="tip-list">
                        <li>
                            <q-icon name="computer" />
                            <span>Your save is read on your device and is <strong>never uploaded</strong>.</span>
                        </li>
                        <li>
                            <q-icon name="table_view" />
                            <span>Only the decoded player table is sent, the same data as a CSV export.</span>
                        </li>
                        <li>
                            <q-icon name="auto_delete" />
                            <span>Imported data is deleted automatically after {{ retentionDays }} days.</span>
                        </li>
                    </ul>
                </SectionCard>
            </div>

            <q-expansion-item
                icon="fact_check"
                label="What gets imported"
                caption="Attributes, personality, statistics and more"
                class="details-panel"
                header-class="details-panel__header"
            >
                <ul class="caveats">
                    <li><strong>Exact attributes</strong> for every player in the database, with no scouting fog.</li>
                    <li><strong>Personality and media handling</strong>, derived from the hidden personality attributes.</li>
                    <li><strong>Current-season statistics</strong> from the save. Advanced statistics FM didn't record for a player are left blank rather than zero.</li>
                    <li><strong>Divisions</strong>, worked out from each club's league matches. Clubs that haven't played a league match recently have no division.</li>
                    <li><strong>Your club</strong> is detected and set for the new dataset. You can change it on the My Team page.</li>
                    <li>When you manage a men's or women's team, players of the other gender are left out.</li>
                    <li>Saves from other FM27 builds may decode partially.</li>
                </ul>
            </q-expansion-item>

            <p class="alt-import">
                <q-icon name="upload_file" />
                Have an exported player list instead?
                <router-link to="/upload">Use HTML / CSV Import</router-link>
            </p>
        </div>
    </q-page>
</template>

<script>
import { copyToClipboard, Notify } from 'quasar'
import { computed, defineComponent, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import FileDropzone from '../components/layout/FileDropzone.vue'
import PageHeader from '../components/layout/PageHeader.vue'
import SectionCard from '../components/layout/SectionCard.vue'
import playerService from '../services/playerService.js'
import { useSaveImportStore } from '../stores/saveImportStore'
import { detectOs } from '../utils/platform'

const STEPS = [
  { label: 'Choose your save', desc: 'Pick the .fm file' },
  { label: 'Import', desc: 'Read in your browser' },
  { label: 'Explore', desc: 'Your squad opens first' },
]

// Groups the worker's fine-grained stages (see STAGE_LABELS in saveImportStore)
// into a few phases a user can follow.
const PHASES = [
  { id: 'open', label: 'Opening the save', stages: ['opening', 'decompressing'] },
  {
    id: 'database',
    label: 'Reading the game database',
    stages: ['injuries', 'names', 'scanning', 'clubs', 'stats'],
  },
  {
    id: 'players',
    label: 'Reading your squad and every player',
    stages: ['squad', 'ranking', 'decoding'],
  },
  { id: 'upload', label: 'Building your dataset', stages: ['exporting', 'gzip', 'uploading'] },
]

// The share of the save's players to import, best first (parseGameDb).
const PLAYER_OPTIONS = [
  { label: 'All', value: 100 },
  { label: 'Best 50%', value: 50 },
  { label: 'Best 25%', value: 25 },
  { label: 'Best 10%', value: 10 },
]
const CAREER_OPTIONS = [
  { label: 'All players', value: 'all' },
  { label: 'My team only', value: 'team' },
]

// Written so they paste straight into the OS file picker: Windows expands the
// environment variables and macOS's Go to Folder (⌘⇧G) expands ~, so nobody has to
// substitute their username.
const SAVE_LOCATIONS = [
  {
    os: 'windows',
    label: 'Windows',
    icon: 'desktop_windows',
    path: '%USERPROFILE%\\Documents\\Sports Interactive\\Football Manager 27\\games',
  },
  {
    os: 'windows',
    label: 'Windows (cloud saves)',
    icon: 'cloud',
    path: '%LOCALAPPDATA%\\Sports Interactive\\Football Manager 27\\cloud\\games',
  },
  {
    os: 'mac',
    label: 'Mac',
    icon: 'laptop_mac',
    path: '~/Library/Application Support/Sports Interactive/Football Manager 27/games',
  },
]

// Lets Chromium's file picker filter to saves. Other browsers use the input's accept.
const SAVE_PICKER_TYPES = [
  { description: 'Football Manager save', accept: { 'application/octet-stream': ['.fm'] } },
]

const phaseOf = (stage) => PHASES.findIndex((phase) => phase.stages.includes(stage))

export default defineComponent({
  name: 'SaveImportPage',
  components: { FileDropzone, PageHeader, SectionCard },
  setup() {
    const router = useRouter()
    const saveImport = useSaveImportStore()
    const saveFile = ref(null)
    const fileError = ref(null)
    const topPercent = ref(100)
    const careerScope = ref('all')
    const retentionDays = ref(30)

    // The user's own OS paths come first and are tagged.
    const userOs = detectOs()
    const saveLocations = [...SAVE_LOCATIONS].sort(
      (a, b) => Number(b.os === userOs) - Number(a.os === userOs)
    )
    // The picker can only start in a well-known folder, not a path. Windows saves
    // live under Documents, so start there; after one pick, pickerId makes Chromium
    // reopen in the games folder. Mac saves are under the hidden ~/Library, which
    // isn't a well-known folder, so leave it to the browser.
    const pickerStartIn = userOs === 'windows' ? 'documents' : ''

    onMounted(async () => {
      try {
        const config = await playerService.getConfig()
        if (config?.datasetRetentionDays) retentionDays.value = config.datasetRetentionDays
      } catch (_e) {}
    })

    // Phases only move forward: some stages (e.g. stats) are reported out of order.
    const phaseIndex = ref(0)
    watch(
      () => [saveImport.running, saveImport.progress?.stage],
      ([running, stage], previous) => {
        const wasRunning = previous?.[0]
        if (running && !wasRunning) phaseIndex.value = 0
        const index = phaseOf(stage)
        if (index > phaseIndex.value) phaseIndex.value = index
      },
      { immediate: true }
    )

    const currentStep = computed(() => {
      if (saveImport.running) return 1
      if (saveFile.value) return 1
      if (saveImport.status === 'done') return 3
      return 0
    })

    const onFileSelected = (file) => {
      const name = file.name.toLowerCase()
      if (name.endsWith('.fm')) {
        fileError.value = null
        saveFile.value = file
        return
      }
      const isExport = /\.(html?|csv)$/.test(name)
      fileError.value = isExport
        ? {
            isExport,
            title: 'That looks like an exported player list',
            message: `"${file.name}" is an HTML / CSV export. Those are imported on a separate page.`,
          }
        : {
            isExport,
            title: 'That isn’t a Football Manager save',
            message: `"${file.name}" isn't a .fm file. Choose the save file for your FM27 career.`,
          }
    }

    const clearFile = () => {
      saveFile.value = null
      fileError.value = null
    }

    // The import belongs to the store, not this page: it carries on after the page has been
    // left for My Team (see saveImportStore.js).
    const importSave = () => {
      if (!saveFile.value) return
      fileError.value = null
      const file = saveFile.value
      saveImport.start(file, router, {
        topPercent: topPercent.value,
        careerScope: careerScope.value,
      })
      // Once it's running the progress panel replaces the file card; clearing the
      // selection means the dropzone (not a stale file) shows when it ends,
      // unless it fails, in which case keep the file for a one-click retry.
      const stop = watch(
        () => saveImport.status,
        (status) => {
          if (status === 'done') saveFile.value = null
          if (status !== 'running') stop()
        }
      )
    }

    const cancelImport = () => saveImport.cancel()

    const copyPath = async (path) => {
      try {
        await copyToClipboard(path)
        Notify.create({ type: 'positive', message: 'Path copied', position: 'top', timeout: 1500 })
      } catch (_e) {
        Notify.create({ type: 'warning', message: 'Could not copy the path', position: 'top' })
      }
    }

    const formatFileSize = (bytes) => {
      if (!bytes) return '0 B'
      const units = ['B', 'KB', 'MB', 'GB']
      const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
      return `${(bytes / 1024 ** i).toFixed(i === 0 ? 0 : 1)} ${units[i]}`
    }

    return {
      saveImport,
      saveFile,
      fileError,
      topPercent,
      careerScope,
      playerOptions: PLAYER_OPTIONS,
      careerOptions: CAREER_OPTIONS,
      retentionDays,
      steps: STEPS,
      phases: PHASES,
      phaseIndex,
      currentStep,
      onFileSelected,
      clearFile,
      importSave,
      cancelImport,
      copyPath,
      saveLocations,
      userOs,
      pickerStartIn,
      savePickerTypes: SAVE_PICKER_TYPES,
      formatFileSize,
    }
  },
})
</script>

<style lang="scss" scoped>
.page-container {
    max-width: 920px;
    margin: 0 auto;
    padding: var(--page-gutter);
}

// ── Step indicator ─────────────────────────────────────────────────────────

.import-steps {
    list-style: none;
    margin: 0 0 1.25rem;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 0.75rem;
}

.import-step {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    padding: 0.75rem 0.9rem;
    border-radius: var(--radius-md);
    border: 1px solid var(--surface-border);
    background: var(--surface-card);
    color: var(--text-muted);
    transition: border-color 0.2s ease, background 0.2s ease;

    &__marker {
        display: grid;
        place-items: center;
        flex-shrink: 0;
        width: 30px;
        height: 30px;
        border-radius: 50%;
        font-weight: 700;
        font-size: 0.85rem;
        background: var(--surface-raised);
        border: 1px solid var(--surface-border-strong);
        color: var(--text-secondary);
    }

    &__text {
        display: flex;
        flex-direction: column;
        min-width: 0;
    }

    &__label {
        font-weight: 600;
        font-size: 0.9rem;
        color: var(--text-secondary);
    }

    &__desc {
        font-size: 0.78rem;
    }

    &--current {
        border-color: color-mix(in srgb, var(--accent) 40%, transparent);
        background: var(--accent-soft);

        .import-step__marker {
            background: var(--accent);
            border-color: var(--accent);
            color: #fff;
        }

        .import-step__label {
            color: var(--text-primary);
        }

        .import-step__desc {
            color: var(--text-secondary);
        }
    }

    &--done {
        .import-step__marker {
            background: var(--q-positive, #21ba45);
            border-color: transparent;
            color: #fff;
        }

        .import-step__label {
            color: var(--text-primary);
        }
    }
}

// ── Main card ──────────────────────────────────────────────────────────────

.import-card {
    background: var(--surface-card);
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-2);
    padding: 1.25rem;
    display: grid;
    gap: 1rem;
    margin-bottom: var(--section-gap);
}

.selected-file {
    display: flex;
    align-items: center;
    gap: 1rem;
    padding: 1.25rem;
    border-radius: var(--radius-md);
    border: 1px solid color-mix(in srgb, var(--accent) 30%, transparent);
    background: var(--accent-soft);
    flex-wrap: wrap;

    &__icon {
        display: grid;
        place-items: center;
        width: 52px;
        height: 52px;
        border-radius: var(--radius-md);
        background: var(--accent);
        color: #fff;
        font-size: 1.6rem;
        flex-shrink: 0;
    }

    &__meta {
        flex: 1;
        min-width: 180px;
    }

    &__name {
        font-weight: 600;
        font-size: 1.05rem;
        color: var(--text-primary);
        word-break: break-all;
    }

    &__size {
        font-size: 0.85rem;
        color: var(--text-secondary);
    }

    &__actions {
        display: flex;
        gap: 0.5rem;
        align-items: center;
    }

    &__import {
        border-radius: var(--radius-sm);
        padding: 0.4rem 1.25rem;
        font-weight: 600;
    }
}

.import-options {
    flex-basis: 100%;
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem 2rem;

    &__note {
        flex-basis: 100%;
        margin: 0;
        font-size: 0.85rem;
        color: var(--text-secondary);
    }
}

.import-option {
    display: grid;
    gap: 0.35rem;

    &__label {
        font-size: 0.85rem;
        font-weight: 600;
        color: var(--text-primary);
    }
}

.import-progress {
    display: grid;
    gap: 1rem;
    padding: 0.5rem;

    &__head {
        display: flex;
        align-items: center;
        gap: 0.9rem;
    }

    &__titles {
        flex: 1;
        min-width: 0;
    }

    &__title {
        font-weight: 600;
        font-size: 1.05rem;
        color: var(--text-primary);
    }

    &__stage {
        font-size: 0.875rem;
        color: var(--text-secondary);
        font-variant-numeric: tabular-nums;
    }

    &__note {
        display: flex;
        gap: 0.5rem;
        align-items: flex-start;
        font-size: 0.85rem;
        color: var(--text-secondary);
        background: var(--surface-raised);
        border-radius: var(--radius-sm);
        padding: 0.75rem 0.9rem;

        .q-icon {
            font-size: 1.1rem;
            color: var(--accent);
            margin-top: 0.05rem;
            flex-shrink: 0;
        }
    }
}

.phase-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 0.5rem 1.5rem;
}

.phase {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font-size: 0.9rem;
    color: var(--text-muted);

    &__icon {
        font-size: 1.15rem;
    }

    &--done {
        color: var(--text-secondary);

        .phase__icon {
            color: var(--q-positive, #21ba45);
        }
    }

    &--current {
        color: var(--text-primary);
        font-weight: 600;

        .phase__icon {
            color: var(--accent);
        }
    }
}

// ── Notices ────────────────────────────────────────────────────────────────

.notice {
    --notice-color: var(--accent);
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
    padding: 0.9rem 1rem;
    border-radius: var(--radius-md);
    border: 1px solid color-mix(in srgb, var(--notice-color) 30%, transparent);
    background: color-mix(in srgb, var(--notice-color) 8%, var(--surface-card));

    &--warning {
        --notice-color: #e8a317;
    }

    &--error {
        --notice-color: #dc2626;
    }

    &--success {
        --notice-color: #16a34a;
        align-items: center;
    }

    &__icon {
        font-size: 1.4rem;
        color: var(--notice-color);
        flex-shrink: 0;
    }

    &__body {
        flex: 1;
        display: flex;
        flex-direction: column;
        gap: 0.2rem;
        font-size: 0.9rem;
        color: var(--text-secondary);

        strong {
            color: var(--text-primary);
        }
    }

    &__help {
        font-size: 0.85rem;
    }

    &__link {
        display: inline-flex;
        align-items: center;
        gap: 0.25rem;
        margin-top: 0.25rem;
        color: var(--accent);
        font-weight: 600;
        text-decoration: none;

        &:hover {
            text-decoration: underline;
        }
    }
}

// ── Info cards ─────────────────────────────────────────────────────────────

.info-grid {
    display: grid;
    grid-template-columns: 3fr 2fr;
    align-items: start;
    gap: 1rem;
    margin-bottom: 1rem;
}

.tip-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.7rem;

    li {
        display: flex;
        gap: 0.6rem;
        align-items: flex-start;
        font-size: 0.875rem;
        color: var(--text-secondary);
        line-height: 1.45;
    }

    .q-icon {
        font-size: 1.1rem;
        color: var(--accent);
        margin-top: 0.1rem;
        flex-shrink: 0;
    }

    strong {
        color: var(--text-primary);
    }

    code {
        font-size: 0.85em;
        padding: 0.05rem 0.3rem;
        border-radius: 4px;
        background: var(--surface-raised);
        border: 1px solid var(--surface-border);
        color: var(--text-primary);
    }
}

.save-paths__intro {
    margin: 0 0 0.6rem;
    font-size: 0.875rem;
    color: var(--text-secondary);

    code {
        font-size: 0.85em;
        padding: 0.05rem 0.3rem;
        border-radius: 4px;
        background: var(--surface-raised);
        border: 1px solid var(--surface-border);
        color: var(--text-primary);
    }
}

.paste-tip {
    display: flex;
    gap: 0.55rem;
    align-items: flex-start;
    margin: 0 0 1rem;
    padding: 0.7rem 0.8rem;
    border-radius: var(--radius-sm);
    background: var(--accent-soft);
    font-size: 0.82rem;
    line-height: 1.5;
    color: var(--text-secondary);

    &__icon {
        font-size: 1.1rem;
        color: var(--accent);
        margin-top: 0.1rem;
        flex-shrink: 0;
    }

    strong {
        color: var(--text-primary);
    }

    kbd {
        display: inline-block;
        min-width: 1.4em;
        padding: 0 0.3rem;
        border: 1px solid var(--surface-border-strong);
        border-bottom-width: 2px;
        border-radius: 4px;
        background: var(--surface-card);
        font-family: inherit;
        font-size: 0.78rem;
        text-align: center;
        color: var(--text-primary);
    }
}

.save-paths {
    list-style: none;
    margin: 0 0 1rem;
    padding: 0;
    display: grid;
    gap: 0.55rem;
}

.save-path {
    &__label {
        display: flex;
        align-items: center;
        gap: 0.35rem;
        font-size: 0.75rem;
        font-weight: 600;
        text-transform: uppercase;
        letter-spacing: 0.04em;
        color: var(--text-muted);
        margin-bottom: 0.2rem;
    }

    &__row {
        display: flex;
        align-items: center;
        gap: 0.25rem;
        background: var(--surface-raised);
        border: 1px solid var(--surface-border);
        border-radius: var(--radius-sm);
        padding: 0.35rem 0.25rem 0.35rem 0.6rem;
    }

    &__value {
        flex: 1;
        min-width: 0;
        font-size: 0.78rem;
        line-height: 1.4;
        color: var(--text-primary);
        word-break: break-all;
    }

    &__copy {
        color: var(--text-secondary);
        flex-shrink: 0;
    }

    &__tag {
        margin-left: 0.25rem;
        padding: 0.05rem 0.45rem;
        border-radius: 999px;
        font-size: 0.66rem;
        letter-spacing: 0.03em;
        color: var(--accent);
        background: var(--accent-soft-strong);
    }

    &--yours .save-path__row {
        border-color: color-mix(in srgb, var(--accent) 40%, transparent);
        background: var(--surface-card);
    }
}

.details-panel {
    background: var(--surface-card);
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-md);
    overflow: hidden;

    :deep(.details-panel__header) {
        padding: 0.75rem 1rem;
    }

    :deep(.q-item__label--caption) {
        color: var(--text-muted);
    }
}

.caveats {
    color: var(--text-secondary);
    font-size: 0.875rem;
    line-height: 1.5;
    margin: 0;
    padding: 0 1.25rem 1rem 2.6rem;

    li + li {
        margin-top: 0.4rem;
    }

    strong {
        color: var(--text-primary);
        font-weight: 600;
    }
}

.alt-import {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.4rem;
    flex-wrap: wrap;
    color: var(--text-secondary);
    font-size: 0.9rem;
    margin: 1.5rem 0 0;

    a {
        color: var(--accent);
        font-weight: 600;
        text-decoration: none;

        &:hover {
            text-decoration: underline;
        }
    }
}

@media (max-width: 768px) {
    .page-container {
        padding: var(--page-gutter-sm);
    }

    .import-steps {
        grid-template-columns: 1fr;
        gap: 0.4rem;
    }

    .import-step {
        padding: 0.55rem 0.75rem;
    }

    .info-grid,
    .phase-list {
        grid-template-columns: 1fr;
    }

    .selected-file__actions {
        width: 100%;
        justify-content: flex-end;
    }
}
</style>
