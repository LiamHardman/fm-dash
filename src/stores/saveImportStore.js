// Runs a browser .fm save import from start to finish, outliving the Save Import page so the
// user can be on My Team while the rest of the save imports.
//
// 1. The worker (src/workers/fmSaveWorker.js) parses the save. As soon as the managed club's
//    players are decoded it sends them ahead as a small CSV.
// 2. That squad is uploaded as a Partial dataset (importPhase=squad), the managed club is set,
//    and the user is taken to My Team.
// 3. When the whole table is ready it replaces the Partial dataset under the same id
//    (replaceDatasetId + replaceToken, see src/api/save_import.go). My Team reloads.
// Without a squad (no managed club detected, or its upload failed) the whole table is
// uploaded as a new dataset and the user is taken to My Team afterwards, as before.
// 4. The worker goes on to read the career history, which nothing else waits for. Each part it
//    sends (the managed club's players, then everyone) goes up once the whole table is there.
//
// Stage and milestone timings of every import are reported to /api/save-import/timings.

import { defineStore } from 'pinia'
import { Notify } from 'quasar'
import { computed, ref } from 'vue'
import playerService from '../services/playerService.js'
import { apiUrl } from '../utils/apiEndpoint'
import { saveContextFromSummary, squadSaveContext } from '../utils/fmSave/saveContext.js'
import { setManagedClubIfAbsent } from '../utils/managedClubImport.js'
import { usePlayerStore } from './playerStore'
import { useRecentDatasetsStore } from './recentDatasetsStore'

export const STAGE_LABELS = {
  opening: 'Opening the save…',
  decompressing: 'Decompressing the game database…',
  injuries: 'Reading injuries…',
  names: 'Reading the name tables…',
  scanning: 'Finding player records…',
  clubs: 'Reading clubs and leagues…',
  squad: 'Reading your squad…',
  ranking: 'Finding the best players…',
  decoding: 'Decoding players…',
  tables: 'Reading league tables…',
  stats: 'Reading season statistics…',
  exporting: 'Building the player table…',
  gzip: 'Compressing the player table…',
  uploading: 'Uploading the player table…',
}

const ERROR_MESSAGES = {
  not_fm_save: 'This file is not a Football Manager save.',
  unsupported: 'Only Football Manager 27 saves can be read.',
}

// How long to wait for My Team to show the squad before reporting the timings without it.
const REPORT_GRACE_MS = 15_000

class UploadError extends Error {
  constructor(message, status) {
    super(message)
    this.status = status
  }
}

// The career history goes up after the dataset, in its own requests: it is large and
// optional, so it neither counts against the upload limit nor holds the import up. A failure
// only loses the career pane. Resolves to the server's answer, or null when it has not stored it.
async function uploadCareerHistory(datasetId, token, blob) {
  try {
    const response = await fetch(apiUrl(`/api/career-history/${encodeURIComponent(datasetId)}`), {
      method: 'PUT',
      body: blob,
      headers: { 'Content-Type': 'application/gzip', 'X-Career-History-Token': token },
    })
    const body = await response.json().catch(() => null)
    if (response.ok) return body ?? {}
    console.warn('[SaveImport] career history upload failed', response.status, body?.message)
  } catch (error) {
    console.warn('[SaveImport] career history upload failed', error)
  }
  return null
}

async function upload(formData) {
  const response = await fetch(apiUrl('/api/upload'), {
    method: 'POST',
    body: formData,
    headers: { Accept: 'application/json' },
  })
  const body = await response.json().catch(() => null)
  if (!response.ok) {
    throw new UploadError(body?.message || `Upload failed (${response.status})`, response.status)
  }
  return body
}

// The datasets this browser already has. When one is an earlier version of the same save, the
// server carries its players' dynamic images over (src/api/player_image_carry.go).
function previousDatasets() {
  const recent = useRecentDatasetsStore()
  recent.load()
  return recent.entries.map(({ datasetId }) => datasetId).join(',')
}

const onBeforeUnload = (event) => {
  event.preventDefault()
  event.returnValue = ''
}

export const useSaveImportStore = defineStore('saveImport', () => {
  const status = ref('idle') // idle | running | done | error
  const progress = ref({ stage: 'opening' })
  const datasetId = ref(null)
  // True while datasetId holds only the managed club's squad.
  const partial = ref(false)
  // Bumped when a dataset's full table lands, so a page showing it can reload.
  const completedVersion = ref(0)
  const error = ref('')
  // Career history of the datasets imported here, by id: 'pending' until its own upload lands
  // (from the squad on), 'team' while only the managed club's players have theirs and the rest
  // is on its way, then 'ready' or 'failed'. Datasets not listed have to be asked for.
  const careerHistory = ref({})

  const running = computed(() => status.value === 'running')
  const stageLabel = computed(() => {
    const { stage, current, total } = progress.value
    const label = STAGE_LABELS[stage] ?? 'Working…'
    return stage === 'decoding' && total
      ? `${label} ${current.toLocaleString()} / ${total.toLocaleString()}`
      : label
  })
  const stageProgress = computed(() => {
    const { stage, current, total } = progress.value
    return stage === 'decoding' && total ? current / total : null
  })

  let worker = null
  let currentRun = null

  const elapsed = (run) => Math.round(performance.now() - run.started)

  function stopWorker() {
    worker?.terminate()
    worker = null
  }

  function setRunning(isRunning) {
    if (typeof window === 'undefined') return
    if (isRunning) window.addEventListener('beforeunload', onBeforeUnload)
    else window.removeEventListener('beforeunload', onBeforeUnload)
  }

  function report(run, outcome) {
    if (run.reported) return
    run.reported = true
    clearTimeout(run.reportTimer)
    const body = {
      outcome,
      squadFirst: run.squadFirst,
      players: run.players,
      saveBytes: run.saveBytes,
      stages: Object.fromEntries(
        Object.entries(run.stages).map(([stage, ms]) => [stage, Math.round(ms)])
      ),
      milestones: run.milestones,
    }
    console.info('[SaveImport] timings (ms)', body)
    fetch(apiUrl('/api/save-import/timings'), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      keepalive: true,
    }).catch(() => {})
  }

  function maybeReport(run) {
    if (run.finished && (run.milestones.myTeamVisible !== undefined || run.graceOver)) {
      report(run, 'complete')
    }
  }

  // The import ended with only the squad uploaded, so its career history will not come.
  function abandonCareerHistory() {
    if (partial.value) careerHistory.value[datasetId.value] = 'failed'
  }

  // Upload a part of the career history, after the parts before it and the dataset itself.
  function queueCareers(run, { teamOnly, career }) {
    run.careerUploads = run.careerUploads.then(async () => {
      const target = await run.dataset
      if (!target?.token) return
      const stored = await uploadCareerHistory(target.id, target.token, career)
      target.token = stored?.careerHistoryToken
      if (!stored) {
        run.careersFailed = true
        return
      }
      run.hasCareers = true
      if (teamOnly && run.careerScope !== 'team') careerHistory.value[target.id] = 'team'
    })
  }

  // The worker has sent all careers that it will: settle their state once they are uploaded.
  function endCareers(run, { complete, warnings = [] }) {
    if (run.careersEnded) return
    run.careersEnded = true
    run.careerUploads.then(async () => {
      const target = await run.dataset
      if (!target) return
      if (!complete || run.careersFailed) careerHistory.value[target.id] = 'failed'
      else if (run.hasCareers) careerHistory.value[target.id] = 'ready'
      else delete careerHistory.value[target.id]
      if (run !== currentRun) return
      setRunning(false)
      notifyWarnings(warnings)
      if (run.hasCareers && run.careerScope !== 'team' && !run.careersFailed && complete) {
        Notify.create({ type: 'positive', message: 'Career history imported.', position: 'top' })
      }
    })
  }

  function notifyWarnings(warnings) {
    if (!warnings?.length) return
    Notify.create({
      type: 'warning',
      message: `Parts of this save could not be read: ${warnings.join('; ')}`,
      position: 'top',
      timeout: 10_000,
      actions: [{ label: 'Dismiss', color: 'dark' }],
    })
  }

  function fail(run, message, stages) {
    if (run !== currentRun) return
    run.settleDataset(null)
    abandonCareerHistory()
    stopWorker()
    setRunning(false)
    if (stages) run.stages = stages
    status.value = 'error'
    error.value = message
    report(run, 'error')
    if (partial.value) {
      Notify.create({
        type: 'negative',
        message: `Only your squad was imported: ${message}`,
        position: 'top',
        timeout: 0,
        actions: [{ label: 'Dismiss', color: 'white' }],
      })
    }
  }

  const isOn = (router, name) => router.currentRoute.value.name === name

  // Upload the squad as a Partial dataset and take the user to My Team. Resolves to the
  // Partial dataset, or null when it could not be uploaded (the full upload then goes alone).
  async function uploadSquad(run, squad, router) {
    try {
      const formData = new FormData()
      formData.append('importPhase', 'squad')
      formData.append('echo', 'none')
      formData.append('saveContext', JSON.stringify(squadSaveContext(squad)))
      formData.append('previousDatasets', previousDatasets())
      formData.append(
        'playerFile',
        new File([squad.csv], `${run.baseName}-squad.csv`, { type: 'text/csv' })
      )
      const response = await upload(formData)
      if (run !== currentRun) return null
      if (!response.replaceToken) throw new Error('the server did not accept a squad import')
      await setManagedClubIfAbsent(response.datasetId, squad.managedClub)
      if (run !== currentRun) return null

      const playerStore = usePlayerStore()
      playerStore.setCurrentDatasetId(response.datasetId)
      if (response.detectedCurrencySymbol) {
        playerStore.setCurrencySymbol(response.detectedCurrencySymbol)
      }
      useRecentDatasetsStore().recordDataset({
        datasetId: response.datasetId,
        label: run.label,
        playerCount: squad.rows,
      })
      datasetId.value = response.datasetId
      partial.value = true
      careerHistory.value[response.datasetId] = 'pending'
      run.squadFirst = true
      run.milestones.squadUploaded = elapsed(run)
      if (isOn(router, 'save-import')) router.push(`/my-team/${response.datasetId}`)
      return { datasetId: response.datasetId, replaceToken: response.replaceToken }
    } catch (uploadError) {
      console.warn('[SaveImport] squad upload failed; importing the whole save first', uploadError)
      return null
    }
  }

  async function uploadFull(run, data, squadUpload, router, maxUploadBytes) {
    const squad = await squadUpload
    if (run !== currentRun) return
    if (data.csv.size > maxUploadBytes) {
      const mb = (bytes) => `${(bytes / (1024 * 1024)).toFixed(1)} MB`
      fail(
        run,
        `The decoded table is ${mb(data.csv.size)}, over this server's ${mb(maxUploadBytes)} upload limit.`
      )
      return
    }
    progress.value = { stage: 'uploading' }

    const formData = new FormData()
    formData.append('echo', 'none')
    // The save's name, in-game date and decode coverage, for the AI features.
    formData.append('saveContext', JSON.stringify(saveContextFromSummary(data.summary)))
    if (data.leagueTables) {
      formData.append('leagueTables', JSON.stringify(data.leagueTables))
    }
    formData.append('previousDatasets', previousDatasets())
    formData.append(
      'playerFile',
      new File([data.csv], `${run.baseName}.csv.gz`, { type: 'application/gzip' })
    )
    // Asks the server for a token to PUT the career history with (uploadCareerHistory).
    formData.append('careerHistory', 'pending')
    if (squad) {
      formData.append('replaceDatasetId', squad.datasetId)
      formData.append('replaceToken', squad.replaceToken)
    }
    let response
    try {
      response = await upload(formData)
    } catch (uploadError) {
      // 409: the Partial dataset expired or this request reached another server. Import as a
      // new dataset instead; the user is moved to it below.
      if (!(squad && uploadError.status === 409)) throw uploadError
      formData.delete('replaceDatasetId')
      formData.delete('replaceToken')
      response = await upload(formData)
    }
    if (run !== currentRun) return

    const id = response.datasetId
    const replaced = squad?.datasetId === id
    if (squad && !replaced) careerHistory.value[squad.datasetId] = 'failed'
    if (response.careerHistoryToken) careerHistory.value[id] = 'pending'
    else delete careerHistory.value[id]
    if (!replaced) await setManagedClubIfAbsent(id, data.summary.managedClub)
    if (run !== currentRun) return

    const playerStore = usePlayerStore()
    if (!squad || playerStore.currentDatasetId === squad.datasetId) {
      playerStore.setCurrentDatasetId(id)
    }
    if (response.detectedCurrencySymbol) {
      playerStore.setCurrencySymbol(response.detectedCurrencySymbol)
    }
    // Anything loaded from the Partial dataset is only the squad: drop it so pages refetch.
    if (playerStore.currentDatasetId === id) playerStore.releasePlayers()
    try {
      sessionStorage.removeItem(`dataset_${id}`)
    } catch (_e) {}
    useRecentDatasetsStore().recordDataset({
      datasetId: id,
      label: run.label,
      playerCount: response.playerCount || data.summary.players,
    })

    run.milestones.fullUploaded = elapsed(run)
    run.players = response.playerCount || data.summary.players
    run.finished = true
    // Leaving the page would lose the career history that is still to come: endCareers stops
    // the warning.
    run.settleDataset({ id, token: response.careerHistoryToken })
    datasetId.value = id
    partial.value = false
    status.value = 'done'
    completedVersion.value++

    const myTeamRoute = router.currentRoute.value
    if (!squad && isOn(router, 'save-import')) {
      router.push(`/my-team/${id}`)
    } else if (squad && !replaced && myTeamRoute.params?.datasetId === squad.datasetId) {
      router.replace({ ...myTeamRoute, params: { ...myTeamRoute.params, datasetId: id } })
    }
    Notify.create({
      type: 'positive',
      message: `Save imported: ${run.players.toLocaleString()} players.`,
      caption:
        careerHistory.value[id] === 'pending' && run.careerScope !== 'team'
          ? 'Career history is still importing. Keep this tab open until it finishes.'
          : undefined,
      position: 'top',
    })
    notifyWarnings(data.summary.warnings)

    run.reportTimer = setTimeout(() => {
      run.graceOver = true
      maybeReport(run)
    }, REPORT_GRACE_MS)
    maybeReport(run)
  }

  async function getMaxUploadBytes() {
    try {
      const config = await playerService.getConfig()
      if (config?.maxUploadSizeBytes) return config.maxUploadSizeBytes
    } catch (_e) {}
    return 15 * 1024 * 1024
  }

  /**
   * Start importing a save, abandoning any import in progress.
   * @param {File} file
   * @param {import('vue-router').Router} router
   * @param {{topPercent?: number, careerScope?: 'all'|'team'}} [options] import only that share
   *   of the players, the best ones, besides the managed club's; and whose career history
   */
  async function start(file, router, { topPercent = 100, careerScope = 'all' } = {}) {
    cancel()
    let settleDataset
    const dataset = new Promise((resolve) => {
      settleDataset = resolve
    })
    const run = {
      started: performance.now(),
      baseName: file.name.replace(/\.fm$/i, ''),
      label: file.name,
      saveBytes: file.size,
      players: 0,
      stages: {},
      milestones: {},
      squadFirst: false,
      parsed: false,
      finished: false,
      // The whole table's { id, token } once uploaded, or null when it never will be.
      dataset,
      settleDataset,
      careerScope,
      careerUploads: Promise.resolve(),
      hasCareers: false,
      careersFailed: false,
      careersEnded: false,
    }
    currentRun = run
    status.value = 'running'
    progress.value = { stage: 'opening' }
    datasetId.value = null
    partial.value = false
    error.value = ''
    setRunning(true)

    // Nothing shows the previous Dataset's players during an import: let them go first.
    usePlayerStore().releasePlayers()
    const maxUploadBytes = await getMaxUploadBytes()
    if (run !== currentRun) return

    let squadUpload = Promise.resolve(null)
    // The players are safe: only what the worker had still to send is lost.
    const loseCareers = (message) => {
      console.warn('[SaveImport] career history could not be read', message)
      stopWorker()
      endCareers(run, { complete: false })
    }
    worker = new Worker(new URL('../workers/fmSaveWorker.js', import.meta.url), {
      type: 'module',
    })
    worker.onmessage = ({ data }) => {
      if (run !== currentRun) return
      if (data.type === 'progress') {
        if (!run.parsed) progress.value = data
      } else if (data.type === 'squad') {
        run.milestones.squadParsed = elapsed(run)
        if (data.saveName) run.label = data.saveName
        squadUpload = uploadSquad(run, data, router)
      } else if (data.type === 'players') {
        run.parsed = true
        run.milestones.fullParsed = elapsed(run)
        run.stages = data.stages ?? {}
        if (data.summary?.saveName) run.label = data.summary.saveName
        uploadFull(run, data, squadUpload, router, maxUploadBytes).catch((uploadError) =>
          fail(run, uploadError.message || 'The import failed.')
        )
      } else if (data.type === 'career') {
        queueCareers(run, data)
      } else if (data.type === 'end') {
        stopWorker()
        endCareers(run, { complete: true, warnings: data.warnings })
      } else if (run.parsed) {
        loseCareers(data.message)
      } else {
        fail(
          run,
          `${ERROR_MESSAGES[data.kind] ?? 'The save could not be read.'} (${data.message})`,
          data.stages
        )
      }
    }
    worker.onerror = (event) => {
      if (run.parsed) {
        loseCareers(event.message)
        return
      }
      fail(
        run,
        `The save could not be read: ${event.message || 'the browser ran out of memory or stopped the reader'}`
      )
    }
    worker.postMessage({ file, topPercent, careerScope })
  }

  /** My Team calls this once it shows the squad of dataset `id`. */
  function markMyTeamVisible(id) {
    const run = currentRun
    if (!run || id !== datasetId.value || run.milestones.myTeamVisible !== undefined) return
    run.milestones.myTeamVisible = elapsed(run)
    maybeReport(run)
  }

  function cancel() {
    stopWorker()
    setRunning(false)
    if (currentRun && status.value === 'running') {
      abandonCareerHistory()
      report(currentRun, 'cancelled')
    }
    if (currentRun) {
      // Nothing comes after this: what is uploaded stays, the rest is lost.
      if (!currentRun.finished) currentRun.settleDataset(null)
      endCareers(currentRun, { complete: false })
    }
    currentRun = null
    if (status.value === 'running') status.value = 'idle'
  }

  return {
    status,
    progress,
    datasetId,
    partial,
    completedVersion,
    careerHistory,
    error,
    running,
    stageLabel,
    stageProgress,
    start,
    cancel,
    markMyTeamVisible,
  }
})
