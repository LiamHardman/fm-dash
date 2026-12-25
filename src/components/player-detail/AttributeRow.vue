<template>
    <div class="attribute" :class="{ 'attribute--key': isKey, 'attribute--versus': versus, 'attribute--bars': bars }" :data-attribute="name">
        <span class="attribute__name">{{ shortName }}</span>
        <q-skeleton v-if="loading" type="text" width="28px" />
        <RatingChip v-else class="attribute__value" :class="{ 'attribute__value--range': isRange }" :text="text" :value="value" :solid="isKey" />
        <RangeTrack v-if="bars" v-bind="scale" />
        <span v-if="versus" class="attribute__versus" :class="{ 'attribute__versus--better': versusValue > value }">
            {{ versusValue ?? '–' }}
        </span>
        <InfoTooltip :title="`${name} ${text}`" :text="hints" :scale="standing && scale" />
    </div>
</template>

<script setup>
import { computed } from 'vue'
import InfoTooltip from './InfoTooltip.vue'
import RangeTrack from './RangeTrack.vue'
import RatingChip from './RatingChip.vue'

const props = defineProps({
  name: { type: String, required: true },
  description: { type: String, required: true },
  // What to show: the value, or the range of one that is not fully scouted.
  text: { type: [String, Number], default: '–' },
  value: { type: Number, default: null },
  // { low, high, percentile } among the players compared with, who are `against`. An earlier
  // year has no percentile.
  standing: { type: Object, default: null },
  against: { type: String, default: '' },
  isKey: { type: Boolean, default: false },
  roleName: { type: String, default: '' },
  weight: { type: Number, default: 0 },
  // The player compared with, and their value.
  versus: { type: Object, default: null },
  versusValue: { type: Number, default: null },
  loading: { type: Boolean, default: false },
  // Where the value is on a scale, with the typical range. Without it, the tooltip shows that.
  bars: { type: Boolean, default: false },
})

const TENDENCY = ' (Tendency)'
const SHORT_NAMES = { 'Free Kick Taking': 'Free Kicks' }
const isTendency = computed(() => props.name.endsWith(TENDENCY))
const shortName = computed(() => SHORT_NAMES[props.name] ?? props.name.replace(TENDENCY, ''))
const isRange = computed(() => String(props.text).length > 2)

const scale = computed(() => ({
  min: 1,
  max: 20,
  low: props.standing?.low,
  high: props.standing?.high,
  pad: 0.4,
  value: props.value || null,
  versusValue: props.versusValue || null,
}))

const hints = computed(() => {
  const { standing, against, versus, versusValue, roleName, weight } = props
  const lines = [props.description]
  if (standing && standing.percentile !== null && !isTendency.value && props.value)
    lines.push(`Better than ${Math.min(99, standing.percentile)}% of ${against}`)
  if (standing) lines.push(`Typical range ${standing.low} to ${standing.high}`)
  if (versus) lines.push(`${versus.name}: ${versusValue ?? 'unknown'}`)
  if (roleName) lines.push(`Importance as ${roleName}: ${weight} of 100`)
  return lines
})
</script>

<style lang="scss" scoped>
.attribute {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 32px;
    align-items: center;
    gap: 9px;
    height: var(--row);
    border-radius: 6px;

    &--versus {
        grid-template-columns: minmax(0, 1fr) 32px 22px;
    }

    &--bars {
        grid-template-columns: 124px 32px minmax(0, 1fr);
    }

    &--bars#{&}--versus {
        grid-template-columns: 124px 32px minmax(0, 1fr) 22px;
    }

    &:hover {
        background: var(--accent-soft);
    }

    &__name {
        overflow: hidden;
        color: var(--text-secondary);
        text-overflow: ellipsis;
        white-space: nowrap;

        .attribute--key & {
            color: var(--text-primary);
            font-weight: 650;
        }
    }

    &__value--range {
        font-size: 0.6875rem;
        letter-spacing: -0.03em;
    }

    &__versus {
        color: var(--versus);
        font-weight: 650;
        text-align: right;

        &--better {
            text-decoration: underline 2px;
            text-underline-offset: 3px;
        }
    }
}
</style>
