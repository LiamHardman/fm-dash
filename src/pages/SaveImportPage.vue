<template>
    <q-page class="save-import-page">
        <div class="page-container">
            <PageHeader
                title="FM27 Save Import"
                subtitle="Read players straight from a Football Manager 27 .fm save. The save is parsed in your browser and never uploaded; only the decoded player table is sent, exactly like a CSV export."
                icon="save"
            >
                <template #actions>
                    <q-chip dense color="warning" text-color="dark" icon="warning" label="Experimental" />
                </template>
            </PageHeader>

            <SectionCard title="Choose a save" icon="upload_file">
                <div class="upload-row">
                    <q-file
                        v-model="saveFile"
                        label="Choose an FM27 .fm save"
                        accept=".fm"
                        filled
                        class="save-file-input"
                        :disable="saveImport.running"
                    >
                        <template #prepend>
                            <q-icon name="attach_file" />
                        </template>
                    </q-file>
                    <q-btn
                        color="primary"
                        label="Import save"
                        icon="cloud_upload"
                        :disable="!saveFile || saveImport.running"
                        :loading="saveImport.running"
                        @click="importSave"
                    />
                </div>

                <div v-if="saveImport.running" class="progress-block" role="status">
                    <div class="progress-label">{{ saveImport.stageLabel }}</div>
                    <q-linear-progress
                        :value="saveImport.stageProgress ?? 0"
                        :indeterminate="saveImport.stageProgress === null"
                        color="primary"
                        rounded
                    />
                    <p class="progress-note">
                        Your squad opens as soon as it has been read; the rest of the save keeps importing in the background.
                    </p>
                </div>

                <q-banner v-if="saveImport.status === 'error'" class="bg-negative text-white q-mt-md" rounded>
                    {{ saveImport.error }}
                </q-banner>

                <ul class="caveats">
                    <li>Attributes are exact for every player in the database: no scouting fog.</li>
                    <li>Personality and media handling are derived from the hidden personality attributes; current-season statistics come from the save. Advanced statistics FM didn't record for a player are left blank rather than zero.</li>
                    <li>Division is derived from each club's league matches; clubs that haven't played a league match recently have no division.</li>
                    <li>The managed club is detected from the save and set for the new dataset; you can change it on the My Team page.</li>
                    <li>When you manage a men's or women's team, players of the other gender are left out.</li>
                    <li>Saves from other FM27 builds may decode partially.</li>
                </ul>

                <p class="alt-import">
                    Prefer an exported player list?
                    <router-link to="/upload">Use HTML / CSV Import</router-link>
                </p>
            </SectionCard>
        </div>
    </q-page>
</template>

<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
// biome-ignore lint/correctness/noUnusedImports: used in template
import PageHeader from '../components/layout/PageHeader.vue'
// biome-ignore lint/correctness/noUnusedImports: used in template
import SectionCard from '../components/layout/SectionCard.vue'
import { useSaveImportStore } from '../stores/saveImportStore'

const router = useRouter()
const saveImport = useSaveImportStore()
const saveFile = ref(null)

// The import belongs to the store, not this page: it carries on after the page has been left
// for My Team (see saveImportStore.js).
// biome-ignore lint/correctness/noUnusedVariables: used in template
function importSave() {
  if (saveFile.value) saveImport.start(saveFile.value, router)
}
</script>

<style lang="scss" scoped>
.page-container {
    max-width: 900px;
    margin: 0 auto;
    padding: var(--page-gutter);
}

.upload-row {
    display: flex;
    gap: 1rem;
    align-items: center;
    flex-wrap: wrap;

    .save-file-input {
        flex: 1;
        min-width: 240px;
    }
}

.progress-block {
    margin-top: 1rem;
    display: grid;
    gap: 0.5rem;
}

.progress-label,
.progress-note {
    color: var(--text-secondary);
    font-size: 0.9rem;
}

.progress-note {
    margin: 0;
}

.alt-import {
    color: var(--text-secondary);
    font-size: 0.9rem;
    margin: 1rem 0 0;

    a {
        color: var(--accent);
    }
}

.caveats {
    color: var(--text-secondary);
    font-size: 0.9rem;
    margin: 1rem 0 0;
    padding-left: 1.25rem;
}

@media (max-width: 768px) {
    .page-container {
        padding: var(--page-gutter-sm);
    }
}
</style>
