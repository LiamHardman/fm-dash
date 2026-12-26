<template>
    <section>
        <h3 class="detail-heading">
            {{ title }}
            <small v-if="hint && roles.length > 1">Pick one to highlight what it needs</small>
        </h3>
        <p v-if="roles.length === 0" class="detail-note">No role ratings.</p>
        <!-- By place, so that another order changes the texts and moves nothing. -->
        <button
            v-for="({ roleName, score, position, name, duty }, index) in shownRoles"
            :key="index"
            type="button"
            class="role"
            :class="{ 'role--versus': opponent }"
            :data-role="roleName"
            :aria-pressed="roleName === modelValue"
            @click="$emit('update:modelValue', roleName)"
        >
            <span class="role__name" :title="name">
                <small v-if="hasSeveralPositions" class="role__position">{{ position }}</small>{{ name }}
                <small v-if="!phaseInTitle">{{ duty.toLowerCase() }}</small>
            </span>
            <b>{{ score }}</b>
            <span v-if="opponent" class="role__versus">{{ roleScore(opponent, roleName) ?? '–' }}</span>
        </button>
        <button v-if="roles.length > shown" type="button" class="role__more detail-button" @click="showAll = !showAll">
            {{ showAll ? `Show the best ${shown}` : `Show all ${roles.length}` }}
        </button>
    </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import { parseRole, roleScore } from '../../utils/playerRoles'

const props = defineProps({
  // The selected role.
  modelValue: { type: String, required: true },
  // [{ roleName, score }], best first
  roles: { type: Array, required: true },
  opponent: { type: Object, default: null },
  title: { type: String, default: 'Roles' },
  // The title says which phase the roles are for, so the rows leave it out.
  phaseInTitle: { type: Boolean, default: false },
  hint: { type: Boolean, default: true },
  // How many to show at first.
  shown: { type: Number, default: 9 },
})
defineEmits(['update:modelValue'])

const showAll = ref(false)
const parsed = computed(() => props.roles.map((role) => ({ ...role, ...parseRole(role.roleName) })))
// The selected role takes the last place when it is not among the best, so that the list is as
// long whichever is selected.
const shownRoles = computed(() => {
  if (showAll.value) return parsed.value
  const best = parsed.value.slice(0, props.shown)
  const selected = parsed.value.slice(props.shown).find((r) => r.roleName === props.modelValue)
  return selected ? [...best.slice(0, -1), selected] : best
})
const hasSeveralPositions = computed(
  () => new Set(parsed.value.map(({ position }) => position)).size > 1
)
</script>

<style lang="scss" scoped>
.detail-heading {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;

    small {
        color: var(--text-secondary);
        font-size: 0.6875rem;
        font-weight: 400;
    }
}

.role {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(20px, auto);
    align-items: center;
    gap: 8px;
    width: 100%;
    min-height: var(--row);
    padding: 3px 8px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: inherit;
    font: inherit;
    font-size: 0.8438rem;
    line-height: 1.2;
    text-align: left;
    cursor: pointer;

    &--versus {
        grid-template-columns: minmax(0, 1fr) minmax(20px, auto) 22px;
    }

    &:hover {
        background: var(--accent-soft);
    }

    &:focus-visible {
        outline: 2px solid var(--accent);
        outline-offset: -2px;
    }

    small {
        color: var(--text-secondary);
        font-size: 0.75rem;
    }

    b,
    &__versus {
        text-align: right;
    }

    &__versus {
        color: var(--versus);
        font-weight: 600;
    }

    &[aria-pressed='true'] {
        background: var(--accent);
        color: var(--on-accent);

        small,
        .role__versus {
            color: inherit;
        }
    }

    // On one line, so that the rows are as high in whichever order the roles come.
    &__name {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__position {
        margin-right: 5px;
    }

    &__more {
        width: 100%;
        margin-top: 4px;
        padding: 3px 12px;
        font-size: 0.8125rem;
    }
}
</style>
