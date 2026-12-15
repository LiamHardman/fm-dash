<template>
    <div
        v-if="visible"
        class="save-import-status"
        role="status"
        aria-live="polite"
    >
        <q-icon name="sync" class="save-import-status__icon" />
        <span class="save-import-status__text">
            Importing the rest of your save · {{ saveImport.stageLabel }}
        </span>
        <q-linear-progress
            class="save-import-status__bar"
            :value="saveImport.stageProgress ?? 0"
            :indeterminate="saveImport.stageProgress === null"
            color="primary"
            rounded
        />
    </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useSaveImportStore } from '../stores/saveImportStore'

const saveImport = useSaveImportStore()
const route = useRoute()

// The Save Import page shows its own progress; elsewhere this bar follows the user.
// biome-ignore lint/correctness/noUnusedVariables: used in template
const visible = computed(() => saveImport.running && route.name !== 'save-import')
</script>

<style lang="scss" scoped>
.save-import-status {
    position: sticky;
    top: 0;
    z-index: 10;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 16px;
    background: var(--q-dark-page, #1d1d1d);
    color: #fff;
    font-size: 0.875rem;
}

.save-import-status__icon {
    animation: save-import-spin 1.5s linear infinite;
}

.save-import-status__text {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}

.save-import-status__bar {
    flex: 1;
    min-width: 80px;
}

@keyframes save-import-spin {
    to {
        transform: rotate(360deg);
    }
}

@media (prefers-reduced-motion: reduce) {
    .save-import-status__icon {
        animation: none;
    }
}
</style>
