import { encodePng } from './png-encode.mjs';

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
    const response = await fetch(new URL(source, document.baseURI));
    if (!response.ok) throw new Error(`Unable to load card image (${response.status}).`);
    const blob = await response.blob();
    const dataUri = await new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(reader.result);
      reader.onerror = () => reject(reader.error);
      reader.readAsDataURL(blob);
    });
    image.setAttribute('href', dataUri);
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
    // Both encodings are lossless; keep whichever is smaller.
    const [native, optimised] = await Promise.all([
      new Promise(resolve => canvas.toBlob(resolve, 'image/png')),
      Promise.resolve().then(() => encodePng(context.getImageData(0, 0, canvas.width, canvas.height))).catch(() => null),
    ]);
    const smallest = [native, optimised].filter(Boolean).sort((a, b) => a.size - b.size)[0];
    if (!smallest) throw new Error('PNG encoding failed.');
    return smallest;
  } finally {
    URL.revokeObjectURL(objectUrl);
  }
}
