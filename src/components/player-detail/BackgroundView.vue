<template>
    <div>
        <div class="background-columns">
            <CareerTable :dataset-id="datasetId" :uid="details.uid" :name="player.name" :goalkeeper="details.isGoalkeeper" />
            <section>
                <h3 class="detail-heading">Person and contract</h3>
                <table class="facts">
                    <tbody>
                        <tr v-for="fact in facts" :key="fact.name" :class="{ 'as-of-now': fact.isOfNow }">
                            <th scope="row">{{ fact.name }}</th>
                            <td class="facts__value">
                                {{ fact.value || '–' }}
                                <InfoTooltip v-if="fact.hint" :text="fact.hint" />
                            </td>
                            <td v-if="opponent" class="facts__versus">{{ fact.versus || '–' }}</td>
                        </tr>
                    </tbody>
                </table>
            </section>
            <section v-if="hasHiddenAttributes([player])" :class="{ 'as-of-now': details.monthShown }">
                <template v-if="uiStore.showHiddenAttributes">
                    <HiddenAttributes name="Personality" :player="player" :opponent="opponent" />
                    <HiddenAttributes class="background-columns__next" name="Hidden" :player="player" :opponent="opponent" />
                </template>
                <template v-else>
                    <h3 class="detail-heading">Hidden attributes</h3>
                    <p class="detail-note">
                        This save has them, but they are switched off in Settings, under Display.
                    </p>
                </template>
            </section>
        </div>
    </div>
</template>

<script setup>
import { computed } from 'vue'
import { useUiStore } from '../../stores/uiStore'
import { abilityText } from '../../utils/caSource'
import { hasHiddenAttributes } from '../../utils/hiddenAttributes'
import { monthText } from '../../utils/playerFacts'
import { getBestPlaystyle } from '../../utils/playstyle'
import CareerTable from './CareerTable.vue'
import HiddenAttributes from './HiddenAttributes.vue'
import InfoTooltip from './InfoTooltip.vue'

const props = defineProps({
  // What usePlayerDetails gives.
  details: { type: Object, required: true },
  datasetId: { type: String, default: null },
})

const uiStore = useUiStore()
const player = computed(() => props.details.player)
const opponent = computed(() => props.details.opponent)

const percentText = (value) => (value > 0 ? `${value}%` : '')
// Out of 20 each.
function feetText({ attributes }) {
  const feet = [attributes?.['Left Foot'], attributes?.['Right Foot']]
  return feet.every(Boolean) ? feet.join(' / ') : ''
}
// The save only has those `ofNow` of today.
const FACTS = [
  { name: 'Personality', read: (p) => p.personality, ofNow: () => true },
  { name: 'With the media', read: (p) => p.media_handling, ofNow: () => true },
  {
    name: 'Playstyle',
    read: (p) => getBestPlaystyle(p)?.playstyle,
    hint: (p) => getBestPlaystyle(p)?.significance,
  },
  { name: 'Also a national of', read: (p) => p.secondNationalities?.join(', ') },
  { name: 'Left / right foot', read: feetText, ofNow: () => true },
  { name: 'On loan from', read: (p) => p.parentClub, ofNow: () => true },
  { name: 'Loan ends', read: (p) => monthText(p.loanEnd), ofNow: () => true },
  { name: 'Contract ends', read: (p) => monthText(p.contractEnd), ofNow: () => true },
  { name: 'Joined', read: (p) => monthText(p.clubJoinDate) },
  {
    name: 'Current ability',
    read: (p) => uiStore.showCA && p.saveCa > 0 && abilityText(p),
    ofNow: (p) => !p.caIsEstimate,
  },
  { name: 'Potential ability', read: (p) => uiStore.showPA && p.pa > 0 && p.pa },
  { name: 'Condition', read: (p) => percentText(p.condition), ofNow: () => true },
  { name: 'Match sharpness', read: (p) => percentText(p.sharpness), ofNow: () => true },
]
// Only what the import has for one of the two.
const facts = computed(() =>
  FACTS.map(({ name, read, hint, ofNow }) => ({
    name,
    value: read(player.value),
    versus: opponent.value && read(opponent.value),
    hint: hint?.(player.value),
    isOfNow: !!props.details.monthShown && !!ofNow?.(player.value),
  })).filter(({ value, versus }) => value || versus)
)
</script>

<style lang="scss" scoped>
.background-columns {
    display: grid;
    grid-template-columns: minmax(0, 1.5fr) minmax(0, 1fr) minmax(0, 1fr);
    gap: 22px 36px;

    &__next {
        margin-top: 16px;
    }

    @media (max-width: 1180px) {
        grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr);
    }

    @media (max-width: 760px) {
        grid-template-columns: minmax(0, 1fr);
    }
}

.facts {
    width: 100%;
    // A longer value, as of another year, does not move the columns or the rows.
    table-layout: fixed;
    border-collapse: collapse;

    th,
    td {
        padding: 7px 10px 7px 0;
        border-bottom: 1px solid var(--surface-border);
        text-align: left;
        vertical-align: top;
    }

    th {
        color: var(--text-secondary);
        font-weight: 400;
    }

    td {
        font-weight: 600;
    }

    &__value {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__versus {
        color: var(--versus);
    }
}
</style>
