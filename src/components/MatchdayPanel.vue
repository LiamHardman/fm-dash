<template>
    <div class="matchday">
        <EmptyState
            v-if="!selected"
            icon="event_busy"
            title="Nobody is available"
            description="Every player is injured, suspended or too tired to pick."
        />
        <template v-else>
            <SectionCard title="Best formations today" icon="stadium">
                <p class="matchday-note">{{ basis }}</p>
                <div class="formation-options" role="group" aria-label="Formation">
                    <button
                        v-for="(formation, index) in options"
                        :key="formation.key"
                        type="button"
                        class="formation-option"
                        :class="{ 'formation-option--selected': formation.key === selected.key }"
                        :aria-pressed="formation.key === selected.key"
                        @click="selectedKey = formation.key"
                    >
                        <span class="formation-option__name">{{ index + 1 }}. {{ formation.name }}</span>
                        <span class="formation-option__rating">
                            Rated {{ formation.rating.toFixed(1) }}
                            <template v-if="!isFullTeam(formation)"> · only {{ formation.starters.length }} of 11 filled</template>
                        </span>
                    </button>
                </div>
            </SectionCard>

            <div class="matchday-columns">
                <SectionCard :title="selected.name" icon="sports_soccer">
                    <PitchDisplay
                        :formation="selected.layout"
                        :players="pitchPlayers"
                        display-mode="cards"
                        disable-drag
                        :currency-symbol="currencySymbol"
                        :dataset-id="datasetId"
                        @player-click="openFromPitch"
                    />
                </SectionCard>

                <SectionCard title="Team sheet" icon="checklist">
                    <div class="team-sheet-scroll">
                        <table class="team-sheet">
                            <thead>
                                <tr>
                                    <th scope="col">Pos</th>
                                    <th scope="col">Player</th>
                                    <th scope="col" class="num">Ability</th>
                                    <th scope="col" class="num">Cond.</th>
                                    <th scope="col" class="num">Sharp.</th>
                                    <th scope="col" class="num">Today</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="starter in teamSheet" :key="starter.slotId">
                                    <td>{{ starter.role }}</td>
                                    <td>
                                        <button type="button" class="player-link" @click="$emit('player-click', starter.player)">{{ starter.player.name }}</button>
                                        <span v-if="!starter.exactMatch" class="out-of-position">Out of position</span>
                                    </td>
                                    <td class="num">{{ starter.ability }}</td>
                                    <td class="num">{{ percent(starter.player.condition) }}</td>
                                    <td class="num">{{ percent(starter.player.sharpness) }}</td>
                                    <td class="num today">{{ Math.round(starter.rating) }}</td>
                                </tr>
                            </tbody>
                        </table>
                    </div>

                    <template v-if="bench.length">
                        <h3 class="sheet-heading">Substitutes</h3>
                        <div class="chips">
                            <q-chip v-for="{ player } in bench" :key="player.uid" clickable dense outline @click="$emit('player-click', player)">
                                {{ player.name }} · {{ player.position }}
                            </q-chip>
                        </div>
                    </template>

                    <template v-if="squad.unavailable.length">
                        <h3 class="sheet-heading">Not available ({{ squad.unavailable.length }})</h3>
                        <ul class="unavailable">
                            <li v-for="{ player, reason } in squad.unavailable" :key="player.uid">
                                <button type="button" class="player-link" @click="$emit('player-click', player)">{{ player.name }}</button>
                                <span class="unavailable__reason">{{ reason }}</span>
                            </li>
                        </ul>
                    </template>
                </SectionCard>
            </div>
        </template>
    </div>
</template>

<script>
import { computed, ref } from 'vue'
import {
  isFullTeam,
  MIN_CONDITION,
  matchdaySquad,
  rankFormations,
  substitutes,
} from '../utils/matchday'
import EmptyState from './layout/EmptyState.vue'
import SectionCard from './layout/SectionCard.vue'
import PitchDisplay from './PitchDisplay.vue'

const FORMATIONS_SHOWN = 5

export default {
  name: 'MatchdayPanel',
  components: { EmptyState, PitchDisplay, SectionCard },
  props: {
    players: { type: Array, required: true },
    currencySymbol: { type: String, default: '£' },
    datasetId: { type: String, default: null },
  },
  emits: ['player-click'],
  setup(props, { emit }) {
    const squad = computed(() => matchdaySquad(props.players))
    const options = computed(() => rankFormations(squad.value.available).slice(0, FORMATIONS_SHOWN))
    const selectedKey = ref(null)
    const selected = computed(
      () => options.value.find(({ key }) => key === selectedKey.value) ?? options.value[0]
    )
    const teamSheet = computed(() => [...selected.value.starters].reverse()) // goalkeeper first
    const bench = computed(() => substitutes(squad.value.available, selected.value.starters))
    const pitchPlayers = computed(() =>
      Object.fromEntries(
        selected.value.starters.map(({ slotId, player, rating, exactMatch }) => [
          slotId,
          { ...player, Overall: Math.round(rating), exactPositionMatch: exactMatch },
        ])
      )
    )
    const basis = computed(() =>
      props.players.some((player) => player.condition > 0)
        ? `Picked by ability in the position, lowered for poor condition and match sharpness. Injured and suspended players, and anyone under ${MIN_CONDITION}% condition, are left out.`
        : 'This import has no condition or sharpness, so players are picked by ability alone, leaving out anyone injured or suspended. Import the save again to include them.'
    )
    const percent = (value) => (value > 0 ? `${value}%` : '–')
    // The pitch holds copies rated for today; the dialog needs the player's own record.
    const openFromPitch = (copy) => {
      const starter = selected.value.starters.find(({ player }) => player.uid === copy.uid)
      if (starter) emit('player-click', starter.player)
    }

    return {
      basis,
      bench,
      isFullTeam,
      openFromPitch,
      options,
      percent,
      pitchPlayers,
      selected,
      selectedKey,
      squad,
      teamSheet,
    }
  },
}
</script>

<style lang="scss" scoped>
.matchday {
    margin-top: var(--section-gap);
}

.matchday-note {
    margin: 0 0 1rem;
    max-width: 75ch;
    color: var(--text-secondary);
}

.formation-options {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(200px, 100%), 1fr));
    gap: 0.75rem;
}

.formation-option {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    padding: 0.75rem 1rem;
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-primary);
    font: inherit;
    text-align: left;
    cursor: pointer;

    &:hover,
    &--selected {
        border-color: var(--q-primary);
    }

    &--selected {
        box-shadow: inset 0 0 0 1px var(--q-primary);
    }

    &__name {
        font-weight: 600;
    }

    &__rating {
        font-size: 0.85rem;
        color: var(--text-secondary);
    }
}

.matchday-columns {
    display: grid;
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
    align-items: start;
    gap: var(--section-gap);
    margin-top: var(--section-gap);

    @media (max-width: 1200px) {
        grid-template-columns: minmax(0, 1fr);
    }
}

.team-sheet-scroll {
    overflow-x: auto;
}

.team-sheet {
    width: 100%;
    border-collapse: collapse;

    th {
        font-size: 0.8rem;
        font-weight: 500;
        color: var(--text-secondary);
    }

    th,
    td {
        padding: 0.4rem 0.5rem;
        border-bottom: 1px solid var(--surface-border);
        text-align: left;

        @media (max-width: 600px) {
            padding: 0.4rem 0.2rem;
        }
    }

    td:first-child {
        white-space: nowrap;
    }

    .num {
        text-align: right;
        font-variant-numeric: tabular-nums;
    }

    .today {
        font-weight: 700;
    }
}

.player-link {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-weight: 600;
    text-align: left;
    cursor: pointer;

    &:hover {
        text-decoration: underline;
    }
}

.out-of-position {
    display: block;
    font-size: 0.8rem;
    color: var(--text-secondary);
}

.sheet-heading {
    margin: 1.25rem 0 0.4rem;
    font-size: 1rem;
    font-weight: 600;
    line-height: 1.4;
}

.chips {
    display: flex;
    flex-wrap: wrap;
}

.unavailable {
    margin: 0;
    padding: 0;
    list-style: none;

    li {
        display: flex;
        justify-content: space-between;
        gap: 1rem;
        padding: 0.25rem 0;
    }

    &__reason {
        color: var(--text-secondary);
        text-align: right;
    }
}
</style>
