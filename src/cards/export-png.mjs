import { encodePngOffThread } from './png-encode-pool.mjs';

// Images embedded as data URIs, by URL. Card artwork is ~3 MB, so re-reading it for every card
// of a squad export dominated the main thread's work. Kept small: portraits are one per player.
const DATA_URI_CACHE_SIZE = 24;
const dataUris = new Map();

function readDataUri(url) {
  if (dataUris.has(url)) {
    const cached = dataUris.get(url);
    dataUris.delete(url); // re-inserted below: most recently used last
    dataUris.set(url, cached);
    return cached;
  }
  const load = (async () => {
    const response = await fetch(url);
    if (!response.ok) throw new Error(`Unable to load card image (${response.status}).`);
    const blob = await response.blob();
    return await new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(reader.result);
      reader.onerror = () => reject(reader.error);
      reader.readAsDataURL(blob);
    });
  })();
  dataUris.set(url, load);
  load.catch(() => dataUris.get(url) === load && dataUris.delete(url));
  while (dataUris.size > DATA_URI_CACHE_SIZE) dataUris.delete(dataUris.keys().next().value);
  return load;
}

/**
 * Embed runtime images before export so the complete SVG can be decoded by Canvas.
 * Scale 1 is the card artwork's native resolution: higher scales only upsample it.
 */
export async function cardPngBlob(svgElement, scale = 1) {
  if (!Number.isFinite(scale) || scale <= 0 || scale > 4) throw new RangeError('Export scale must be between 0 and 4.');
  await document.fonts.ready;
  const clone = svgElement.cloneNode(true);
  await Promise.all([...clone.querySelectorAll('image')].map(async image => {
    const source = image.getAttribute('href');
    if (!source || source.startsWith('data:')) return;
    image.setAttribute('href', await readDataUri(new URL(source, document.baseURI).href));
  }));
  const objectUrl = URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(clone)], { type: 'image/svg+xml;charset=utf-8' }));
  try {
    const decoded = new Image();
    decoded.src = objectUrl;
    await decoded.decode();
    const canvas = document.createElement('canvas');
    canvas.width = Math.round(svgElement.viewBox.baseVal.width * scale);
    canvas.height = Math.round(svgElement.viewBox.baseVal.height * scale);
    const context = canvas.getContext('2d', { willReadFrequently: true });
    context.drawImage(decoded, 0, 0, canvas.width, canvas.height);
    // Both encodings are lossless; keep whichever is smaller. The browser's own encoder already
    // runs off the main thread, and ours runs on a worker.
    const [native, optimised] = await Promise.all([
      new Promise(resolve => canvas.toBlob(resolve, 'image/png')),
      encodePngOffThread(context.getImageData(0, 0, canvas.width, canvas.height)).catch(() => null),
    ]);
    const smallest = [native, optimised].filter(Boolean).sort((a, b) => a.size - b.size)[0];
    if (!smallest) throw new Error('PNG encoding failed.');
    return smallest;
  } finally {
    URL.revokeObjectURL(objectUrl);
  }
}
