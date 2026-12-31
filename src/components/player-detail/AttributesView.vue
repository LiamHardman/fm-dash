<template>
    <div class="attribute-columns" :class="{ 'attribute-columns--wide': wide, 'attribute-columns--bars': bars }">
        <component
            :is="column.name === 'Physical' ? 'div' : 'section'"
            v-for="column in columns"
            :key="column.name"
            :class="{ 'attribute-columns__last': column.name === 'Physical' }"
        >
            <section v-for="group in column.groups" :key="group.name" class="attribute-columns__group">
                <h3 class="detail-heading">{{ group.name }}</h3>
                <AttributeRow
                    v-for="key in group.keys"
                    :key="key"
                    :name="ATTRIBUTE_NAMES[key]"
                    :description="ATTRIBUTE_DESCRIPTIONS[key]"
                    :text="getAttributeText(player, key, uiStore.showAttributeMasks)"
                    :value="numberOf(player, key)"
                    :standing="details.attributeStanding(key)"
                    :against="details.against"
                    :is-key="details.isKeyAttribute(key)"
                    :role-name="roleName"
                    :weight="details.roleWeight(key)"
                    :versus="opponent"
                    :versus-value="opponent && numberOf(opponent, key)"
                    :loading="isLoading"
                    :bars="bars"
                />
                <p v-if="group.keys.length === 0" class="detail-note">
                    No {{ group.name.toLowerCase() }} attributes in this import.
                </p>
            </section>
            <RolesList
                v-if="column.name === 'Physical'"
                :model-value="details.role"
                :roles="details.roles"
                :opponent="opponent"
                v-bind="details.hasPhaseRoles ? { title: 'In possession', phaseInTitle: true, shown: PHASE_ROLES_SHOWN } : {}"
                @update:model-value="details.selectRole"
            />
            <!-- They count towards neither the overall rating nor the best role. -->
            <RolesList
                v-if="column.name === 'Physical' && details.hasPhaseRoles && details.outOfPossessionRoles.length > 0"
                :model-value="details.role"
                :roles="details.outOfPossessionRoles"
                :opponent="opponent"
                title="Out of possession"
                phase-in-title
                :hint="false"
                :shown="PHASE_ROLES_SHOWN"
                @update:model-value="details.selectRole"
            />
        </component>
        <div v-if="$slots.default || hasTraits" class="attribute-columns__below">
            <PlayerTraits v-if="hasTraits" :details="details" class="attribute-columns__traits" />
            <slot />
        </div>
    </div>
</template>

<script setup>
import { computed } from 'vue'
import { useUiStore } from '../../stores/uiStore'
import {
  ATTRIBUTE_DESCRIPTIONS,
  ATTRIBUTE_NAMES,
  attributeColumns,
  getAttributeText,
  MENTAL_ATTRIBUTES,
  PHYSICAL_ATTRIBUTES,
} from '../../utils/attributeInfo'
import { parseRole } from '../../utils/playerRoles'
import AttributeRow from './AttributeRow.vue'
import PlayerTraits from './PlayerTraits.vue'
import RolesList from './RolesList.vue'

const props = defineProps({
  // What usePlayerDetails gives.
  details: { type: Object, required: true },
  // Show each value on a scale, with the typical range.
  bars: { type: Boolean, required: true },
  // Three columns, with the slot below the first two.
  wide: { type: Boolean, required: true },
})

// Of each phase, so that both lists fit.
const PHASE_ROLES_SHOWN = 6

const uiStore = useUiStore()
const player = computed(() => props.details.player)
const opponent = computed(() => props.details.opponent)
const hasTraits = computed(() => [player.value, opponent.value].some((p) => p?.traits?.length > 0))
const roleName = computed(() => parseRole(props.details.role).name)

const columns = computed(() =>
  attributeColumns(props.details.isGoalkeeper).map(({ name, groups }) => ({
    name,
    groups: groups
      .map((group) => ({
        name: group.name,
        keys: isLoading.value ? group.keys : group.keys.filter(isListed),
      }))
      // Only the first group of a column says that it has nothing.
      .filter(({ keys }, i) => i === 0 || keys.length > 0),
  }))
)
// By the player of now, so that an earlier year has the same rows.
const isListed = (key) =>
  (props.details.playerNow.attributes?.[key] ?? player.value.attributes[key]) !== undefined
// Lists of some pages carry no attributes at all.
const isLoading = computed(
  () =>
    props.details.isLoading &&
    [...MENTAL_ATTRIBUTES, ...PHYSICAL_ATTRIBUTES].every(
      (key) => player.value.attributes[key] === undefined
    )
)

// An attribute that is not scouted at all has "-" and no number.
function numberOf({ attributes, numericAttributes }, key) {
  if (attributes[key] === '-') return null
  const value = Number(numericAttributes?.[key] ?? attributes[key])
  return value > 0 ? value : null
}
</script>

<style lang="scss" scoped>
.attribute-columns {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(300px, 100%), 1fr));
    align-content: start;
    gap: 16px 28px;

    &__group + &__group {
        margin-top: 14px;
    }

    // Physical and the roles are cells of their own.
    &__last {
        display: contents;
    }

    &__below {
        grid-column: 1 / -1;
    }

    &__traits:not(:last-child) {
        margin-bottom: 14px;
    }

    &--wide {
        grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) minmax(0, 1.25fr);
        grid-template-rows: auto 1fr;
    }

    // The bars need the width more than the names of the roles do.
    &--wide#{&}--bars {
        grid-template-columns: repeat(3, minmax(0, 1fr));
    }

    &--wide &__last {
        display: grid;
        grid-row: 1 / 3;
        grid-column: 3;
        align-content: start;
        gap: 14px;
    }

    &--wide &__below {
        grid-column: 1 / 3;
    }
}
</style>
