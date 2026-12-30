<script setup>
import { computed, ref, useId } from 'vue'
import PlayerCard from '../../src/cards/PlayerCard.vue'
import RatingChip from '../../src/components/player-detail/RatingChip.vue'
import {
  ATTRIBUTE_NAMES,
  GOALKEEPING_ATTRIBUTES,
  MENTAL_ATTRIBUTES,
  PHYSICAL_ATTRIBUTES,
  TECHNICAL_ATTRIBUTES,
} from '../../src/utils/attributeInfo'
import { mapPlayerCard, selectPlayerCardEdition } from '../../src/utils/playerCardMapper'

const props = defineProps({
  player: { type: Object, required: true },
  // How much each attribute counts towards FIFA's overall, for the player's position.
  shares: { type: Object, required: true },
})

// The image service that docs/CONFIGURATION.md suggests. It answers with a single pixel when it
// has no picture, or refuses: the card then shows its silhouette.
const FACES = 'https://sortitoutsi.b-cdn.net/uploads/face'
// From this share on, an attribute is one the card rests on.
const MAIN_SHARE = 0.05

const idPrefix = `audit-${useId().replace(/[^a-z0-9_-]/gi, '-')}`
const STATS = ['pac', 'sho', 'pas', 'dri', 'def', 'phy']
const KEEPER_STATS = ['div', 'han', 'kic', 'ref', 'spd', 'pos']

const portrait = ref('')
const face = new Image()
face.onload = () => {
  if (face.naturalWidth > 1) portrait.value = face.src
}
face.src = `${FACES}/${props.player.uid}.png?width=256`

const card = computed(() => {
  const { player } = props
  const names = player.goalkeeper ? KEEPER_STATS : STATS
  return mapPlayerCard({
    ...player,
    ...Object.fromEntries(names.map((name, i) => [name, player.stats[i]])),
    shortPositions: player.positions,
    best_role_overall: player.bestRole,
    numericAttributes: player.attributes,
  })
})
const appearance = computed(() => selectPlayerCardEdition(props.player, card.value))

const isMain = (key) => (props.shares[key] ?? 0) >= MAIN_SHARE
const columns = computed(() =>
  [
    props.player.goalkeeper
      ? { name: 'Goalkeeping', keys: GOALKEEPING_ATTRIBUTES }
      : { name: 'Technical', keys: TECHNICAL_ATTRIBUTES },
    { name: 'Mental', keys: MENTAL_ATTRIBUTES },
    { name: 'Physical', keys: PHYSICAL_ATTRIBUTES },
  ].map(({ name, keys }) => ({
    name,
    keys: keys.filter((key) => props.player.attributes[key] !== undefined),
  }))
)

const signed = (value) => `${value > 0 ? '+' : value < 0 ? '−' : ''}${Math.abs(value).toFixed(1)}`
// How far Overall is above that of players with the same CA.
const fromCA = computed(() => props.player.overall - props.player.caOverall)
const about = computed(() =>
  [`Age ${props.player.age}`, props.player.positions.join(', '), props.player.club || 'No club', `CA ${props.player.ca}`].join(' · ')
)
</script>

<template>
  <article>
    <h2>{{ player.name }}</h2>
    <p class="about">{{ about }}</p>
    <div class="card">
      <PlayerCard :player="card" v-bind="appearance" :id-prefix="idPrefix" :portrait="portrait" />
      <dl>
        <dt>Overall</dt>
        <dd>{{ player.overall }}</dd>
        <template v-if="player.caOverall">
          <dt>Players with CA {{ player.ca }} average</dt>
          <dd>{{ Math.round(player.caOverall) }} <small :class="{ off: Math.abs(fromCA) >= 5 }">{{ signed(fromCA) }}</small></dd>
        </template>
        <dt>FIFA would say, as {{ player.position }}</dt>
        <dd>{{ Math.round(player.fifa) }} <small :class="{ off: Math.abs(player.gap) >= 5 }">{{ signed(player.gap) }}</small></dd>
      </dl>
    </div>
    <div>
      <div class="columns">
        <section v-for="column in columns" :key="column.name">
          <h3>{{ column.name }}</h3>
          <div v-for="key in column.keys" :key="key" class="attribute" :class="{ main: isMain(key) }">
            <span>{{ ATTRIBUTE_NAMES[key].replace(' (Tendency)', '').replace(' Taking', '') }}</span>
            <RatingChip :text="player.attributes[key]" :value="player.attributes[key]" :solid="isMain(key)" />
          </div>
        </section>
      </div>
      <p class="about">Solid: the attributes that decide what FIFA would say. </p>
    </div>
  </article>
</template>

<style scoped>
article { display: grid; align-content: start; gap: 10px; padding: 14px; background: var(--panel); border: 1px solid var(--line); border-radius: 12px; content-visibility: auto; contain-intrinsic-size: auto 760px; }
h2 { font-size: 17px; }
.about { color: var(--soft); font-size: 13px; }
h2 + .about { margin-top: -8px; }
.card { display: grid; grid-template-columns: minmax(0, 210px) minmax(130px, 1fr); gap: 16px; }
dl { margin: 0; font-variant-numeric: tabular-nums; }
dt { font-size: 13px; color: var(--soft); }
dd { margin: 0 0 12px; font-size: 22px; }
small { font-size: 14px; color: var(--soft); }
.off { color: light-dark(#b42318, #ff9a8f); font-weight: 650; }
h3 { font-size: 12px; font-weight: 600; color: var(--soft); margin-bottom: 4px; }
.columns { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 14px; margin-bottom: 8px; }
.attribute { display: grid; grid-template-columns: minmax(0, 1fr) 28px; align-items: center; gap: 6px; font-size: 12.5px; margin-bottom: 2px; }
.attribute span:first-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.attribute.main span:first-child { font-weight: 650; }
.attribute :deep(.rating-chip) { height: 20px; }
@media (max-width: 430px) { .columns { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
