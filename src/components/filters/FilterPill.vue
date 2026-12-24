<template>
  <q-btn
    no-caps
    unelevated
    class="filter-pill"
    :class="{ 'filter-pill--on': summary }"
    :icon-right="open ? 'expand_less' : 'expand_more'"
    :aria-label="summary ? `${label}: ${summary}` : label"
  >
    <span class="filter-pill__text">{{ summary ? `${label}: ${summary}` : label }}</span>
    <q-menu v-model="open" class="filter-menu" :offset="[0, 6]" max-height="70vh">
      <div class="filter-menu__body" :style="{ width: `${width}px` }">
        <slot :close="() => (open = false)" />
      </div>
    </q-menu>
  </q-btn>
</template>

<script setup>
import { ref } from 'vue'

defineProps({
  label: { type: String, required: true },
  // What the filter is set to; empty while it is off.
  summary: { type: String, default: '' },
  width: { type: Number, default: 280 },
})
const open = ref(false)
</script>

<style lang="scss">
// Not scoped: the menu is rendered outside this component, and the bar has a pill of its own.
.filter-pill.q-btn {
  max-width: 280px;
  min-height: 36px;
  padding: 0 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--surface-border-strong);
  background: var(--surface-card);
  color: var(--text-primary);
  font-size: 0.85rem;
  font-weight: 500;
  white-space: nowrap;

  .q-btn__content {
    flex-wrap: nowrap;
  }

  .q-icon {
    font-size: 1.15rem;
  }

  .on-left {
    margin-right: 6px;
  }

  .on-right {
    margin-left: 4px;
  }
}

.filter-pill.filter-pill--on {
  border-color: var(--accent);
  background: var(--accent-soft-strong);
  color: var(--accent);
}

.filter-pill__text {
  overflow: hidden;
  text-overflow: ellipsis;
}

.filter-menu.q-menu {
  border: 1px solid var(--surface-border-strong);
  border-radius: var(--radius-md);
  background: var(--surface-card);
  box-shadow: var(--shadow-3);
  color: var(--text-primary);
}

.filter-menu__body {
  max-width: 100%;
  padding: 14px;
}

.filter-field {
  width: 100%;
  min-width: 0;
  height: 34px;
  padding: 0 10px;
  border: 1px solid var(--surface-border-strong);
  border-radius: var(--radius-sm);
  background: var(--surface-raised);
  color: var(--text-primary);
  font: inherit;
  font-size: 0.85rem;

  &::placeholder {
    color: var(--text-secondary);
    opacity: 1;
  }

  &:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 0;
  }
}

.filter-choice {
  min-height: 32px;
  padding: 0 11px;
  border: 1px solid var(--surface-border-strong);
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-primary);
  font: inherit;
  font-size: 0.85rem;
  cursor: pointer;

  &:hover {
    background: var(--accent-soft);
  }

  &:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }

  &[aria-pressed='true'] {
    border-color: var(--accent);
    background: var(--accent-soft-strong);
    color: var(--accent);
    font-weight: 600;
  }
}
</style>
