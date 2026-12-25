<template>
  <article class="target" :class="{ 'target--open': expanded }">
    <div class="target__row">
      <div class="target__player">
        <button v-if="player" type="button" class="target__name" @click="$emit('open')">
          <b>{{ player.name }}</b>
          <small>{{ facts }}</small>
        </button>
        <template v-else-if="entry.state === 'loading'">
          <q-skeleton type="text" width="60%" />
          <q-skeleton type="text" width="85%" />
          <span class="sr-only" role="status">Loading player</span>
        </template>
        <template v-else>
          <b class="target__unknown">Player {{ item.playerRef.playerUid }}</b>
          <small class="target__problem">{{ problem }}</small>
        </template>
      </div>

      <div class="target__now">
        <span><small>Value</small>{{ player ? valueText(player, symbol) : '–' }}</span>
        <span><small>Wage p/w</small>{{ player ? wageText(player, symbol) : '–' }}</span>
      </div>

      <q-select
        :model-value="item.status"
        :options="statuses"
        emit-value
        map-options
        outlined
        dense
        options-dense
        label="Status"
        @update:model-value="$emit('update', { status: $event })"
      />
      <q-select
        :model-value="item.priority"
        :options="PRIORITIES"
        emit-value
        map-options
        outlined
        dense
        options-dense
        label="Priority"
        @update:model-value="$emit('update', { priority: $event })"
      />
      <q-input
        v-for="field in amountFields"
        :key="field.key"
        :model-value="amountText(item[field.key])"
        outlined
        dense
        inputmode="decimal"
        placeholder="0"
        stack-label
        :label="field.label"
        @change="setAmount(field.key, $event)"
      />

      <div class="target__actions">
        <q-btn
          flat
          round
          dense
          :icon="hasDetails ? 'sticky_note_2' : 'edit_note'"
          :color="hasDetails ? 'primary' : undefined"
          aria-label="Tags and notes"
          :aria-expanded="expanded"
          @click="expanded = !expanded"
        >
          <q-tooltip>Tags and notes</q-tooltip>
        </q-btn>
        <q-btn flat round dense icon="close" aria-label="Remove target" @click="$emit('remove')">
          <q-tooltip>Remove from this shortlist</q-tooltip>
        </q-btn>
      </div>
    </div>

    <div v-if="!expanded && hasDetails" class="target__summary">
      <span v-for="tag in item.tags" :key="tag" class="target__tag">{{ tag }}</span>
      <span class="target__note">{{ item.notes }}</span>
    </div>
    <div v-if="expanded" class="target__details">
      <q-input
        :model-value="item.tags.join(', ')"
        outlined
        dense
        label="Tags"
        hint="Separate tags with commas"
        @change="setTags"
      />
      <q-input
        :model-value="item.notes"
        outlined
        dense
        autogrow
        maxlength="2000"
        label="Notes"
        @change="$emit('update', { notes: $event.target.value })"
      />
    </div>
  </article>
</template>

<script setup>
import { computed, ref } from 'vue'
import { parseCurrencyString } from '../../utils/currencyUtils'
import { valueText, wageText } from '../../utils/playerFacts'

const PRIORITIES = [
  { label: 'High', value: 'high' },
  { label: 'Medium', value: 'medium' },
  { label: 'Low', value: 'low' },
]
const PROBLEMS = {
  expired: 'The save they were in has expired or was deleted',
  missing: 'No longer in the save they were added from',
  failed: 'Could not load their save',
}

const props = defineProps({
  // { item, player, state, currencySymbol }
  entry: { type: Object, required: true },
  statuses: { type: Array, required: true },
  // Those of the list, which the planned amounts are in.
  currency: { type: String, required: true },
  wagePeriod: { type: String, required: true },
})
const emit = defineEmits(['open', 'update', 'remove'])

const expanded = ref(false)
const item = computed(() => props.entry.item)
const player = computed(() => props.entry.player)
const symbol = computed(() => props.entry.currencySymbol || '')
const problem = computed(() => PROBLEMS[props.entry.state] || 'Unavailable')
const hasDetails = computed(() => item.value.tags.length > 0 || !!item.value.notes)
const facts = computed(() => {
  const { club, position, age, overall } = player.value
  return [club || 'No club', position, age && `Age ${age}`, overall && `Rated ${overall}`]
    .filter(Boolean)
    .join(' · ')
})
const amountFields = computed(() => [
  { key: 'targetFee', label: `Fee (${props.currency})` },
  { key: 'targetWage', label: `Wage (${props.currency}/${props.wagePeriod})` },
])

const amountText = (amount) => (amount ? amount.toLocaleString('en-GB') : '')
function setAmount(key, event) {
  // Such as 60,000, 750k or £1.5M. Without a number it is 0, which the server needs for none.
  const amount = Math.max(0, parseCurrencyString(event.target.value) ?? 0)
  // The field only follows an amount that changes, so "22m" for 22,000,000 would stay.
  event.target.value = amountText(amount)
  emit('update', { [key]: amount })
}
// The server refuses a list with more than 20 tags on a player, or 40 characters in one.
const setTags = (event) =>
  emit('update', {
    tags: event.target.value
      .split(',')
      .map((tag) => tag.trim().slice(0, 40))
      .filter(Boolean)
      .slice(0, 20),
  })
</script>

<style lang="scss" scoped>
.target {
  padding: 0.6rem 0.75rem;
  border-top: 1px solid var(--surface-border);

  &:first-child { border-top: 0; }
  small { display: block; color: var(--text-secondary); font-size: 0.75rem; }
}
.target__row {
  display: grid;
  grid-template-columns: minmax(200px, 2.2fr) minmax(150px, 1fr) minmax(130px, 0.9fr) minmax(118px, 0.8fr) repeat(2, minmax(130px, 0.9fr)) auto;
  gap: 0.6rem;
  align-items: center;
}
.target__player { min-width: 0; }
.target__name {
  display: block;
  width: 100%;
  padding: 0.25rem;
  border: 0;
  border-radius: var(--radius-sm);
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;

  b { color: var(--accent); }
  .body--dark & b { color: var(--text-primary); }
  &:hover { background: var(--accent-soft); }
  &:hover b { text-decoration: underline; }
}
.target__unknown, .target .target__problem { padding: 0 0.25rem; }
.target .target__problem { color: #b45309; }
.body--dark .target .target__problem { color: #fbbf24; }
.target__now {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0.5rem;
  font-weight: 600;
  white-space: nowrap;

  small { font-weight: 400; }
}
.target__actions { display: flex; }
.target__summary {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.25rem 0.25rem 0;
  font-size: 0.8rem;
  color: var(--text-secondary);
}
.target__tag { padding: 0 0.45rem; border-radius: 999px; background: var(--accent-soft-strong); white-space: nowrap; }
.target__note { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.target__details { display: grid; grid-template-columns: 1fr 2fr; gap: 0.75rem; padding-top: 0.75rem; }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }

@media (max-width: 1150px) {
  .target__row { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .target__player { grid-column: 1 / 3; }
  .target__now { grid-column: 3 / 4; }
  .target__actions { grid-column: 4; grid-row: 1; justify-self: end; }
}
@media (max-width: 600px) {
  .target__row { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .target__player { grid-column: 1 / -1; padding-right: 4.5rem; }
  .target__now { grid-column: 1 / -1; }
  .target__actions { grid-column: 2; }
  .target__details { grid-template-columns: 1fr; }
}
</style>
