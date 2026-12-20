import { encodePng } from './png-encode.mjs';

// A small pool of encoder workers, shared by every export and created on first use. Encoding
// one card takes around a second, so doing it on the main thread would freeze the page.
const POOL_SIZE = Math.max(1, Math.min(4, (globalThis.navigator?.hardwareConcurrency || 2) - 1));
const workers = [];
const queue = [];
const pending = new Map();
let nextId = 0;
let unavailable = typeof Worker === 'undefined';

function spawn() {
  const worker = new Worker(new URL('../workers/pngEncodeWorker.js', import.meta.url), { type: 'module' });
  const slot = { worker, busy: null };
  worker.onmessage = ({ data }) => {
    const job = pending.get(data.id);
    pending.delete(data.id);
    slot.busy = null;
    if (data.error) job.reject(new Error(data.error));
    else job.resolve(data.blob);
    pump();
  };
  worker.onerror = event => {
    // A worker that cannot start (or crashes) hands its job back to the main thread.
    event.preventDefault?.();
    workers.splice(workers.indexOf(slot), 1);
    worker.terminate();
    if (!workers.length) unavailable = true;
    const job = slot.busy && pending.get(slot.busy.id);
    if (job) {
      pending.delete(slot.busy.id);
      encodeHere(job);
    }
    pump();
  };
  workers.push(slot);
  return slot;
}

function encodeHere({ imageData, resolve, reject }) {
  try {
    resolve(encodePng(imageData));
  } catch (error) {
    reject(error);
  }
}

function pump() {
  if (unavailable) {
    while (queue.length) encodeHere(queue.shift());
    return;
  }
  while (queue.length) {
    let slot = workers.find(candidate => !candidate.busy);
    if (!slot && workers.length < POOL_SIZE) {
      try {
        slot = spawn();
      } catch {
        unavailable = !workers.length;
        if (unavailable) return pump();
      }
    }
    if (!slot) return;
    const job = queue.shift();
    job.id = nextId++;
    slot.busy = job;
    pending.set(job.id, job);
    const { width, height, data } = job.imageData;
    // Copied, not transferred, so a worker that fails can hand the job back intact.
    slot.worker.postMessage({ id: job.id, width, height, buffer: data.buffer });
  }
}

/** Encodes ImageData to a PNG Blob on a worker, falling back to this thread if workers are unavailable. */
export function encodePngOffThread(imageData) {
  return new Promise((resolve, reject) => {
    queue.push({ imageData, resolve, reject });
    pump();
  });
}
