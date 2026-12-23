<template>
    <div>
        <ComparisonLegend :player="player" :opponent="opponent" :currency="currency">
            <span v-if="roleName"><i class="key-mark" :style="{ background: keyColour }" />Solid: matters as {{ roleName }}</span>
            <span v-if="hasTypicalRange"><i class="typical-mark" />Typical range of {{ details.against }}</span>
            <span v-else-if="details.standingError" role="alert">
                Could not load the typical range.
                <button type="button" class="detail-link" @click="details.loadStanding()">Try again</button>
            </span>
            <span v-if="opponent"><b class="better-mark">17</b> {{ surnameOf(opponent) }} is better</span>
        </ComparisonLegend>
        <div class="attribute-columns">
            <section v-for="column in columns" :key="column.name">
                <h3 class="detail-heading">{{ column.name }}</h3>
                <AttributeRow
                    v-for="key in column.keys"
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
                />
                <p v-if="column.keys.length === 0" class="detail-note">
                    No {{ column.name.toLowerCase() }} attributes in this import.
                </p>
                <HiddenAttributes
                    v-if="column.name === 'Physical' && showHidden"
                    class="attribute-columns__hidden"
                    name="Hidden"
                    :player="player"
                    :opponent="opponent"
                />
            </section>
            <RolesList
                :model-value="details.role"
                :roles="details.roles"
                :opponent="opponent"
                @update:model-value="details.selectRole"
            />
        </div>
    </div>
</template>

<script setup>
import { computed } from 'vue'
import { useUiStore } from '../../stores/uiStore'
import {
  ATTRIBUTE_DESCRIPTIONS,
  ATTRIBUTE_NAMES,
  GOALKEEPING_ATTRIBUTES,
  getAttributeText,
  MENTAL_ATTRIBUTES,
  PHYSICAL_ATTRIBUTES,
  TECHNICAL_ATTRIBUTES,
} from '../../utils/attributeInfo'
import { getRatingColour } from '../../utils/colourSets'
import { hasHiddenAttributes } from '../../utils/hiddenAttributes'
import { surnameOf } from '../../utils/playerFacts'
import { parseRole } from '../../utils/playerRoles'
import AttributeRow from './AttributeRow.vue'
import ComparisonLegend from './ComparisonLegend.vue'
import HiddenAttributes from './HiddenAttributes.vue'
import RolesList from './RolesList.vue'

const props = defineProps({
  // What usePlayerDetails gives.
  details: { type: Object, required: true },
  currency: { type: String, required: true },
})

const uiStore = useUiStore()
const player = computed(() => props.details.player)
const opponent = computed(() => props.details.opponent)
const roleName = computed(() => parseRole(props.details.role).name)
const keyColour = getRatingColour(16, 20)

const showHidden = computed(
  () => uiStore.showHiddenAttributes && hasHiddenAttributes([player.value])
)

const columns = computed(() =>
  [
    props.details.isGoalkeeper
      ? { name: 'Goalkeeping', keys: GOALKEEPING_ATTRIBUTES }
      : { name: 'Technical', keys: TECHNICAL_ATTRIBUTES },
    { name: 'Mental', keys: MENTAL_ATTRIBUTES },
    { name: 'Physical', keys: PHYSICAL_ATTRIBUTES },
  ].map(({ name, keys }) => ({
    name,
    keys: isLoading.value ? keys : keys.filter((key) => player.value.attributes[key] !== undefined),
  }))
)
// Lists of some pages carry no attributes at all.
const isLoading = computed(
  () =>
    props.details.isLoading &&
    [...MENTAL_ATTRIBUTES, ...PHYSICAL_ATTRIBUTES].every(
      (key) => player.value.attributes[key] === undefined
    )
)

const hasTypicalRange = computed(() =>
  PHYSICAL_ATTRIBUTES.some((key) => props.details.attributeStanding(key))
)

// An attribute that is not scouted at all has "-" and no number.
function numberOf({ attributes, numericAttributes }, key) {
  if (attributes[key] === '-') return null
  const value = Number(numericAttributes?.[key] ?? attributes[key])
  return value > 0 ? value : null
}
</script>

<style lang="scss" scoped>
.key-mark {
    width: 20px;
    height: 14px;
    border-radius: 4px;
    vertical-align: -3px;
}

.typical-mark {
    width: 24px;
    height: 8px;
    border-radius: 3px;
    background: var(--track);
    vertical-align: 0;
}

.better-mark {
    color: var(--versus);
    text-decoration: underline 2px;
    text-underline-offset: 3px;
}

.attribute-columns {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr)) 236px;
    gap: 0 30px;

    &__hidden {
        margin-top: 14px;
    }

    @media (max-width: 1180px) {
        grid-template-columns: repeat(2, minmax(0, 1fr));
        gap: 14px 22px;
    }

    @media (max-width: 600px) {
        grid-template-columns: minmax(0, 1fr);
    }
}
</style>
