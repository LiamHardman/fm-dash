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
                <span class="player-bar__picture">
                    <TeamLogo v-if="club" :key="`${club} ${logoVersion}`" :team-name="club" :size="28" />
                </span>
                <span>
                    <b :class="{ 'player-bar__own': club && club === managedClub }">{{ club || 'No club' }}</b>{{ division }}
                </span>
            </p>
            <p class="player-bar__line">
                <span class="player-bar__picture">
                    <img
                        v-if="flagUrl && flagUrl !== missingFlag"
                        :src="flagUrl"
                        :alt="`Flag of ${player.nationality}`"
                        width="30"
                        height="20"
                        class="player-bar__flag"
                        @error="missingFlag = flagUrl"
                    />
                </span>
                <span><b>{{ player.nationality || 'Unknown nationality' }}</b>{{ aboutText }}</span>
            </p>
        </div>

        <dl v-if="player.personality || player.media_handling" class="player-bar__character">
            <div>
                <dt>Personality</dt>
                <dd>{{ player.personality || '–' }}</dd>
            </div>
            <div>
                <dt>With the media</dt>
                <dd>{{ player.media_handling || '–' }}</dd>
            </div>
        </dl>

        <dl class="player-bar__facts">
            <div v-for="fact in facts" :key="fact.name">
                <dt>{{ fact.name }}</dt>
                <dd>
                    {{ fact.value }}
                    <InfoTooltip v-if="fact.hint" :text="fact.hint" />
                </dd>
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
import { copyText } from '../../utils/copyText'
import { getFlagUrl } from '../../utils/flagUrl'
import { monthText, valueText, wageText } from '../../utils/playerFacts'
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
})

const $q = useQuasar()
const uiStore = useUiStore()

const missingFlag = ref(null)
const flagUrl = computed(() => getFlagUrl(props.player.nationalityIso))
const division = computed(() => {
  const { division: name } = props.player
  return name && name !== '-' ? `, ${name}` : ''
})
const aboutText = computed(() =>
  [props.player.age, props.player.position]
    .filter(Boolean)
    .map((text) => `, ${text}`)
    .join('')
)

const facts = computed(() => {
  const { player, currency } = props
  // CA and PA from the save, as far as the settings show them.
  const ability = saveAbilityBadgeFor(player, uiStore)
  return [
    { name: 'Overall', value: player.overall ?? player.Overall ?? '–' },
    ability && {
      name: 'Ability',
      // "170 / 180" when both are shown, or "CA 170".
      value: ability.label.replace(/^CA (.+) PA /, '$1 '),
      hint: ability.tooltip,
    },
    { name: 'Value', value: valueText(player, currency) },
    { name: 'Weekly wage', value: wageText(player, currency) },
    player.contractEnd && { name: 'Contract', value: monthText(player.contractEnd) },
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
        gap: 9px;
        margin-top: 5px !important;
        color: var(--text-secondary);

        b {
            color: var(--text-primary);
            font-weight: 600;
        }
    }

    b.player-bar__own {
        color: var(--versus);
    }

    &__picture {
        display: grid;
        flex: 0 0 30px;
        place-items: center;

        &:empty {
            display: none;
        }
    }

    &__flag {
        display: block;
        border-radius: 3px;
        object-fit: cover;
        box-shadow: 0 0 0 1px var(--surface-border-strong);
    }

    &__character {
        display: grid;
        gap: 6px;
        max-width: 230px;
        padding-left: 24px;
        border-left: 1px solid var(--surface-border-strong);

        dd {
            font-weight: 650;
            line-height: 1.25;
        }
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
        gap: 6px;
        margin-left: auto;
    }

    @media (max-width: 1280px) {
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

        &__character {
            flex: 1 1 100%;
            grid-template-columns: 1fr 1fr;
            max-width: none;
            padding: 8px 0 0;
            border-top: 1px solid var(--surface-border-strong);
            border-left: 0;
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
            order: 6;
        }
    }
}
</style>
