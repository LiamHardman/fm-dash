// A small pool of workers that draw, compress and zip cards, shared by every export. Compression
// alone takes a few hundred milliseconds of CPU per card.

// Half the cores: using them all starves the browser's own threads, and the page stutters.
export const POOL_SIZE = Math.max(1, Math.min(4, Math.floor((globalThis.navigator?.hardwareConcurrency || 2) / 2)));
// Idle workers are let go, along with the decoded card artwork they hold (~6 MB a design).
const IDLE_MS = 30000;
const workers = [];
const queue = [];
let nextId = 0;
let idleTimer = null;
let unavailable = typeof Worker === 'undefined' || typeof OffscreenCanvas === 'undefined';

function remove(slot) {
  slot.worker.terminate();
  const index = workers.indexOf(slot);
  if (index >= 0) workers.splice(index, 1);
}

function spawn() {
  const worker = new Worker(new URL('../workers/cardExportWorker.js', import.meta.url), { type: 'module' });
  const slot = { worker, job: null, started: false };
  const finish = settle => {
    const { job } = slot;
    slot.job = null;
    if (job) settle(job);
    pump();
  };
  worker.onmessage = ({ data }) => {
    if (data.id !== slot.job?.id) return;
    slot.started = true;
    finish(job => (data.error ? job.reject(new Error(data.error)) : job.resolve(data.blob)));
  };
  worker.onerror = event => {
    event.preventDefault?.();
    remove(slot);
    // One that never answered could not be loaded, and nor will the next.
    if (!slot.started && !workers.length) unavailable = true;
    finish(job => job.reject(new Error('The card export worker failed.')));
  };
  workers.push(slot);
  return slot;
}

function pump() {
  clearTimeout(idleTimer);
  while (queue.length) {
    if (unavailable) {
      queue.shift().reject(new Error('Card export workers are unavailable.'));
      continue;
    }
    let slot = workers.find(candidate => !candidate.job);
    if (!slot) {
      if (workers.length >= POOL_SIZE) return;
      try {
        slot = spawn();
      } catch {
        unavailable = !workers.length;
        if (unavailable) continue;
        return;
      }
    }
    const job = queue.shift();
    slot.job = job;
    try {
      slot.worker.postMessage({ id: job.id, ...job.message }, job.transfer);
    } catch (error) {
      slot.job = null;
      job.reject(error);
    }
  }
  if (workers.length && workers.every(slot => !slot.job)) {
    idleTimer = setTimeout(() => [...workers].forEach(remove), IDLE_MS);
  }
}

/** Runs a job on a worker and resolves to its Blob. Rejects if it fails: callers have a fallback. */
export function runExportJob(message, transfer = []) {
  return new Promise((resolve, reject) => {
    queue.push({ id: nextId++, message, transfer, resolve, reject });
    pump();
  });
}
