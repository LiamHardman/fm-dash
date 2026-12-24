<template>
    <q-card flat bordered class="profile">
        <div class="profile__top">
            <div v-if="uiStore.showFaces">
                <img
                    v-if="!isFaceMissing"
                    :src="faceUrl"
                    :alt="`${player.name} face`"
                    width="80"
                    height="80"
                    class="profile__face"
                    @error="isFaceMissing = true"
                />
                <q-avatar
                    v-else
                    size="80px"
                    icon="person"
                    font-size="32px"
                    :color="$q.dark.isActive ? 'grey-7' : 'grey-4'"
                    :text-color="$q.dark.isActive ? 'grey-4' : 'grey-7'"
                    class="profile__face"
                />
            </div>

            <div class="column items-center q-gutter-y-sm">
                <img
                    v-if="flagUrl && !isFlagMissing"
                    :src="flagUrl"
                    :alt="player.nationality"
                    :title="player.nationality"
                    width="48"
                    height="32"
                    class="profile__flag"
                    @error="isFlagMissing = true"
                />
                <q-icon v-else name="flag" size="2.5em" color="grey-6" />
                <TeamLogo v-if="club" :key="logoVersion" :team-name="club" :size="32" />
            </div>

            <div class="profile__identity">
                <div class="row items-center no-wrap">
                    <h2 class="profile__name" :title="player.name">{{ player.name }}</h2>
                    <q-btn flat dense round size="sm" icon="content_copy" aria-label="Copy player name" @click="copyName">
                        <InfoTooltip text="Copy player name" />
                    </q-btn>
                    <q-icon v-if="player.attributeMasked" name="warning" color="warning" size="sm">
                        <InfoTooltip
                            title="⚠️ Scouting Required"
                            text="Some of this player's attributes are masked. Scout this player before attempting to sign them to see their full attributes."
                        />
                    </q-icon>
                </div>
                <div class="profile__badges">
                    <q-badge v-if="playstyle" outline color="grey" :label="playstyle.playstyle">
                        <InfoTooltip :text="playstyle.significance" />
                    </q-badge>
                    <q-badge outline color="primary" :label="`${player.age || '-'} years`" />
                    <q-badge outline color="secondary" :label="player.nationality || 'Unknown'" />
                    <q-badge v-if="club" outline color="teal" :label="club" />
                    <q-badge v-if="player.personality" outline color="purple" :label="player.personality" />
                    <q-badge v-if="player.media_handling" outline color="orange" :label="player.media_handling" />
                    <q-badge v-if="abilityBadge" outline color="blue-grey" :label="abilityBadge.label">
                        <InfoTooltip :text="abilityBadge.tooltip" />
                    </q-badge>
                </div>
                <div class="profile__badges">
                    <q-badge
                        v-for="position in getPlayablePositions(player)"
                        :key="position"
                        outline
                        color="indigo-6"
                        :label="position"
                    />
                </div>
            </div>

            <dl class="profile__money">
                <dt>Transfer Value</dt>
                <dd class="profile__value">
                    {{ formatCurrency(player.transferValueAmount, currencySymbol, player.transfer_value) }}
                </dd>
                <dt>Weekly Salary</dt>
                <dd class="profile__wage">{{ formatCurrency(player.wageAmount, currencySymbol, player.wage) }}</dd>
            </dl>
        </div>

        <div class="profile__stats">
            <div
                v-for="(description, stat) in isGoalkeeper ? GOALKEEPER_CARD_STATS : OUTFIELD_CARD_STATS"
                :key="stat"
                class="profile__stat"
                :class="getUnifiedRatingClass(player[stat.toLowerCase()], 100)"
                :data-stat="stat"
            >
                <div class="profile__stat-name">{{ stat }}</div>
                <div class="profile__stat-value">{{ player[stat.toLowerCase()] ?? '-' }}</div>
                <InfoTooltip :title="stat" :text="description" />
            </div>
        </div>
    </q-card>
</template>

<script setup>
import { useQuasar } from 'quasar'
import { computed, ref } from 'vue'
import { useUiStore } from '../../stores/uiStore'
import { GOALKEEPER_CARD_STATS, OUTFIELD_CARD_STATS } from '../../utils/attributeInfo'
import { saveAbilityBadgeFor } from '../../utils/caSource'
import { getUnifiedRatingClass } from '../../utils/colourSets'
import { getPlayablePositions } from '../../utils/comparisonGroups'
import { copyText } from '../../utils/copyText'
import { formatCurrency } from '../../utils/currencyUtils'
import { getFlagUrl } from '../../utils/flagUrl'
import { getBestPlaystyle } from '../../utils/playstyle'
import TeamLogo from '../TeamLogo.vue'
import InfoTooltip from './InfoTooltip.vue'

// Give this component the player's UID as its key: it remembers which images are missing.
const props = defineProps({
  player: { type: Object, required: true },
  club: { type: String, default: '' },
  isGoalkeeper: { type: Boolean, required: true },
  currencySymbol: { type: String, required: true },
  // Changes when the club has another logo.
  logoVersion: { type: Number, default: 0 },
})

const $q = useQuasar()
const uiStore = useUiStore()

const isFaceMissing = ref(false)
const isFlagMissing = ref(false)
const faceUrl = computed(() => {
  const { uid, UID, nationality_fifa_code: nationality } = props.player
  return `/api/faces?${new URLSearchParams({ uid: uid ?? UID, nationality: nationality || '' })}`
})
const flagUrl = computed(() => getFlagUrl(props.player.nationalityIso))

const playstyle = computed(() => getBestPlaystyle(props.player))
// CA and PA from the save, as far as the settings show them.
const abilityBadge = computed(() => saveAbilityBadgeFor(props.player, uiStore))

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
.profile {
    padding: 24px;
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-2);
    background: var(--surface-card);

    &__top {
        display: flex;
        align-items: center;
        gap: 16px;

        @media (max-width: 768px) {
            flex-wrap: wrap;
        }
    }

    &__face {
        display: block;
        border: 3px solid var(--accent-soft-strong);
        border-radius: 50%;
        object-fit: cover;
        box-shadow: var(--shadow-2);
    }

    &__flag {
        border: 1px solid var(--surface-border-strong);
        border-radius: 4px;
        object-fit: cover;
        box-shadow: var(--shadow-1);
    }

    &__identity {
        flex: 1;
        min-width: 0;
    }

    &__name {
        margin: 0;
        overflow: hidden;
        font-size: 1.5rem;
        font-weight: 400;
        line-height: 2rem;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__badges {
        display: flex;
        flex-wrap: wrap;
        gap: 8px;
        margin-top: 8px;

        .q-badge {
            padding: 4px 8px;
            font-size: 0.75rem;
        }
    }

    &__money {
        align-self: flex-start;
        margin: 0;
        padding: 16px;
        background: rgba(34, 197, 94, 0.08);
        border: 1px solid rgba(34, 197, 94, 0.2);
        border-radius: 12px;

        dt {
            font-size: 0.7rem;
            font-weight: 600;
            letter-spacing: 0.5px;
            text-transform: uppercase;
            color: var(--text-secondary);
        }

        dd {
            margin: 0;
            font-size: 1.1rem;
            font-weight: 700;
            white-space: nowrap;

            &:not(:last-child) {
                margin-bottom: 8px;
            }
        }
    }

    &__value {
        color: #059669;

        .body--dark & {
            color: #34d399;
        }
    }

    &__wage {
        color: #2563eb;

        .body--dark & {
            color: #60a5fa;
        }
    }

    &__stats {
        display: grid;
        grid-template-columns: repeat(6, minmax(0, 1fr));
        gap: 8px;
        margin-top: 20px;

        @media (max-width: 480px) {
            grid-template-columns: repeat(3, minmax(0, 1fr));
        }
    }

    &__stat {
        padding: 12px 8px;
        border-radius: 8px;
        text-align: center;
    }

    &__stat-name {
        font-size: 0.75rem;
        font-weight: 600;
        letter-spacing: 0.5px;
    }

    &__stat-value {
        font-size: 1.3rem;
        font-weight: 700;
        line-height: 1.3;
    }
}
</style>
