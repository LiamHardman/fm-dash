<template>
    <EmptyState
        v-if="!teamName"
        icon="groups"
        title="Select a Team"
        description="Choose a team to view their formation and find potential upgrades for each position."
    />
    <div v-else>
        <q-card flat bordered class="team q-mb-md">
            <TeamLogo :team-name="teamName" :size="32" />
            <div>
                <h3 class="team__name">{{ teamName }}</h3>
                <div v-if="lineup.averageOverall">
                    <span class="team__rating">{{ lineup.averageOverall }}</span>
                    Average Overall
                </div>
            </div>
            <q-banner
                v-if="lineup.calculationMessage"
                dense
                rounded
                class="team__message"
                :class="lineup.calculationMessageClass"
            >
                {{ lineup.calculationMessage }}
            </q-banner>
        </q-card>

        <SectionCard v-if="lineup.selectedFormationKey" title="Formation View" icon="stadium">
            <p>Click on any position to find upgrades</p>
            <PitchDisplay
                :formation="lineup.currentFormationLayout"
                :players="lineup.starters"
                disable-player-clicks
                @position-click="$emit('select-slot', $event)"
            />
        </SectionCard>
        <EmptyState
            v-else-if="lineup.players.length > 0"
            icon="grid_view"
            title="Select a Formation"
            description="Choose a formation to see the team layout and identify positions for upgrades."
        />
    </div>
</template>

<script setup>
import EmptyState from '../layout/EmptyState.vue'
import SectionCard from '../layout/SectionCard.vue'
import PitchDisplay from '../PitchDisplay.vue'
import TeamLogo from '../TeamLogo.vue'

defineProps({
  teamName: { type: String, default: null },
  // The reactive state of useLineup.
  lineup: { type: Object, required: true },
})
defineEmits(['select-slot'])
</script>

<style lang="scss" scoped>
.team {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 1rem;
    padding: 1rem;
    font-size: 0.875rem;
    color: var(--text-secondary);

    &__name {
        margin: 0 0 0.25rem;
        font-size: 1.5rem;
        font-weight: 600;
        line-height: 1.3;
        color: var(--text-primary);
    }

    &__rating {
        margin-right: 0.25rem;
        font-size: 1.25rem;
        font-weight: 600;
        color: var(--accent);
    }

    &__message {
        margin-left: auto;
    }
}
</style>
