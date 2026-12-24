<template>
  <div>
    <input
      v-if="options.length > 8"
      v-model="search"
      class="filter-field"
      type="search"
      :placeholder="`Find ${label.toLowerCase()}`"
      :aria-label="`Find ${label.toLowerCase()}`"
    />
    <div class="option-list" role="group" :aria-label="label">
      <label v-for="option in listed" :key="option" class="option">
        <input
          type="checkbox"
          :checked="modelValue.includes(option)"
          @change="toggle(option)"
        />
        <span>{{ option }}</span>
      </label>
      <div v-if="!listed.length" class="option-note">No matches</div>
      <div v-else-if="matches.length > listed.length" class="option-note">
        {{ (matches.length - listed.length).toLocaleString() }} more: type to narrow the list
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'

// A save can have thousands of clubs.
const MAX_LISTED = 100

const props = defineProps({
  modelValue: { type: Array, required: true },
  options: { type: Array, required: true },
  label: { type: String, required: true },
})
const emit = defineEmits(['update:modelValue'])

const search = ref('')
// What was selected when the menu opened leads the list, and stays put while it is open.
const leading = [...props.modelValue]
const ordered = computed(() => [
  ...leading,
  ...props.options.filter((option) => !leading.includes(option)),
])
const matches = computed(() => {
  const needle = search.value.trim().toLowerCase()
  return needle ? ordered.value.filter((o) => o.toLowerCase().includes(needle)) : ordered.value
})
const listed = computed(() => matches.value.slice(0, MAX_LISTED))

const toggle = (option) =>
  emit(
    'update:modelValue',
    props.modelValue.includes(option)
      ? props.modelValue.filter((selected) => selected !== option)
      : [...props.modelValue, option]
  )
</script>

<style scoped>
.option-list {
  max-height: 260px;
  margin-top: 8px;
  overflow-y: auto;
}

.option {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 32px;
  padding: 2px 6px;
  border-radius: 6px;
  font-size: 0.85rem;
  cursor: pointer;
}

.option:hover {
  background: var(--accent-soft);
}

.option input {
  flex: none;
  width: 16px;
  height: 16px;
  accent-color: var(--accent);
}

.option-note {
  padding: 8px 6px;
  color: var(--text-secondary);
  font-size: 0.8rem;
}
</style>
