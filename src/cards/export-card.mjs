import { runExportJob } from './export-pool.mjs';
import { PORTRAIT_FADE } from './forged-crest.mjs';
import { cardFormat, clampCardQuality } from './image-format.mjs';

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

const absoluteUrl = source => new URL(source, document.baseURI).href;

/** Decodes an SVG element at the given size, with its images embedded so that Canvas accepts it. */
async function decodeSvg(svg, width, height) {
  svg.setAttribute('width', width);
  svg.setAttribute('height', height);
  await Promise.all([...svg.querySelectorAll('image')].map(async image => {
    const source = image.getAttribute('href');
    if (!source || source.startsWith('data:')) return;
    image.setAttribute('href', await readDataUri(absoluteUrl(source)));
  }));
  const objectUrl = URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(svg)], { type: 'image/svg+xml;charset=utf-8' }));
  try {
    const decoded = new Image();
    decoded.src = objectUrl;
    await decoded.decode();
    return decoded;
  } finally {
    URL.revokeObjectURL(objectUrl);
  }
}

const imageBox = image => ({
  href: absoluteUrl(image.getAttribute('href')),
  ...Object.fromEntries(['x', 'y', 'width', 'height'].map(name => [name, Number(image.getAttribute(name) ?? 0)])),
});

/**
 * Takes the layers a worker draws (marked data-layer by the renderer) out of the SVG, leaving the
 * light part, and describes them.
 */
export function takeLayers(svg) {
  const take = name => {
    const node = svg.querySelector(`[data-layer="${name}"]`);
    node?.remove();
    return node;
  };
  const backdrop = take('backdrop');
  const artwork = take('artwork');
  const portrait = take('portrait');
  return {
    backdrop: backdrop && { d: backdrop.getAttribute('d'), fill: backdrop.getAttribute('fill') },
    artwork: { ...imageBox(artwork), radius: Number(artwork.dataset.radius) },
    portrait: portrait && {
      ...imageBox(portrait.querySelector('image')),
      left: Number(portrait.dataset.left),
      right: Number(portrait.dataset.right),
      fadeFrom: PORTRAIT_FADE.from,
      fadeEnd: PORTRAIT_FADE.end,
    },
  };
}

async function exportOnWorker(svg, width, height, scale, output) {
  const layers = takeLayers(svg);
  const overlay = await createImageBitmap(await decodeSvg(svg, width, height));
  return runExportJob({ type: 'card', scene: { width, height, scale, ...layers, overlay }, ...output }, [overlay]);
}

/** Slower, and larger files, but works in every browser and for every kind of image. */
async function exportHere(svg, width, height, { format, quality }) {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  canvas.getContext('2d').drawImage(await decodeSvg(svg, width, height), 0, 0, width, height);
  const blob = await new Promise(resolve => canvas.toBlob(resolve, `image/${format}`, quality / 100));
  if (!blob) throw new Error('Unable to encode the card image.');
  return blob;
}

/**
 * Export a rendered card as an image Blob. The main thread only rasterises the text and badges.
 * Scale 1 is the card artwork's native resolution: higher scales only upsample it.
 * `format` and `quality` are described in image-format.mjs. The blob is a PNG if the browser cannot
 * write the format asked for, so name the file by the blob's type (cardExtension).
 */
export async function cardBlob(svgElement, { scale = 1, format, quality } = {}) {
  if (!Number.isFinite(scale) || scale <= 0 || scale > 4) throw new RangeError('Export scale must be between 0 and 4.');
  const output = { format: cardFormat(format), quality: clampCardQuality(quality) };
  await document.fonts.ready;
  const width = Math.round(svgElement.viewBox.baseVal.width * scale);
  const height = Math.round(svgElement.viewBox.baseVal.height * scale);
  try {
    return await exportOnWorker(svgElement.cloneNode(true), width, height, scale, output);
  } catch {
    return exportHere(svgElement.cloneNode(true), width, height, output);
  }
}
