// Builds gallery/index.html from the renders in editions/, using the app's own card renderer for the text.
//   node design/cards/build-gallery.mjs
import { copyFileSync, existsSync, mkdirSync, symlinkSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { EDITION_MANIFEST } from '../../src/cards/editions.mjs'
import { renderPlayerCard } from '../../src/cards/forged-crest.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const assets = join(here, '../../assets')
const out = join(here, 'gallery')
mkdirSync(join(out, 'img'), { recursive: true })
if (!existsSync(join(out, 'png'))) symlinkSync('../editions', join(out, 'png'))
for (const name of ['club', 'portugal']) copyFileSync(join(assets, `card-studio/${name}.svg`), join(out, `img/${name}.svg`))

const plain = [
  ['Swept', 'A few clean ribs curving out from behind the player.'],
  ['Sunrise', 'Broad, symmetrical panels with fine seams.'],
  ['Chevron', 'Wide V-shaped steps.'],
]
const rare = [
  ['Swept', 'The curved sunburst, with ribbed and hammered inlays.'],
  ['Swept, dark and beaded', 'Dark enamel channels and a string of beads in the rim.'],
  ['Swept, molten', 'The smooth panels ripple like poured metal.'],
]
const OPTIONS = {
  'bronze-nonrare': plain, 'bronze-rare': rare, 'silver-nonrare': plain, 'silver-rare': rare, 'gold-nonrare': plain, 'gold-rare': rare,
  bargain: [['Swept', 'Emerald metal with chrome ribs.'], ['Emerald cut', 'Triangular facets, like a cut stone.'], ['Malachite', 'Banded green terraces edged in chrome.']],
  wonderkid: [['Swept', 'Violet metal with lilac chrome ribs.'], ['Amethyst', 'Triangular crystal facets.'], ['Vortex', 'Blades spiralling out from behind the head.']],
  totw: [['Swept', 'Black with gold ribs.'], ['Shards', 'Gold and gunmetal blades slashing across.'], ['Honeycomb', 'Black hexagonal tiles with scattered gold.']],
  motm: [['Swept', 'Deep red with copper ribs.'], ['Floodlights', 'Beams crossing behind the player.'], ['Swept, molten', 'Liquid ruby panels and a beaded rim.']],
  hero: [['Swept', 'Navy with orange and ivory ribs.'], ['Impact', 'A comic-book burst with halftone dots.'], ['Shards', 'Navy, orange and ivory slashes.']],
  tots: [['Swept', 'Cobalt with gold ribs.'], ['Laurel', 'Gold laurel branches over an engraved rosette.'], ['Stars', 'Gold stars rising across the card.']],
  toty: [['Swept', 'Midnight blue with white-gold ribs and a beaded rim.'], ['Twelve', 'Twelve rays, one per month, through a dial.'], ['Eleven', 'Eleven gold stars, one per player, over laurel branches.']],
  icon: [['Swept', 'Ivory marble with gold ribs.'], ['Laurel', 'Gold laurel branches on marble.'], ['Arch', 'A gold arch around the player, who stands right of centre.']],
}
const player = {
  name: 'Tomás de Albuquerque', rating: 87, primaryPosition: 'CAM', alternatePositions: ['LW', 'RW'], playstylePlus: 'technical',
  attributes: { PAC: 91, SHO: 83, PAS: 88, DRI: 92, DEF: 42, PHY: 74 },
  nation: { label: 'Portugal', src: 'img/portugal.svg' }, club: { label: 'Clube do Mar', src: 'img/club.svg' },
}
const label = (id) => {
  const [edition, variant] = id.split('-')
  return EDITION_MANIFEST[edition].label + ({ rare: ' Rare', nonrare: ' Non-rare' }[variant] ?? '')
}
const card = (id, artwork, prefix) => {
  const [edition, variant] = id.split('-')
  return renderPlayerCard({ player, edition, rare: variant === 'rare', artwork, idPrefix: prefix })
}
// Earlier artwork, if copies of it were saved as img/current-<edition>.webp.
const current = (id) =>
  existsSync(join(out, `img/current-${id}.webp`))
    ? `<figure class="current">${card(id, `img/current-${id}.webp`, `${id}-current`)}<figcaption><b>Before</b><span>For comparison.</span></figcaption></figure>`
    : ''
const sections = Object.entries(OPTIONS).map(([id, options]) => `
<section id="${id}"><h2>${label(id)}</h2><div class="row">
${options.map(([name, note], index) => {
    const letter = 'abc'[index]
    return `<figure>${card(id, `img/${id}-${letter}.webp`, `${id}-${letter}`)}<figcaption><b>${letter.toUpperCase()}. ${name}</b><span>${note}</span><a href="png/${id}-${letter}.png" target="_blank">Full-size PNG</a></figcaption></figure>`
  }).join('\n')}
${current(id)}
</div></section>`).join('')

writeFileSync(join(out, 'index.html'), `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Card designs</title>
<style>
:root{color-scheme:dark}*{box-sizing:border-box}html{scroll-behavior:smooth;scroll-padding-top:120px}
body{margin:0;background:#161d28;color:#eef2f7;font:16px/1.5 system-ui,sans-serif}
header{position:sticky;top:0;z-index:2;background:#161d28f2;border-bottom:1px solid #2c3747;padding:14px clamp(16px,4vw,48px)}
h1{font-size:20px;margin:0}.bar{display:flex;flex-wrap:wrap;gap:8px 24px;align-items:center;justify-content:space-between}
label{cursor:pointer;margin-left:16px}nav{display:flex;gap:6px 16px;overflow-x:auto;margin-top:8px;font-size:14px}nav a{white-space:nowrap}
a{color:#9cc4ff}main{padding:8px clamp(16px,4vw,48px) 64px}h2{font-size:24px;margin:40px 0 12px}
.row{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(100%,300px),1fr));gap:28px}
figure{margin:0}figure svg[role=img][viewBox="0 0 1100 1536"]{width:100%;height:auto;display:block}
figcaption{display:grid;gap:2px;padding-top:6px}figcaption span{color:#a9b5c4;font-size:14px}figcaption a{font-size:14px;justify-self:start}
body:not(.text) figure>svg>*:not([data-layer=artwork]):not(defs){display:none}body:not(.compare) .current{display:none}
</style><body class="text"><header><div class="bar"><h1>Card designs</h1><div><label><input type="checkbox" id="text" checked> Card text</label><label><input type="checkbox" id="compare"> Show previous designs</label></div></div>
<nav>${Object.keys(OPTIONS).map((id) => `<a href="#${id}">${label(id)}</a>`).join('')}</nav></header><main>${sections}</main>
<script>for(const id of ['text','compare']){const box=document.getElementById(id);const set=()=>document.body.classList.toggle(id,box.checked);box.onchange=set;set()}</script></body></html>`)
console.log('gallery/index.html written')
