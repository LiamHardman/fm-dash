<template>
    <div class="star-rating" role="img" :title="description" :aria-label="description">
        <span v-for="(fill, i) in fills" :key="i" class="star">
            <q-icon
                :name="base === 'empty' ? 'star_border' : 'star'"
                size="16px"
                :class="`star-${base}`"
            />
            <q-icon
                v-if="fill"
                name="star"
                size="16px"
                class="star-fill"
                :class="[`star-${tier}`, { 'star-fill--half': fill === 0.5 }]"
            />
        </span>
        <span v-if="showLabel && label" class="star-label">{{ label }}</span>
    </div>
</template>

<script>
import { computed, defineComponent } from 'vue'

export default defineComponent({
  name: 'StarRating',
  props: {
    // Out of 5, in halves. With tiered, out of 10: up to 5 are silver, and the rest are gold
    // stars that replace the silver ones. 0 is not rated.
    stars: { type: Number, required: true },
    tiered: { type: Boolean, default: false },
    label: { type: String, default: '' },
    showLabel: { type: Boolean, default: true },
  },
  setup(props) {
    const isSecondTier = computed(() => props.tiered && props.stars > 5)
    const tier = computed(() => (props.tiered && !isSecondTier.value ? 'silver' : 'gold'))
    // What shows where the tier's stars run out.
    const base = computed(() => (isSecondTier.value ? 'silver' : 'empty'))
    const count = computed(() => (isSecondTier.value ? props.stars - 5 : props.stars))
    const fills = computed(() =>
      Array.from({ length: 5 }, (_, i) => {
        const left = count.value - i
        if (left >= 1) return 1
        return left >= 0.5 ? 0.5 : 0
      })
    )
    const description = computed(() => {
      if (!props.tiered) return `${props.stars} / 5`
      if (!props.stars) return 'Not rated'
      return `${count.value} / 5 ${tier.value} stars`
    })
    return { base, description, fills, tier }
  },
})
</script>

<style scoped>
.star-rating {
    display: flex;
    align-items: center;
    gap: 1px;
}
.star {
    position: relative;
    display: inline-flex;
}
.star-fill {
    position: absolute;
    inset: 0;
}
.star-fill--half {
    clip-path: inset(0 50% 0 0);
}
.star-gold {
    color: #f5a623;
}
.star-silver {
    color: #9ba8b7;
}
.star-empty {
    color: var(--text-muted);
}
.star-label {
    margin-left: 6px;
    font-size: 11px;
    color: var(--text-secondary);
    white-space: nowrap;
}
</style>
