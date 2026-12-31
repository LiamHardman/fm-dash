<template>
    <header class="player-bar">
        <slot name="card" />
        <div class="player-bar__identity">
            <h2 class="player-bar__name">
                {{ player.name }}
                <q-btn flat dense round size="sm" icon="content_copy" aria-label="Copy player name" @click="copyName">
                    <InfoTooltip text="Copy player name" />
                </q-btn>
                <q-icon v-if="player.attributeMasked" name="warning" color="warning" size="sm" class="scouting-warning">
                    <InfoTooltip
                        title="Not fully scouted"
                        text="Some attributes are hidden or shown as a range. Scout this player to see them all."
                    />
                </q-icon>
            </h2>
            <p class="player-bar__line">
                <!-- One on loan now was at their own club or another one then. -->
                <TeamLogo
                    v-if="club"
                    :key="`${club} ${logoVersion}`"
                    :team-name="club"
                    :size="24"
                    :class="{ 'as-of-now': isEarlier && player.parentClub }"
                />
                <span :class="{ 'as-of-now': isEarlier && player.parentClub }">
                    <b :class="{ 'player-bar__own': club && club === managedClub }">{{ club || 'No club' }}</b><span
                        :class="{ 'as-of-now': isEarlier && !player.parentClub }"
                    >{{ division }}</span>
                </span>
                <img
                    v-if="flagUrl && flagUrl !== missingFlag"
                    :src="flagUrl"
                    :alt="`Flag of ${player.nationality}`"
                    width="27"
                    height="18"
                    class="player-bar__flag"
                    @error="missingFlag = flagUrl"
                />
                <b>{{ player.nationality || 'Unknown nationality' }}</b>
            </p>
            <ul class="player-bar__badges" aria-label="About the player">
                <li
                    v-for="badge in badges"
                    :key="badge.name"
                    class="badge"
                    :class="[`badge--${badge.kind}`, { 'as-of-now': isEarlier && badge.ofNow }]"
                    :data-room="badge.room?.join('\n')"
                >
                    {{ badge.label }}
                    <InfoTooltip v-if="badge.hint" :text="badge.hint" />
                </li>
            </ul>
        </div>

        <dl class="player-bar__facts">
            <div
                v-for="fact in facts"
                :key="fact.name"
                :class="{ 'as-of-now': isEarlier && fact.ofNow }"
                :title="isEarlier && fact.ofNow ? OF_NOW : fact.hint"
            >
                <dt>{{ fact.name }}</dt>
                <dd>{{ fact.value }}</dd>
            </div>
        </dl>

        <div class="player-bar__actions">
            <slot name="actions" />
        </div>
    </header>
</template>

<script setup>
import { useQuasar } from 'quasar'
import { computed, ref } from 'vue'
import { useUiStore } from '../../stores/uiStore'
import { saveAbilityBadgeFor } from '../../utils/caSource'
import { getPlayablePositions } from '../../utils/comparisonGroups'
import { copyText } from '../../utils/copyText'
import { isEstimateText } from '../../utils/currencyUtils'
import { getFlagUrl } from '../../utils/flagUrl'
import { INTEREST_HINT, interestText } from '../../utils/interest'
import { monthText, valueText, wageText } from '../../utils/playerFacts'
import { getBestPlaystyle, getPlaystyleNames } from '../../utils/playstyle'
import TeamLogo from '../TeamLogo.vue'
import InfoTooltip from './InfoTooltip.vue'

const props = defineProps({
  player: { type: Object, required: true },
  club: { type: String, default: '' },
  // The club that the user manages.
  managedClub: { type: String, default: '' },
  currency: { type: String, required: true },
  // Changes when the club has another logo.
  logoVersion: { type: Number, required: true },
  // The ages in the years that the player can be shown in. Badges then have room for any year.
  ages: { type: Array, default: () => [] },
  // An earlier year is on show.
  isEarlier: { type: Boolean, default: false },
})

const $q = useQuasar()
const uiStore = useUiStore()

const missingFlag = ref(null)
const flagUrl = computed(() => getFlagUrl(props.player.nationalityIso))
const division = computed(() => {
  const { division: name } = props.player
  return name && name !== '-' ? `, ${name}` : ''
})

const OF_NOW = 'As of now: the save has none from then'
const percentText = (value, name) => (value > 0 ? `${name} ${value}%` : '')
const hasYears = computed(() => props.ages.length > 0)
// Each has a kind, which is its colour. Those that the save only has of today are `ofNow`, and
// `room` is all that a badge has to be wide enough for.
const badges = computed(() => {
  const { player } = props
  const playstyle = getBestPlaystyle(player)
  // CA and PA from the save, as far as the settings show them.
  const ability = saveAbilityBadgeFor(player, uiStore)
  const joined = monthText(player.clubJoinDate)
  const loanEnd = monthText(player.loanEnd)
  const [left, right] = [player.attributes?.['Left Foot'], player.attributes?.['Right Foot']]
  const all = [
    ...getPlayablePositions(player).map((label) => ({ kind: 'position', label })),
    {
      kind: 'age',
      label: player.age && `${player.age} years`,
      room: hasYears.value && props.ages.map((age) => `${age} years`),
    },
    {
      kind: 'playstyle',
      label: playstyle?.playstyle,
      hint: playstyle?.significance,
      room: hasYears.value && getPlaystyleNames(player),
    },
    { kind: 'personality', label: player.personality, hint: 'Personality', ofNow: true },
    { kind: 'media', label: player.media_handling, hint: 'Media handling', ofNow: true },
    {
      kind: 'ability',
      label: ability?.label,
      hint: ability?.tooltip,
      room: hasYears.value &&
        ability && [
          saveAbilityBadgeFor({ ...player, saveCa: 100, caIsEstimate: true }, uiStore).label,
        ],
      ofNow: !player.caIsEstimate,
    },
    {
      kind: 'loan',
      ofNow: true,
      label: player.parentClub && `On loan from ${player.parentClub}`,
      hint: loanEnd && `Until ${loanEnd}`,
    },
    {
      kind: 'plain',
      label: left && right && `Feet ${left} / ${right}`,
      hint: 'Left and right foot, out of 20',
      ofNow: true,
    },
    {
      kind: 'plain',
      label: player.secondNationalities?.length && `Also ${player.secondNationalities.join(', ')}`,
      hint: 'Other nationalities',
    },
    { kind: 'plain', label: joined && `Joined ${joined}` },
    { kind: 'plain', label: percentText(player.condition, 'Condition'), ofNow: true },
    { kind: 'plain', label: percentText(player.sharpness, 'Sharpness'), ofNow: true },
  ]
  return all
    .filter(({ label }) => label)
    .map((badge, index) => ({
      ...badge,
      name: `${badge.kind} ${index}`,
      room: badge.room || undefined,
      hint: props.isEarlier && badge.ofNow ? [badge.hint, OF_NOW].filter(Boolean) : badge.hint,
    }))
})

const facts = computed(() => {
  const { player, currency } = props
  return [
    { name: 'Overall', value: player.overall ?? player.Overall ?? '–' },
    { name: 'Value', value: valueText(player, currency), ofNow: true },
    {
      name: isEstimateText(player.wage) ? 'Expected wage' : 'Weekly wage',
      value: wageText(player, currency),
      ofNow: true,
    },
    player.contractEnd && { name: 'Contract', value: monthText(player.contractEnd), ofNow: true },
    player.interest && {
      name: 'Interest',
      value: interestText(player.interest),
      hint: INTEREST_HINT,
      ofNow: true,
    },
  ].filter(Boolean)
})

async function copyName() {
  const { name } = props.player
  await copyText(name)
  $q.notify({
    type: 'positive',
    message: `Copied "${name}" to clipboard`,
    position: 'top',
    timeout: 2000,
    icon: 'content_copy',
  })
}
</script>

<style lang="scss" scoped>
.player-bar {
    position: relative;
    display: flex;
    flex-shrink: 0;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 28px;
    padding: 12px 20px;
    border-bottom: 1px solid var(--surface-border);
    background: var(--surface-raised);

    p,
    dl,
    dd {
        margin: 0;
    }

    dt {
        color: var(--text-secondary);
        font-size: 0.75rem;
    }

    &__identity {
        flex: 1 1 300px;
        min-width: 0;
    }

    &__name {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 6px;
        margin: 0;
        overflow-wrap: anywhere;
        font-size: 1.44rem;
        font-weight: 700;
        line-height: 1.2;
        letter-spacing: normal;
    }

    &__line {
        display: flex;
        align-items: center;
        flex-wrap: wrap;
        gap: 4px 8px;
        margin-top: 4px !important;
        color: var(--text-secondary);

        b {
            color: var(--text-primary);
            font-weight: 600;
        }
    }

    b.player-bar__own {
        color: var(--versus);
    }

    &__flag {
        display: block;
        margin-left: 10px;
        border-radius: 3px;
        object-fit: cover;
        box-shadow: 0 0 0 1px var(--surface-border-strong);
    }

    &__badges {
        display: flex;
        flex-wrap: wrap;
        gap: 5px;
        margin: 7px 0 0;
        padding: 0;
        list-style: none;
    }

    &__facts {
        display: flex;
        gap: 20px;

        dd {
            font-size: 1.125rem;
            font-weight: 650;
            white-space: nowrap;
        }
    }

    &__actions {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        justify-content: flex-end;
        gap: 6px;
        max-width: 300px;
        margin-left: auto;
    }

    @media (max-width: 1279px) {
        gap: 10px 20px;

        &__facts {
            flex: 1 1 100%;
            order: 5;
            flex-wrap: wrap;
            gap: 4px 20px;

            div {
                display: flex;
                align-items: baseline;
                gap: 6px;
            }

            dd {
                font-size: 1rem;
            }
        }
    }

    @media (max-width: 600px) {
        padding: 10px 14px;
        gap: 10px 14px;

        &__identity {
            flex: 1 1 200px;
            padding-right: 36px;
        }

        &__name {
            font-size: 1.2rem;
        }

        &__facts {
            justify-content: space-between;
            gap: 4px 10px;

            div {
                display: block;
            }

            dd {
                font-size: 0.9375rem;
            }
        }

        &__actions {
            flex: 1 1 100%;
            justify-content: flex-start;
            max-width: none;
            order: 6;
        }
    }
}

.badge {
    --hue: var(--text-secondary);

    display: inline-grid;
    justify-items: center;
    padding: 2px 8px;
    border: 1px solid color-mix(in srgb, var(--hue) 65%, transparent);
    border-radius: 5px;
    background: color-mix(in srgb, var(--hue) 10%, transparent);
    color: var(--hue);
    font-size: 0.75rem;
    font-weight: 550;
    line-height: 1.35;
    white-space: nowrap;

    // As wide as its text can get in any year, one text on each line.
    &[data-room]::after {
        content: attr(data-room);
        height: 0;
        overflow: hidden;
        visibility: hidden;
        white-space: pre;
    }

    &--position { --hue: #3f51b5; }
    &--age { --hue: #1565c0; }
    &--playstyle { --hue: #00695c; }
    &--personality { --hue: #7b1fa2; }
    &--media { --hue: #a84300; }
    &--ability { --hue: #8a5a00; }
    &--loan { --hue: #b3261e; }

    .body--dark & {
        &--position { --hue: #a5b4fc; }
        &--age { --hue: #7cc0ff; }
        &--playstyle { --hue: #5eead4; }
        &--personality { --hue: #d8a4f5; }
        &--media { --hue: #fdba74; }
        &--ability { --hue: #fcd34d; }
        &--loan { --hue: #fca5a5; }
    }
}
</style>
