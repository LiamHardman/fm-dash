<template>
    <q-dialog
        :model-value="show"
        persistent
        maximized
        transition-show="slide-up"
        transition-hide="slide-down"
        @update:model-value="$emit('close')"
    >
        <q-card class="upgrade-finder">
            <DialogHeader icon="manage_search" :title="`Upgrade Finder (Values in ${currencySymbol})`" />

            <q-card-section>
                <div class="row q-col-gutter-md q-mb-md">
                    <div class="col-12 col-lg-8">
                        <TeamDatasetCard
                            :custom="finder.hasTeamDataset"
                            :uploading="finder.isUploadingTeam"
                            @upload="finder.uploadTeamDataset"
                            @clear="finder.clearTeamDataset"
                        />
                    </div>
                </div>

                <div class="row q-col-gutter-x-md q-col-gutter-y-sm q-mb-md">
                    <div class="col-12 col-lg-4">
                        <q-select
                            :model-value="finder.teamName"
                            :options="finder.teamOptions"
                            label="Team Name"
                            v-bind="selectStyle"
                            use-input
                            hide-selected
                            fill-input
                            input-debounce="300"
                            clearable
                            :rules="[(name) => !!name || 'Team name is required']"
                            @filter="filterTeams"
                            @update:model-value="finder.selectTeam"
                        />
                    </div>
                    <div class="col-12 col-md-6 col-lg-4">
                        <q-select
                            v-model="lineup.selectedFormationKey"
                            :options="lineup.formationOptions"
                            label="Formation"
                            v-bind="selectStyle"
                            emit-value
                            map-options
                            clearable
                            :disable="!finder.teamName"
                        />
                    </div>
                    <div class="col-12 col-md-6 col-lg-4">
                        <FilterSlider
                            v-model="finder.improvement"
                            :label="`Upgrade By: ${finder.improvement}`"
                            :min="-10"
                            :max="10"
                        />
                    </div>
                </div>

                <div class="row q-col-gutter-md">
                    <div class="col-12 col-lg-6">
                        <SearchFilters :finder="finder" :currency-symbol="currencySymbol" />
                        <UpgradeCards
                            v-if="finder.upgrades.length > 0"
                            class="q-mt-md"
                            :finder="finder"
                            :currency-symbol="currencySymbol"
                            :dataset-id="datasetId"
                            @select="showDetails"
                        />
                        <q-banner
                            v-else-if="finder.hasSearched && !finder.isSearching"
                            rounded
                            class="q-mt-md"
                            :class="$q.dark.isActive ? 'bg-blue-grey-8 text-blue-grey-2' : 'bg-info text-white'"
                        >
                            <template #avatar>
                                <q-icon name="info" />
                            </template>
                            No upgrades found matching all criteria. Try adjusting filters.
                        </q-banner>
                    </div>

                    <div class="col-12 col-lg-6">
                        <TeamFormation
                            :team-name="finder.teamName"
                            :lineup="lineup"
                            @select-slot="finder.selectSlot"
                        />
                    </div>
                </div>

                <SectionCard
                    v-if="finder.upgrades.length > 0"
                    title="Detailed Player Comparison"
                    icon="table_chart"
                    class="q-mt-lg"
                >
                    <PlayerDataTable
                        :players="finder.upgrades"
                        :loading="finder.isSearching"
                        :currency-symbol="currencySymbol"
                        :dataset-id="datasetId"
                        @player-selected="showDetails"
                    />
                </SectionCard>
            </q-card-section>

            <q-inner-loading :showing="finder.isSearching">
                <q-spinner-gears size="50px" color="primary" />
            </q-inner-loading>
        </q-card>
    </q-dialog>

    <PlayerDetailDialog
        :player="detailedPlayer"
        :show="isShowingDetails"
        :currency-symbol="currencySymbol"
        :dataset-id="datasetId"
        @close="isShowingDetails = false"
    />
</template>

<script setup>
import { reactive, ref } from 'vue'
import { useSelectStyle } from '../composables/useSelectStyle'
import { useUpgradeFinder } from '../composables/useUpgradeFinder'
import { LazyPlayerDetailDialog as PlayerDetailDialog } from '../utils/lazyDialog'
import DialogHeader from './layout/DialogHeader.vue'
import SectionCard from './layout/SectionCard.vue'
import PlayerDataTable from './PlayerDataTable.vue'
import FilterSlider from './upgrade-finder/FilterSlider.vue'
import SearchFilters from './upgrade-finder/SearchFilters.vue'
import TeamDatasetCard from './upgrade-finder/TeamDatasetCard.vue'
import TeamFormation from './upgrade-finder/TeamFormation.vue'
import UpgradeCards from './upgrade-finder/UpgradeCards.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
  players: { type: Array, required: true },
  currencySymbol: { type: String, default: '$' },
  datasetId: { type: String, default: null },
})
defineEmits(['close'])

const finder = reactive(useUpgradeFinder(props))
const lineup = reactive(finder.lineup)
const selectStyle = useSelectStyle()

const filterTeams = (text, update) =>
  update(() => {
    finder.teamSearch = text
  })

const detailedPlayer = ref(null)
const isShowingDetails = ref(false)

function showDetails({ uid }) {
  // The market's own player: here their Overall is the rating in the role searched for.
  detailedPlayer.value =
    props.players.find((player) => player.uid === uid) ||
    finder.upgrades.find((player) => player.uid === uid)
  isShowingDetails.value = true
}
</script>

<style lang="scss" scoped>
.upgrade-finder {
    background: var(--surface-card);
}
</style>
