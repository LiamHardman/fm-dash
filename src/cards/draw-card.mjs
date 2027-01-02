// Draws a card's pixels in a worker. Workers cannot decode SVG, so the main thread sends the text,
// badges and rail as a bitmap (`overlay`); the big images under it are fetched and drawn here.

const ARTWORK_CACHE_SIZE = 6; // the bronze, silver and gold designs, plain and rare
const artworks = new Map();

async function loadBitmap(url) {
  const response = await fetch(url);
  if (!response.ok) throw new Error(`Unable to load card image (${response.status}).`);
  return createImageBitmap(await response.blob());
}

function loadArtwork(url) {
  const bitmap = artworks.get(url) ?? loadBitmap(url);
  artworks.delete(url);
  artworks.set(url, bitmap); // most recently used last
  bitmap.catch(() => artworks.get(url) === bitmap && artworks.delete(url));
  if (artworks.size > ARTWORK_CACHE_SIZE) artworks.delete(artworks.keys().next().value);
  return bitmap;
}

/** SVG's preserveAspectRatio="xMid… meet": the largest fit, centred, aligned vertically by `alignY`. */
export function fitImage(image, box, alignY) {
  const ratio = Math.min(box.width / image.width, box.height / image.height);
  const width = image.width * ratio;
  const height = image.height * ratio;
  return [box.x + (box.width - width) / 2, box.y + (box.height - height) * alignY, width, height];
}

function context2d(width, height, scale) {
  const context = new OffscreenCanvas(width, height).getContext('2d', { willReadFrequently: true });
  context.scale(scale, scale);
  context.imageSmoothingQuality = 'high';
  return context;
}

/** Returns the canvas context the card is drawn on. `scene` is described in export-card.mjs. */
export async function drawCard({ width, height, scale, backdrop, artwork, portrait, overlay }) {
  const [art, face] = await Promise.all([loadArtwork(artwork.href), portrait && loadBitmap(portrait.href)]);
  const context = context2d(width, height, scale);
  if (backdrop) {
    context.fillStyle = backdrop.fill;
    context.fill(new Path2D(backdrop.d));
  }
  context.save();
  context.beginPath();
  context.roundRect(artwork.x, artwork.y, artwork.width, artwork.height, artwork.radius);
  context.clip();
  context.drawImage(art, ...fitImage(art, artwork, 0.5));
  context.restore();
  if (face) {
    // Faded out at the bottom on its own canvas, so that the card underneath is not.
    const layer = context2d(width, height, scale);
    layer.drawImage(face, ...fitImage(face, portrait, 1));
    face.close();
    const fade = layer.createLinearGradient(0, 0, 0, portrait.fadeEnd);
    fade.addColorStop(portrait.fadeFrom, '#000');
    fade.addColorStop(1, 'transparent');
    layer.globalCompositeOperation = 'destination-in';
    layer.fillStyle = fade;
    layer.fillRect(portrait.left, portrait.y, portrait.right - portrait.left, portrait.height);
    context.setTransform(1, 0, 0, 1, 0, 0);
    context.drawImage(layer.canvas, 0, 0);
  }
  context.setTransform(1, 0, 0, 1, 0, 0);
  context.drawImage(overlay, 0, 0);
  overlay.close();
  return context;
}
