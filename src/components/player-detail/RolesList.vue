<template>
    <section>
        <h3 class="detail-heading">Roles</h3>
        <p v-if="roles.length === 0" class="detail-note">No role ratings.</p>
        <button
            v-for="{ roleName, score, position, name, duty } in shownRoles"
            :key="roleName"
            type="button"
            class="role"
            :class="{ 'role--versus': opponent }"
            :data-role="roleName"
            :aria-pressed="roleName === modelValue"
            @click="$emit('update:modelValue', roleName)"
        >
            <span>
                <small v-if="hasSeveralPositions">{{ position }} </small>{{ name }}
                <small>{{ duty.toLowerCase() }}</small>
            </span>
            <b>{{ score }}</b>
            <span v-if="opponent" class="role__versus">{{ roleScore(opponent, roleName) ?? '–' }}</span>
        </button>
        <button v-if="roles.length > SHOWN" type="button" class="role__more detail-button" @click="showAll = !showAll">
            {{ showAll ? `Show the best ${SHOWN}` : `Show all ${roles.length}` }}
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
})
defineEmits(['update:modelValue'])

const SHOWN = 14
const showAll = ref(false)
const parsed = computed(() => props.roles.map((role) => ({ ...role, ...parseRole(role.roleName) })))
const shownRoles = computed(() =>
  parsed.value.filter(
    ({ roleName }, index) => showAll.value || index < SHOWN || roleName === props.modelValue
  )
)
const hasSeveralPositions = computed(
  () => new Set(parsed.value.map(({ position }) => position)).size > 1
)
</script>

<style lang="scss" scoped>
.role {
    display: grid;
    grid-template-columns: 1fr minmax(20px, auto);
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 6px 8px;
    border: 0;
    border-radius: 6px;
    background: none;
    color: inherit;
    font: inherit;
    line-height: 1.2;
    text-align: left;
    cursor: pointer;

    &--versus {
        grid-template-columns: 1fr minmax(20px, auto) 22px;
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
        font-size: 0.78rem;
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

    &__more {
        width: 100%;
        margin-top: 6px;
    }
}
</style>
