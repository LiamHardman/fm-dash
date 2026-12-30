<script setup>
import { computed, reactive, ref, watch } from 'vue'
import AuditPlayer from './AuditPlayer.vue'

const GROUPS = {
  Goalkeepers: ['GK'],
  'Centre-backs': ['DC'],
  'Full-backs': ['DL', 'DR', 'WBL', 'WBR'],
  Midfielders: ['DM', 'MC', 'ML', 'MR', 'AMC'],
  Wingers: ['AML', 'AMR'],
  Strikers: ['ST'],
}

// The lists of players: of a band, or of the whole save.
const LISTS = {
  aboveCA: 'Overall above CA',
  belowCA: 'Overall below CA',
  highestCA: 'Highest CA',
  tooHigh: 'Stats too high',
  tooLow: 'Stats too low',
}

const reports = ref([])
const failure = ref('')
// The view is in the address, so that it survives a reload and can be shared.
const view = reactive({ save: 0, band: 5, side: 'aboveCA', group: '' })
for (const [key, value] of new URLSearchParams(location.hash.slice(1))) {
  if (key in view) view[key] = typeof view[key] === 'number' ? Number(value) || 0 : value
}
if (!(view.side in LISTS)) view.side = 'aboveCA'
if (!(view.group in GROUPS)) view.group = ''
watch(view, () => history.replaceState(null, '', `#${new URLSearchParams(view)}`))

fetch('./reports.json')
  .then((response) => {
    if (!response.ok) throw new Error(`reports.json: ${response.status}`)
    return response.json()
  })
  .then((data) => {
    if (!data[view.save]) view.save = 0
    if (!data[view.save].bands[view.band]) view.band = 0
    reports.value = data
  })
  .catch((error) => {
    failure.value = `The report could not be loaded (${error.message}).`
  })

const PAGE = 24
const shown = ref(PAGE)
watch(view, () => {
  shown.value = PAGE
})

const report = computed(() => reports.value[view.save])
const band = computed(() => report.value.bands[view.band])
const wholeSave = computed(() => view.side === 'highestCA')
const listed = computed(() => (wholeSave.value ? report.value : band.value)[view.side])
const players = computed(() =>
  listed.value.filter((player) => !view.group || GROUPS[view.group].includes(player.position))
)
const off = (band) => (band.tooHighPct + band.tooLowPct).toFixed(0)
const bandName = ({ from, to }) => (to === 100 ? '90+' : `${from}–${to - 1}`)
</script>

<template>
  <p v-if="failure" role="alert" class="note">{{ failure }}</p>
  <p v-else-if="!report" class="note">Loading…</p>
  <template v-else>
    <header>
      <div class="title">
        <h1>Overall audit</h1>
        <div class="choices" role="group" aria-label="Save">
          <button v-for="(item, i) in reports" :key="i" :aria-pressed="view.save === i" @click="view.save = i">
            {{ item.saveName || `Save ${i + 1}` }}
          </button>
        </div>
        <span class="muted">{{ report.players.toLocaleString('en') }} players, {{ report.gameDate }}</span>
      </div>
      <div class="bands" role="group" aria-label="Overall">
        <button v-for="(item, i) in report.bands" :key="item.from" :aria-pressed="view.band === i" @click="view.band = i">
          <b>{{ bandName(item) }}</b>
          <span title="How far Overall is from that of players with the same CA, on average">CA gap {{ item.caDistance }}</span>
          <span title="Cards whose stats are 5 or more points off their Overall">Cards off {{ off(item) }}%</span>
        </button>
      </div>
      <div class="title">
        <div class="choices" role="group" aria-label="List">
          <button v-for="(name, key) in LISTS" :key="key" :aria-pressed="view.side === key" @click="view.side = key">{{ name }}</button>
        </div>
        <label>Position
          <select v-model="view.group">
            <option value="">All</option>
            <option v-for="(_, name) in GROUPS" :key="name">{{ name }}</option>
          </select>
        </label>
        <span v-if="wholeSave" class="muted">The {{ players.length }} players with the highest CA in the save, in any rating band.</span>
        <span v-else class="muted">{{ players.length }} players rated {{ bandName(band) }}.</span>
      </div>
    </header>
    <main>
      <AuditPlayer v-for="player in players.slice(0, shown)" :key="`${view.save}-${player.uid}`" :player="player"
        :shares="report.attributeShares[player.position]" />
    </main>
    <p v-if="players.length > shown" class="note"><button @click="shown += PAGE">Show more</button></p>
    <p v-if="!players.length" class="note">No cards here. Choose another position or rating band.</p>
    <footer class="muted">
      “CA gap” is how far Overall is from the average of players with the same Current Ability.
      “FIFA would say” is the overall that FIFA 23 gives a card with these stats. No
      FIFA 23 card is rated below 46, so it is an estimate for lower ratings.
    </footer>
  </template>
</template>

<style>
:root {
  color-scheme: light dark;
  --page: light-dark(#f3f4f6, #101318);
  --panel: light-dark(#fff, #1a1e25);
  --line: light-dark(#d9dce1, #2e343e);
  --ink: light-dark(#16191d, #eceef1);
  --soft: light-dark(#5a626d, #a0a8b4);
  --accent: light-dark(#1d4ed8, #7aa5ff);
  --surface-border-strong: var(--line);
}
* { box-sizing: border-box; }
body { margin: 0; background: var(--page); color: var(--ink); font: 14px/1.4 system-ui, sans-serif; }
h1, h2, h3, p { margin: 0; }
header { padding: 14px clamp(12px, 2vw, 28px); display: grid; gap: 12px; background: var(--panel); border-bottom: 1px solid var(--line); }
h1 { font-size: 18px; }
.title { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 16px; }
.choices { display: flex; flex-wrap: wrap; gap: 6px; }
button, select { font: inherit; color: inherit; background: transparent; border: 1px solid var(--line); border-radius: 7px; padding: 6px 12px; cursor: pointer; }
select { background: var(--panel); margin-left: 6px; }
button:hover { border-color: var(--accent); }
button[aria-pressed='true'] { border-color: var(--accent); box-shadow: inset 0 0 0 1px var(--accent); }
:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.bands { display: grid; grid-template-columns: repeat(auto-fit, minmax(128px, 1fr)); gap: 6px; }
.bands button { display: grid; justify-items: start; padding: 6px 10px; font-variant-numeric: tabular-nums; }
.bands b { font-size: 16px; }
.bands span { font-size: 12px; color: var(--soft); }
.muted { color: var(--soft); }
main { padding: 16px clamp(12px, 2vw, 28px); display: grid; grid-template-columns: repeat(auto-fill, minmax(min(660px, 100%), 1fr)); gap: 16px; }
footer, .note { padding: 8px clamp(12px, 2vw, 28px) 24px; max-width: 90ch; }
</style>
