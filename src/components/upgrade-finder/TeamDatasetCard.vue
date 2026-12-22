<template>
    <SectionCard title="Datasets" icon="storage">
        <div class="row q-col-gutter-sm">
            <div class="col-12 col-md-6 dataset">
                <q-icon name="search" size="sm" color="primary" />
                <span class="dataset__label">Transfer Market</span>
                <q-chip size="sm" color="positive" text-color="white" icon="check" class="dataset__action">
                    Main Dataset
                </q-chip>
            </div>

            <div class="col-12 col-md-6 dataset">
                <q-icon name="group" size="sm" color="primary" />
                <span class="dataset__label">Team Data</span>
                <q-chip
                    v-if="custom"
                    size="sm"
                    color="positive"
                    text-color="white"
                    icon="check"
                    class="dataset__action"
                    removable
                    @remove="$emit('clear')"
                >
                    Custom Team Data
                </q-chip>
                <template v-else>
                    <q-btn
                        icon="cloud_upload"
                        label="Upload"
                        color="primary"
                        size="sm"
                        outline
                        dense
                        no-caps
                        class="dataset__action"
                        :loading="uploading"
                        @click="fileInput.click()"
                    />
                    <input
                        ref="fileInput"
                        type="file"
                        accept=".html,.htm,.csv"
                        hidden
                        @change="onFileChosen"
                    />
                </template>
            </div>
        </div>
    </SectionCard>
</template>

<script setup>
import { ref } from 'vue'
import SectionCard from '../layout/SectionCard.vue'

defineProps({
  custom: { type: Boolean, required: true },
  uploading: { type: Boolean, required: true },
})
const emit = defineEmits(['upload', 'clear'])

const fileInput = ref(null)

function onFileChosen({ target }) {
  const [file] = target.files
  if (file) emit('upload', file)
  // So that choosing the same file again is a change too.
  target.value = ''
}
</script>

<style lang="scss" scoped>
.dataset {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.75rem;

    &__label {
        font-size: 0.875rem;
        font-weight: 500;
        color: var(--text-primary);
    }

    &__action {
        margin-left: auto;
    }
}
</style>
