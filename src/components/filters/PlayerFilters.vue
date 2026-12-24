<template>
    <q-card class="filter-card">
        <q-card-section class="q-pa-sm">
            <!-- First Row: Basic Filters -->
            <div class="row q-col-gutter-sm q-mb-sm">
                <div class="col-12 col-sm-6 col-md-3">
                    <q-input
                        v-model="filters.name"
                        label="Player Name"
                        dense
                        filled
                        clearable
                        @update:model-value="debouncedApplyFilters"
                        :disable="isLoading"
                    />
                </div>
                <div v-show="showAdvancedFilters" class="col-12 col-sm-6 col-md-3">
                    <q-select
                        v-model="filters.club"
                        :options="clubOptions"
                        label="Club"
                        dense
                        filled
                        clearable
                        use-input
                        hide-selected
                        fill-input
                        input-debounce="300"
                        @filter="filterClubOptions"
                        @update:model-value="applyFilters"
                        behavior="menu"
                        :disable="isLoading"
                    >
                        <template v-slot:no-option>
                            <q-item
                                ><q-item-section class="text-grey"
                                    >No results</q-item-section
                                ></q-item
                            >
                        </template>
                    </q-select>
                </div>
                <div v-show="showAdvancedFilters" class="col-12 col-sm-6 col-md-3">
                    <q-select
                        v-model="filters.nationality"
                        :options="nationalityOptions"
                        label="Nationality"
                        dense
                        filled
                        multiple
                        use-chips
                        clearable
                        use-input
                        hide-selected
                        fill-input
                        input-debounce="300"
                        @filter="filterNationalityOptions"
                        @update:model-value="applyFilters"
                        behavior="menu"
                        :disable="isLoading"
                    >
                        <template v-slot:no-option>
                            <q-item
                                ><q-item-section class="text-grey"
                                    >No results</q-item-section
                                ></q-item
                            >
                        </template>
                    </q-select>
                </div>
                <div v-show="showAdvancedFilters" class="col-12 col-sm-6 col-md-3">
                    <q-select
                        v-model="filters.division"
                        :options="divisionOptions"
                        label="Division"
                        dense
                        filled
                        multiple
                        use-chips
                        clearable
                        use-input
                        hide-selected
                        fill-input
                        input-debounce="300"
                        @filter="filterDivisionOptions"
                        @update:model-value="applyFilters"
                        behavior="menu"
                        :disable="isLoading"
                    >
                        <template v-slot:no-option>
                            <q-item
                                ><q-item-section class="text-grey"
                                    >No results</q-item-section
                                ></q-item
                            >
                        </template>
                    </q-select>
                </div>
                <div class="col-12 col-sm-6 col-md-3">
                    <q-select
                        v-model="filters.position"
                        :options="positionOptions"
                        label="Position"
                        dense
                        filled
                        multiple
                        use-chips
                        clearable
                        emit-value
                        map-options
                        @update:model-value="onPositionChange"
                        behavior="menu"
                        :disable="isLoading"
                    />
                </div>
                <div class="col-12 col-sm-6 col-md-3">
                    <q-select
                        v-model="filters.role"
                        :options="roleFilterOptions"
                        label="Role"
                        dense
                        filled
                        clearable
                        emit-value
                        map-options
                        @update:model-value="applyFilters"
                        :disable="
                            isLoading ||
                            !filters.position ||
                            filters.position.length === 0 ||
                            roleFilterOptions.length === 0 ||
                            (roleFilterOptions.length === 1 &&
                                roleFilterOptions[0].value === null)
                        "
                        behavior="menu"
                    >
                        <template v-slot:no-option>
                            <q-item>
                                <q-item-section class="text-grey">
                                    {{
                                        filters.position && filters.position.length > 0
                                            ? "No specific roles for selected positions"
                                            : "Select position first"
                                    }}
                                </q-item-section>
                            </q-item>
                        </template>
                    </q-select>
                </div>

                <div v-show="showAdvancedFilters" class="col-12 col-sm-6 col-md-3">
                    <q-select
                        v-model="filters.mediaHandling"
                        :options="mediaHandlingOptions"
                        label="Media Handling"
                        dense
                        filled
                        multiple
                        use-chips
                        clearable
                        emit-value
                        map-options
                        @update:model-value="applyFilters"
                        behavior="menu"
                        :disable="isLoading"
                    />
                </div>
                <div v-show="showAdvancedFilters" class="col-12 col-sm-6 col-md-3">
                    <q-select
                        v-model="filters.personality"
                        :options="personalityOptions"
                        label="Personality"
                        dense
                        filled
                        multiple
                        use-chips
                        clearable
                        emit-value
                        map-options
                        @update:model-value="applyFilters"
                        behavior="menu"
                        :disable="isLoading"
                    />
                </div>
                <div class="col-12 col-sm-6 col-md-3 toggle-filters">
                    <q-toggle
                        v-model="filters.freeAgentsOnly"
                        label="Free agents"
                        dense
                        :disable="isLoading"
                        @update:model-value="applyFilters"
                    />
                    <!-- FM info flags (save imports, FM27 CSV-mod exports with an Inf column) -->
                    <q-toggle
                        v-if="infAvailable"
                        v-model="filters.hideInjured"
                        label="Hide injured"
                        dense
                        :disable="isLoading"
                        @update:model-value="applyFilters"
                    />
                    <q-toggle
                        v-if="infAvailable"
                        v-model="filters.loanListedOnly"
                        label="Listed for loan"
                        dense
                        :disable="isLoading"
                        @update:model-value="applyFilters"
                    />
                </div>
            </div>

            <!-- Third Row: Range Sliders -->
            <div class="row q-col-gutter-sm items-center">
                <div class="col-12 col-md-3">
                    <div class="text-caption slider-label">
                        Age Range: {{ filters.ageRange.min }} -
                        {{
                            filters.ageRange.max === ageSliderMax
                                ? ageSliderMax + "+"
                                : filters.ageRange.max
                        }}
                    </div>
                    <q-range
                        v-model="filters.ageRange"
                        :min="ageSliderMin"
                        :max="ageSliderMax"
                        :step="1"
                        label
                        :left-label-value="filters.ageRange.min + ' yrs'"
                        :right-label-value="
                            filters.ageRange.max +
                            (filters.ageRange.max === ageSliderMax ? '+' : '') +
                            ' yrs'
                        "
                        @update:model-value="debouncedApplyFilters"
                        color="primary"
                        class="q-px-sm"
                        :disable="isLoading"
                    />
                </div>

                <div class="col-12 col-md-3">
                    <div class="row no-wrap q-gutter-x-sm">
                        <q-input
                            v-model="transferValueMinMillions"
                            label="Min Value (M)"
                            type="number"
                            outlined
                            dense
                            class="col"
                            @update:model-value="onTransferValueMinChange"
                        >
                            <template v-slot:prepend>
                                <span class="text-body2">{{ currencySymbol }}</span>
                            </template>
                        </q-input>
                        <q-input
                            v-model="transferValueMaxMillions"
                            label="Max Value (M)"
                            type="number"
                            outlined
                            dense
                            class="col"
                            @update:model-value="onTransferValueMaxChange"
                        >
                            <template v-slot:prepend>
                                <span class="text-body2">{{ currencySymbol }}</span>
                            </template>
                        </q-input>
                    </div>
                </div>

                <div class="col-12 col-md-3">
                    <div class="row no-wrap q-gutter-x-sm">
                        <q-input
                            v-model="salaryMinThousands"
                            label="Min Salary (K)"
                            type="number"
                            outlined
                            dense
                            class="col"
                            @update:model-value="onSalaryMinChange"
                        >
                            <template v-slot:prepend>
                                <q-icon name="payments" />
                            </template>
                        </q-input>
                        <q-input
                            v-model="salaryMaxThousands"
                            label="Max Salary (K)"
                            type="number"
                            outlined
                            dense
                            class="col"
                            @update:model-value="onSalaryMaxChange"
                        >
                            <template v-slot:prepend>
                                <q-icon name="payments" />
                            </template>
                        </q-input>
                    </div>
                </div>

                <div class="col-12 col-md-3">
                    <div class="row no-wrap q-gutter-sm">
                        <q-btn
                            flat
                            dense
                            no-caps
                            color="primary"
                            class="col"
                            :icon="showAdvancedFilters ? 'expand_less' : 'tune'"
                            :label="showAdvancedFilters ? 'Fewer filters' : 'Advanced filters'"
                            @click="showAdvancedFilters = !showAdvancedFilters"
                        />
                        <q-btn
                            outline
                            no-caps
                            color="grey"
                            label="Clear all"
                            :disable="isLoading || !hasActiveFilters"
                            style="height: 40px"
                            @click="clearAllFilters"
                        />
                    </div>
                </div>
            </div>

            <!-- Fourth Row: Set Minimum Stats Button and Preset Filters -->
            <div v-show="showAdvancedFilters" class="row q-col-gutter-sm q-mt-xs">
                <div class="col-12 col-sm-6 col-md-3">
                    <q-btn
                        color="primary"
                        :label="
                            'Set Minimum Stats' +
                            (hasActiveStatFilters ? ' (Active)' : '')
                        "
                        class="full-width"
                        @click="showMinimumStatsModal = true"
                        :disable="isLoading"
                        outline
                        icon="tune"
                        style="height: 40px;"
                    />
                </div>
                <div class="col-12 col-sm-6 col-md-3">
                    <q-select
                        v-model="selectedPreset"
                        :options="presetOptions"
                        label="Preset Filters"
                        dense
                        filled
                        clearable
                        emit-value
                        map-options
                        @update:model-value="applyPresetFilter"
                        behavior="menu"
                        :disable="isLoading"
                        style="height: 40px;"
                    >
                        <template v-slot:prepend>
                            <q-icon name="filter_list" />
                        </template>
                    </q-select>
                </div>
            </div>

            <q-dialog v-model="showMinimumStatsModal" persistent maximized>
                <q-card class="minimum-stats-modal">
                    <q-card-section>
                        <div class="text-h6">Set Minimum Stats</div>
                        <div class="text-subtitle2 modal-subtitle">
                            Filter players by minimum stat values
                        </div>
                    </q-card-section>

                    <q-card-section class="q-pt-none modal-content">
                        <div class="row q-col-gutter-lg">
                            <div class="col-12 col-md-3">
                                <div class="attribute-group">
                                    <div class="text-h6 q-mb-sm attribute-group-title">
                                        Stat Summaries
                                    </div>

                                    <div class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min Overall:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="
                                                    getUnifiedRatingClass(
                                                        filters.minOverall,
                                                        100,
                                                    )
                                                "
                                            >
                                                {{ filters.minOverall || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minOverall"
                                            :min="0"
                                            :max="99"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>

                                    <div class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min {{ caLabel }}:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="getUnifiedRatingClass(filters.minCA, 200)"
                                            >
                                                {{ filters.minCA || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minCA"
                                            :min="0"
                                            :max="200"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>

                                    <div v-if="paAvailable" class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min PA:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="getUnifiedRatingClass(filters.minPA, 200)"
                                            >
                                                {{ filters.minPA || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minPA"
                                            :min="0"
                                            :max="200"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>

                                    <div class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min PAC:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="
                                                    getUnifiedRatingClass(
                                                        filters.minPAC,
                                                        100,
                                                    )
                                                "
                                            >
                                                {{ filters.minPAC || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minPAC"
                                            :min="0"
                                            :max="99"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>

                                    <div class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min SHO:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="
                                                    getUnifiedRatingClass(
                                                        filters.minSHO,
                                                        100,
                                                    )
                                                "
                                            >
                                                {{ filters.minSHO || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minSHO"
                                            :min="0"
                                            :max="99"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>

                                    <div class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min PAS:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="
                                                    getUnifiedRatingClass(
                                                        filters.minPAS,
                                                        100,
                                                    )
                                                "
                                            >
                                                {{ filters.minPAS || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minPAS"
                                            :min="0"
                                            :max="99"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>

                                    <div class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min DRI:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="
                                                    getUnifiedRatingClass(
                                                        filters.minDRI,
                                                        100,
                                                    )
                                                "
                                            >
                                                {{ filters.minDRI || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minDRI"
                                            :min="0"
                                            :max="99"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>

                                    <div class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min DEF:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="
                                                    getUnifiedRatingClass(
                                                        filters.minDEF,
                                                        100,
                                                    )
                                                "
                                            >
                                                {{ filters.minDEF || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minDEF"
                                            :min="0"
                                            :max="99"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>

                                    <div class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min PHY:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="
                                                    getUnifiedRatingClass(
                                                        filters.minPHY,
                                                        100,
                                                    )
                                                "
                                            >
                                                {{ filters.minPHY || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minPHY"
                                            :min="0"
                                            :max="99"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>

                                    <div class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min GK:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="
                                                    getUnifiedRatingClass(
                                                        filters.minGK,
                                                        100,
                                                    )
                                                "
                                            >
                                                {{ filters.minGK || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minGK"
                                            :min="0"
                                            :max="99"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>

                                    <div class="fifa-stat-item q-mb-md">
                                        <div class="text-caption q-mb-xs slider-label">
                                            Min MBR:
                                            <span
                                                class="stat-value-badge q-ml-xs"
                                                :class="
                                                    getUnifiedRatingClass(
                                                        filters.minMBR,
                                                        100,
                                                    )
                                                "
                                            >
                                                {{ filters.minMBR || 0 }}
                                            </span>
                                        </div>
                                        <q-slider
                                            v-model="filters.minMBR"
                                            :min="0"
                                            :max="99"
                                            :step="1"
                                            color="primary"
                                            class="q-px-sm"
                                        />
                                    </div>
                                </div>
                            </div>

                            <div class="col-12 col-md-9">
                                <div class="text-subtitle1 q-mb-sm attributes-section-title">
                                    FM Attributes (Min 0-20)
                                </div>
                                <div class="row q-col-gutter-md">
                                    <div class="col-12 col-lg-3 col-md-6">
                                        <q-card flat bordered class="attribute-category-card">
                                            <q-card-section class="attribute-category-header-styled">
                                                <div class="text-subtitle1 text-weight-medium text-center">
                                                    Technical
                                                </div>
                                            </q-card-section>
                                            <q-list separator dense class="attribute-list-column-styled">
                                                <q-item v-for="attr in technicalAttributeKeys" :key="attr" class="attribute-item-column-styled">
                                                    <q-item-section class="attribute-name-column-styled">
                                                        {{ formatAttrName(attr) }}
                                                    </q-item-section>
                                                    <q-item-section side class="attribute-value-column-styled">
                                                        <span
                                                            v-if="inlineEditingAttributeKey !== attr"
                                                            :class="
                                                                getUnifiedRatingClass(
                                                                    filters[
                                                                        `min${formatAttrKey(attr)}`
                                                                    ],
                                                                    20,
                                                                )
                                                            "
                                                            class="clickable-attribute attribute-badge-styled"
                                                            @click="
                                                                startInlineEdit(
                                                                    attr,
                                                                )
                                                            "
                                                        >
                                                            {{
                                                                filters[
                                                                    `min${formatAttrKey(attr)}`
                                                                ] || 0
                                                            }}
                                                        </span>
                                                        <q-input
                                                            v-else
                                                            :ref="(el) => (attributeInputRefs[attr] = el)"
                                                            v-model.number="inlineEditingValue"
                                                            type="number"
                                                            min="0"
                                                            max="20"
                                                            step="1"
                                                            dense
                                                            filled
                                                            autofocus
                                                            class="inline-attribute-input"
                                                            @keyup.enter="finishInlineEdit"
                                                            @blur="finishInlineEdit"
                                                        />
                                                    </q-item-section>
                                                </q-item>
                                            </q-list>
                                        </q-card>
                                    </div>
                                    <div class="col-12 col-lg-3 col-md-6">
                                        <q-card flat bordered class="attribute-category-card">
                                            <q-card-section class="attribute-category-header-styled">
                                                <div class="text-subtitle1 text-weight-medium text-center">
                                                    Mental
                                                </div>
                                            </q-card-section>
                                            <q-list separator dense class="attribute-list-column-styled">
                                                <q-item v-for="attr in mentalAttributeKeys" :key="attr" class="attribute-item-column-styled">
                                                    <q-item-section class="attribute-name-column-styled">
                                                        {{ formatAttrName(attr) }}
                                                    </q-item-section>
                                                    <q-item-section side class="attribute-value-column-styled">
                                                        <span
                                                            v-if="inlineEditingAttributeKey !== attr"
                                                            :class="
                                                                getUnifiedRatingClass(
                                                                    filters[
                                                                        `min${formatAttrKey(attr)}`
                                                                    ],
                                                                    20,
                                                                )
                                                            "
                                                            class="clickable-attribute attribute-badge-styled"
                                                            @click="
                                                                startInlineEdit(
                                                                    attr,
                                                                )
                                                            "
                                                        >
                                                            {{
                                                                filters[
                                                                    `min${formatAttrKey(attr)}`
                                                                ] || 0
                                                            }}
                                                        </span>
                                                        <q-input
                                                            v-else
                                                            :ref="(el) => (attributeInputRefs[attr] = el)"
                                                            v-model.number="inlineEditingValue"
                                                            type="number"
                                                            min="0"
                                                            max="20"
                                                            step="1"
                                                            dense
                                                            filled
                                                            autofocus
                                                            class="inline-attribute-input"
                                                            @keyup.enter="finishInlineEdit"
                                                            @blur="finishInlineEdit"
                                                        />
                                                    </q-item-section>
                                                </q-item>
                                            </q-list>
                                        </q-card>
                                    </div>
                                    <div class="col-12 col-lg-3 col-md-6">
                                        <q-card flat bordered class="attribute-category-card">
                                            <q-card-section class="attribute-category-header-styled">
                                                <div class="text-subtitle1 text-weight-medium text-center">
                                                    Physical
                                                </div>
                                            </q-card-section>
                                            <q-list separator dense class="attribute-list-column-styled">
                                                <q-item v-for="attr in physicalAttributeKeys" :key="attr" class="attribute-item-column-styled">
                                                    <q-item-section class="attribute-name-column-styled">
                                                        {{ formatAttrName(attr) }}
                                                    </q-item-section>
                                                    <q-item-section side class="attribute-value-column-styled">
                                                        <span
                                                            v-if="inlineEditingAttributeKey !== attr"
                                                            :class="
                                                                getUnifiedRatingClass(
                                                                    filters[
                                                                        `min${formatAttrKey(attr)}`
                                                                    ],
                                                                    20,
                                                                )
                                                            "
                                                            class="clickable-attribute attribute-badge-styled"
                                                            @click="
                                                                startInlineEdit(
                                                                    attr,
                                                                )
                                                            "
                                                        >
                                                            {{
                                                                filters[
                                                                    `min${formatAttrKey(attr)}`
                                                                ] || 0
                                                            }}
                                                        </span>
                                                        <q-input
                                                            v-else
                                                            :ref="(el) => (attributeInputRefs[attr] = el)"
                                                            v-model.number="inlineEditingValue"
                                                            type="number"
                                                            min="0"
                                                            max="20"
                                                            step="1"
                                                            dense
                                                            filled
                                                            autofocus
                                                            class="inline-attribute-input"
                                                            @keyup.enter="finishInlineEdit"
                                                            @blur="finishInlineEdit"
                                                        />
                                                    </q-item-section>
                                                </q-item>
                                            </q-list>
                                        </q-card>
                                    </div>
                                    <div class="col-12 col-lg-3 col-md-6">
                                        <q-card flat bordered class="attribute-category-card">
                                            <q-card-section class="attribute-category-header-styled">
                                                <div class="text-subtitle1 text-weight-medium text-center">
                                                    Goalkeeping
                                                </div>
                                            </q-card-section>
                                            <q-list separator dense class="attribute-list-column-styled">
                                                <q-item v-for="attr in goalkeeperAttributeKeys" :key="attr" class="attribute-item-column-styled">
                                                    <q-item-section class="attribute-name-column-styled">
                                                        {{ formatAttrName(attr) }}
                                                    </q-item-section>
                                                    <q-item-section side class="attribute-value-column-styled">
                                                        <span
                                                            v-if="inlineEditingAttributeKey !== attr"
                                                            :class="
                                                                getUnifiedRatingClass(
                                                                    filters[
                                                                        `min${formatAttrKey(attr)}`
                                                                    ],
                                                                    20,
                                                                )
                                                            "
                                                            class="clickable-attribute attribute-badge-styled"
                                                            @click="
                                                                startInlineEdit(
                                                                    attr,
                                                                )
                                                            "
                                                        >
                                                            {{
                                                                filters[
                                                                    `min${formatAttrKey(attr)}`
                                                                ] || 0
                                                            }}
                                                        </span>
                                                        <q-input
                                                            v-else
                                                            :ref="(el) => (attributeInputRefs[attr] = el)"
                                                            v-model.number="inlineEditingValue"
                                                            type="number"
                                                            min="0"
                                                            max="20"
                                                            step="1"
                                                            dense
                                                            filled
                                                            autofocus
                                                            class="inline-attribute-input"
                                                            @keyup.enter="finishInlineEdit"
                                                            @blur="finishInlineEdit"
                                                        />
                                                    </q-item-section>
                                                </q-item>
                                            </q-list>
                                        </q-card>
                                    </div>
                                    <div v-if="hiddenAttributesAvailable" class="col-12 col-lg-3 col-md-6">
                                        <q-card flat bordered class="attribute-category-card">
                                            <q-card-section class="attribute-category-header-styled">
                                                <div class="text-subtitle1 text-weight-medium text-center">
                                                    Hidden
                                                </div>
                                            </q-card-section>
                                            <q-list separator dense class="attribute-list-column-styled">
                                                <q-item v-for="attr in hiddenAttributeKeys" :key="attr" class="attribute-item-column-styled">
                                                    <q-item-section class="attribute-name-column-styled">
                                                        {{ attr }}{{ lowerIsBetter.has(attr) ? ' (max)' : '' }}
                                                    </q-item-section>
                                                    <q-item-section side class="attribute-value-column-styled">
                                                        <span
                                                            v-if="inlineEditingAttributeKey !== attr"
                                                            :class="getUnifiedRatingClass(hiddenFilterColourValue(attr), 20)"
                                                            class="clickable-attribute attribute-badge-styled"
                                                            @click="startInlineEdit(attr)"
                                                        >
                                                            {{ filters[filterKeyFor(attr)] ?? 0 }}
                                                        </span>
                                                        <q-input
                                                            v-else
                                                            :ref="(el) => (attributeInputRefs[attr] = el)"
                                                            v-model.number="inlineEditingValue"
                                                            type="number"
                                                            min="0"
                                                            max="20"
                                                            step="1"
                                                            dense
                                                            filled
                                                            autofocus
                                                            class="inline-attribute-input"
                                                            @keyup.enter="finishInlineEdit"
                                                            @blur="finishInlineEdit"
                                                        />
                                                    </q-item-section>
                                                </q-item>
                                            </q-list>
                                        </q-card>
                                    </div>
                                </div>
                            </div>
                        </div>
                    </q-card-section>

                    <q-card-actions align="right" class="q-pa-md">
                        <q-btn
                            flat
                            label="Reset All"
                            color="negative"
                            @click="resetMinimumStats"
                            :disable="!hasActiveStatFilters"
                        />
                        <q-btn
                            flat
                            label="Cancel"
                            color="grey"
                            @click="showMinimumStatsModal = false"
                        />
                        <q-btn
                            unelevated
                            label="Apply"
                            color="primary"
                            @click="applyMinimumStats"
                        />
                    </q-card-actions>
                </q-card>
            </q-dialog>
        </q-card-section>
    </q-card>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed, defineComponent, nextTick, onMounted, ref, watch } from 'vue'
import { usePlayerStore } from '@/stores/playerStore'
import { formatCurrency } from '@/utils/currencyUtils'
import { getUnifiedRatingClass as ratingColourClass } from '../../utils/colourSets'
import {
  EUCountries,
  getAllAfricanCountries,
  getAllEuropeanCountries,
  getAllSouthAmericanCountries,
} from '../../utils/countryMapping'
import {
  activeHiddenFilters,
  defaultHiddenFilters,
  HIDDEN_ATTRIBUTES,
  hiddenAttributeColorValue,
  hiddenFilterKey,
  LOWER_IS_BETTER,
} from '../../utils/hiddenAttributes.js'

// Define attribute keys (ensure these match keys in player.attributes)
// These are the raw keys from the data.
const rawTechnicalAttributeKeys = [
  'Cor',
  'Cro',
  'Dri',
  'Fin',
  'Fir',
  'Fre',
  'Hea',
  'Lon',
  'L Th',
  'Mar',
  'Pas',
  'Pen',
  'Tck',
  'Tec',
]
const rawMentalAttributeKeys = [
  'Agg',
  'Ant',
  'Bra',
  'Cmp',
  'Cnt',
  'Dec',
  'Det',
  'Fla',
  'Ldr',
  'OtB',
  'Pos',
  'Tea',
  'Vis',
  'Wor',
]
const rawPhysicalAttributeKeys = ['Acc', 'Agi', 'Bal', 'Jum', 'Nat', 'Pac', 'Sta', 'Str']
const rawGoalkeeperAttributeKeys = [
  'Aer',
  'Cmd',
  'Com',
  'Ecc',
  'Han',
  'Kic',
  '1v1',
  'Pun',
  'Ref',
  'TRO',
  'Thr',
]

// Full names for display
const attributeFullNameMap = {
  Cor: 'Corners',
  Cro: 'Crossing',
  Dri: 'Dribbling',
  Fin: 'Finishing',
  Fir: 'First Touch',
  Fre: 'Free Kick Taking',
  Hea: 'Heading',
  Lon: 'Long Shots',
  'L Th': 'Long Throws',
  Mar: 'Marking',
  Pas: 'Passing',
  Pen: 'Penalty Taking',
  Tck: 'Tackling',
  Tec: 'Technique',
  Agg: 'Aggression',
  Ant: 'Anticipation',
  Bra: 'Bravery',
  Cmp: 'Composure',
  Cnt: 'Concentration',
  Dec: 'Decisions',
  Det: 'Determination',
  Fla: 'Flair',
  Ldr: 'Leadership',
  OtB: 'Off the Ball',
  Pos: 'Positioning',
  Tea: 'Teamwork',
  Vis: 'Vision',
  Wor: 'Work Rate',
  Acc: 'Acceleration',
  Agi: 'Agility',
  Bal: 'Balance',
  Jum: 'Jumping Reach',
  Nat: 'Natural Fitness',
  Pac: 'Pace',
  Sta: 'Stamina',
  Str: 'Strength',
  Aer: 'Aerial Reach',
  Cmd: 'Command of Area',
  Com: 'Communication',
  Ecc: 'Eccentricity',
  Han: 'Handling',
  Kic: 'Kicking',
  '1v1': 'One on Ones',
  Pun: 'Punching (Tendency)',
  Ref: 'Reflexes',
  TRO: 'Rushing Out (Tendency)',
  Thr: 'Throwing',
}

const orderedShortPositions = [
  'GK',
  'DR',
  'DC',
  'DL',
  'WBR',
  'WBL',
  'DM',
  'MR',
  'MC',
  'ML',
  'AMR',
  'AMC',
  'AML',
  'ST',
]

const AGE_SLIDER_MIN = 15
const AGE_SLIDER_MAX = 50
const _SALARY_SLIDER_MIN = 0
const SALARY_SLIDER_MAX = 1000000

function debounce(fn, delay) {
  let timeoutID = null
  return function (...args) {
    clearTimeout(timeoutID)
    timeoutID = setTimeout(() => {
      fn.apply(this, args)
    }, delay)
  }
}

export default defineComponent({
  name: 'PlayerFilters',
  props: {
    currencySymbol: { type: String, default: '$' },
    transferValueRange: {
      type: Object,
      default: () => ({ min: 0, max: 100000000 }),
    },
    initialDatasetRange: {
      type: Object,
      default: () => ({ min: 0, max: 100000000 }),
    },
    salaryRange: {
      type: Object,
      default: () => ({ min: 0, max: 1000000 }),
    },
    uniqueClubs: { type: Array, default: () => [] },
    uniqueNationalities: { type: Array, default: () => [] },
    uniqueDivisions: { type: Array, default: () => [] },
    uniqueMediaHandlings: { type: Array, default: () => [] },
    uniquePersonalities: { type: Array, default: () => [] },
    isLoading: { type: Boolean, default: false },
    // Settings toggle on and the Dataset has hidden attributes (save imports)
    hiddenAttributesAvailable: { type: Boolean, default: false },
    // Some player carries FM info flags (save imports, FM27 CSV-mod exports)
    infAvailable: { type: Boolean, default: false },
    // Some player carries a true PA (save imports)
    paAvailable: { type: Boolean, default: false },
    // "CA", or "Est. CA" where it is an estimate
    caLabel: { type: String, default: 'CA' },
  },
  emits: ['filter-changed'],
  setup(props, { emit }) {
    const quasarInstance = useQuasar()
    const playerStore = usePlayerStore()
    const filters = ref({
      name: '',
      club: null,
      position: [],
      role: null,
      nationality: [],
      division: [],
      continentNationalities: [],
      mediaHandling: [],
      personality: [],
      ageRange: { min: AGE_SLIDER_MIN, max: AGE_SLIDER_MAX },
      transferValueRangeLocal: {
        min: 0,
        max: 100000000,
      },
      maxSalary: SALARY_SLIDER_MAX,
      minSalary: 0, // Added for new salary range
      minOverall: 0,
      minCA: 0,
      minPA: 0,
      minPHY: 0,
      minSHO: 0,
      minPAS: 0,
      minDRI: 0,
      minDEF: 0,
      minMEN: 0,
      minGK: 0,
      minMBR: 0,
      ...defaultHiddenFilters(),
      freeAgentsOnly: false,
      hideInjured: false,
      loanListedOnly: false,
    })

    const showMinimumStatsModal = ref(false)
    const showAdvancedFilters = ref(false)

    // State for inline editing
    const inlineEditingAttributeKey = ref(null) // e.g., "Cor", "Agg"
    const inlineEditingValue = ref(0)
    const attributeInputRefs = ref({}) // To store refs to q-input components

    const formatAttrName = (attrKey) => attributeFullNameMap[attrKey] || attrKey

    const formatAttrKey = (attrKey) => {
      return attrKey.replace(/\s+/g, '').replace(/\(|\)/g, '')
    }

    const getUnifiedRatingClass = (value, maxScale = 20) => ratingColourClass(value, maxScale)

    // Hidden attributes write minHidden<Key>, or maxHidden<Key> where lower is better.
    // Badge colour for a hidden filter: neutral while off (min 0 / max 20), else the inverted scale.
    const hiddenFilterColourValue = (attr) => {
      const value = filters.value[filterKeyFor(attr)]
      if (LOWER_IS_BETTER.has(attr) ? value >= 20 : !value) return 0
      return hiddenAttributeColorValue(attr, value)
    }
    const filterKeyFor = (attrKey) =>
      HIDDEN_ATTRIBUTES.includes(attrKey)
        ? hiddenFilterKey(attrKey)
        : `min${formatAttrKey(attrKey)}`

    const technicalAttributeKeys = rawTechnicalAttributeKeys
    const mentalAttributeKeys = rawMentalAttributeKeys
    const physicalAttributeKeys = rawPhysicalAttributeKeys
    const goalkeeperAttributeKeys = rawGoalkeeperAttributeKeys

    const allAttributeKeys = [
      ...technicalAttributeKeys,
      ...mentalAttributeKeys,
      ...physicalAttributeKeys,
      ...goalkeeperAttributeKeys,
    ]

    for (const attr of allAttributeKeys) {
      const filterKey = `min${formatAttrKey(attr)}`
      if (!filters.value[filterKey]) {
        filters.value[filterKey] = 0
      }
    }

    // Preset Filters
    const selectedPreset = ref(null)

    // Potential is what makes a wonderkid; without a PA in the Dataset, today's rating has to do.
    const wonderkidFilters = () => ({
      ageRange: { min: 15, max: 21 },
      ...(props.paAvailable ? { minPA: 150 } : { minOverall: 75 }),
    })

    const presetFilters = {
      'free-transfers': {
        label: 'Free Transfers',
        description: 'Players available on free transfers',
        filters: {
          freeAgentsOnly: true,
        },
      },
      wonderkids: {
        label: 'Wonderkids',
        description: 'Young talented players (15-21 years)',
        get filters() {
          return wonderkidFilters()
        },
      },
      'prime-players': {
        label: 'Prime Players',
        description: 'Players in their prime (26-30 years)',
        filters: {
          ageRange: { min: 26, max: 30 },
          minOverall: 82,
        },
      },
      'ballon-dor': {
        label: "Ballon D'Or Contenders",
        description: 'Elite players worthy of individual awards',
        filters: {
          ageRange: { min: 23, max: 32 },
          minOverall: 88,
          minPas: 15,
          minTec: 16,
          minDri: 15,
          minFin: 15,
        },
      },
      'eu-players': {
        label: 'EU Players',
        description: 'Players from European Union countries',
        filters: {
          continentNationalities: EUCountries,
        },
      },
      'european-players': {
        label: 'European Players',
        description: 'Players from all European countries',
        filters: {
          continentNationalities: getAllEuropeanCountries(),
        },
      },
      'south-american-players': {
        label: 'South American Players',
        description: 'Players from South American countries',
        filters: {
          continentNationalities: getAllSouthAmericanCountries(),
        },
      },
      'african-players': {
        label: 'African Players',
        description: 'Players from African countries',
        filters: {
          continentNationalities: getAllAfricanCountries(),
        },
      },
    }

    const activeStarterPreset = ref(null)

    const applyStarterPreset = (presetKey) => {
      clearAllFilters()
      const datasetMaximum = props.initialDatasetRange?.max || 100000000
      const affordableMaximum = Math.max(1000000, Math.round(datasetMaximum * 0.25))

      switch (presetKey) {
        case 'first-team-ready':
          filters.value.ageRange = { min: 23, max: 30 }
          filters.value.minOverall = 75
          break
        case 'high-potential-wonderkid':
          Object.assign(filters.value, wonderkidFilters())
          break
        case 'affordable-target':
          filters.value.transferValueRangeLocal = {
            min: 0,
            max: affordableMaximum,
            userSet: true,
          }
          break
        case 'free-agent-depth':
          filters.value.freeAgentsOnly = true
          break
        default:
          return
      }

      activeStarterPreset.value = presetKey
      selectedPreset.value = null
      showAdvancedFilters.value = false
      applyFilters()
    }

    const setFilters = (savedFilters) => {
      clearAllFilters()
      if (!savedFilters || typeof savedFilters !== 'object') return
      for (const [key, value] of Object.entries(savedFilters)) {
        if (!(key in filters.value)) continue
        // An unset multiple choice was saved as '' by older searches.
        if (Array.isArray(filters.value[key]) && !Array.isArray(value)) continue
        // Not structuredClone: a search from the store is a reactive proxy, which it rejects.
        filters.value[key] = JSON.parse(JSON.stringify(value))
      }
      activeStarterPreset.value = null
      selectedPreset.value = null
      applyFilters()
    }

    const presetOptions = computed(() => [
      { label: 'Select Preset...', value: null },
      { label: '🆓 Free Transfers', value: 'free-transfers' },
      { label: '⭐ Wonderkids', value: 'wonderkids' },
      { label: '👑 Prime Players', value: 'prime-players' },
      { label: "🏆 Ballon D'Or Contenders", value: 'ballon-dor' },
      { label: '🇪🇺 EU Players', value: 'eu-players' },
      { label: '🌍 European Players', value: 'european-players' },
      { label: '🌎 South American Players', value: 'south-american-players' },
      { label: '🌍 African Players', value: 'african-players' },
    ])

    const applyPresetFilter = (presetKey) => {
      if (!presetKey || !presetFilters[presetKey]) {
        selectedPreset.value = null
        // Only the preset picker shows a region, so it must not outlive its preset.
        if (filters.value.continentNationalities?.length) {
          filters.value.continentNationalities = []
          applyFilters()
        }
        return
      }

      const preset = presetFilters[presetKey]

      // Clear existing filters first
      clearAllFilters()

      // Set the selected preset (since clearAllFilters resets it to null)
      selectedPreset.value = presetKey

      // Apply preset filters
      for (const filterKey of Object.keys(preset.filters)) {
        filters.value[filterKey] = preset.filters[filterKey]
      }

      // Apply the filters
      applyFilters()

      // Show notification
      quasarInstance.notify({
        type: 'positive',
        message: `Applied ${preset.label} filter preset`,
        position: 'top',
      })
    }

    const clubOptions = ref([])
    const nationalityOptions = ref([])
    const divisionOptions = ref([])
    const currentSliderMin = computed(() => {
      return props.transferValueRange.min
    })
    const currentSliderMax = computed(() => {
      return props.transferValueRange.max
    })
    const isDataAvailable = computed(
      () => playerStore.allPlayers && playerStore.allPlayers.length > 0
    )
    const salarySliderMin = computed(() => props.salaryRange?.min || 0)
    const salarySliderMax = computed(() => props.salaryRange?.max || SALARY_SLIDER_MAX)

    const _salarySliderStep = computed(() => {
      const range = salarySliderMax.value - salarySliderMin.value
      if (range <= 0) return 1000
      if (range < 50000) return 500
      if (range < 250000) return 2500
      if (range < 1000000) return 5000
      if (range < 10000000) return 25000
      return 50000
    })

    const hasActiveStatFilters = computed(() => {
      const hasActiveFifaStats =
        filters.value.minOverall > 0 ||
        filters.value.minCA > 0 ||
        filters.value.minPA > 0 ||
        filters.value.minPHY > 0 ||
        filters.value.minSHO > 0 ||
        filters.value.minPAS > 0 ||
        filters.value.minDRI > 0 ||
        filters.value.minDEF > 0 ||
        filters.value.minMEN > 0 ||
        filters.value.minGK > 0 ||
        filters.value.minMBR > 0
      const hasActiveAttributeFilters = allAttributeKeys.some((attr) => {
        const filterKey = `min${formatAttrKey(attr)}`
        return filters.value[filterKey] > 0
      })
      return hasActiveFifaStats || hasActiveAttributeFilters
    })

    const hasActiveFilters = computed(() => {
      const defValMin = props.initialDatasetRange.min
      const defValMax = props.initialDatasetRange.max
      return (
        filters.value.name !== '' ||
        filters.value.club !== null ||
        (filters.value.position && filters.value.position.length > 0) ||
        filters.value.role !== null ||
        (Array.isArray(filters.value.nationality) && filters.value.nationality.length > 0) ||
        (Array.isArray(filters.value.division) && filters.value.division.length > 0) ||
        (Array.isArray(filters.value.continentNationalities) &&
          filters.value.continentNationalities.length > 0) ||
        (Array.isArray(filters.value.mediaHandling) && filters.value.mediaHandling.length > 0) ||
        (Array.isArray(filters.value.personality) && filters.value.personality.length > 0) ||
        filters.value.ageRange.min !== AGE_SLIDER_MIN ||
        filters.value.ageRange.max !== AGE_SLIDER_MAX ||
        filters.value.transferValueRangeLocal.min !== defValMin ||
        filters.value.transferValueRangeLocal.max !== defValMax ||
        filters.value.maxSalary !== salarySliderMax.value ||
        filters.value.minSalary > 0 ||
        filters.value.freeAgentsOnly ||
        filters.value.hideInjured ||
        filters.value.loanListedOnly ||
        activeHiddenFilters(filters.value).length > 0 ||
        hasActiveStatFilters.value
      )
    })

    const positionOptions = computed(() => {
      const options = []
      for (const shortPos of orderedShortPositions) {
        options.push({ label: shortPos, value: shortPos })
      }
      return options
    })

    const roleFilterOptions = computed(() => {
      if (
        !filters.value.position ||
        filters.value.position.length === 0 ||
        !playerStore.allAvailableRoles ||
        playerStore.allAvailableRoles.length === 0
      ) {
        return [{ label: 'Any Role', value: null }]
      }

      // Get roles for all selected positions
      const allRoles = new Set()
      for (const selectedPos of filters.value.position) {
        const rolesForPosition = playerStore.allAvailableRoles.filter((roleFullName) =>
          roleFullName.startsWith(`${selectedPos} - `)
        )
        rolesForPosition.forEach((role) => allRoles.add(role))
      }

      const filtered = Array.from(allRoles)
        .map((roleFullName) => ({
          label: roleFullName,
          value: roleFullName,
        }))
        .sort((a, b) => a.label.localeCompare(b.label))
      return [{ label: 'Any Role', value: null }, ...filtered]
    })

    const mediaHandlingOptions = computed(() =>
      props.uniqueMediaHandlings.map((mh) => ({ label: mh, value: mh }))
    )
    const personalityOptions = computed(() =>
      props.uniquePersonalities.map((p) => ({ label: p, value: p }))
    )

    const _transferValueSliderStep = computed(() => {
      const range = currentSliderMax.value - currentSliderMin.value

      let step
      if (range <= 0) {
        step = 10000
      } else if (range < 100) {
        step = 1
      } else if (range < 1000) {
        step = 10
      } else if (range < 10000) {
        step = 100
      } else if (range < 50000) {
        step = 1000
      } else if (range < 250000) {
        step = 5000
      } else if (range < 1000000) {
        step = 10000
      } else if (range < 10000000) {
        step = 50000
      } else if (range < 50000000) {
        step = 100000
      } else {
        step = 250000
      }

      return step
    })

    const _formatRangeLabel = (value, isMaxBoundary = false) => {
      if (value === null || value === undefined) return 'N/A'

      // Check if the value appears to be in millions (common range for transfer values)
      // If the max value in the dataset is around 700, it's likely in millions
      const isLikelyInMillions = currentSliderMax.value < 10000 && currentSliderMax.value > 100

      let displayValue = value
      if (isLikelyInMillions) {
        // Convert from millions to full amount for display
        displayValue = value * 1000000
      }

      if (isMaxBoundary) {
        if (
          props.initialDatasetRange &&
          typeof props.initialDatasetRange.max === 'number' &&
          value === props.initialDatasetRange.max
        ) {
          return 'Any'
        }
      } else {
        if (
          props.initialDatasetRange &&
          typeof props.initialDatasetRange.min === 'number' &&
          value === props.initialDatasetRange.min
        ) {
          return formatCurrency(displayValue, props.currencySymbol) || '0'
        }
      }
      return formatCurrency(displayValue, props.currencySymbol)
    }

    const _formatSmallRangeLabel = (value, isMaxBoundary) => {
      if (value === null || value === undefined) return 'N/A'
      if (isMaxBoundary) {
        if (
          props.initialDatasetRange &&
          typeof props.initialDatasetRange.max === 'number' &&
          value === props.initialDatasetRange.max
        ) {
          return 'Any'
        }
      } else {
        if (
          props.initialDatasetRange &&
          typeof props.initialDatasetRange.min === 'number' &&
          value === props.initialDatasetRange.min
        ) {
          return formatCurrency(value, props.currencySymbol) || '0'
        }
      }
      return formatCurrency(value, props.currencySymbol)
    }

    const _formatLargeRangeLabel = (value, isMaxBoundary) => {
      if (value === null || value === undefined) return 'N/A'
      if (isMaxBoundary) {
        if (
          props.initialDatasetRange &&
          typeof props.initialDatasetRange.max === 'number' &&
          value === props.initialDatasetRange.max
        ) {
          return 'Any'
        }
      } else {
        if (
          props.initialDatasetRange &&
          typeof props.initialDatasetRange.min === 'number' &&
          value === props.initialDatasetRange.min
        ) {
          return formatCurrency(value, props.currencySymbol) || '0'
        }
      }
      return formatCurrency(value, props.currencySymbol)
    }

    watch(
      () => props.uniqueClubs,
      (newClubs) => {
        clubOptions.value = newClubs
      },
      { immediate: true }
    )
    watch(
      () => props.uniqueNationalities,
      (newNats) => {
        nationalityOptions.value = newNats
      },
      { immediate: true }
    )
    watch(
      () => props.uniqueDivisions,
      (newDivs) => {
        divisionOptions.value = newDivs
      },
      { immediate: true }
    )
    watch(
      () => props.transferValueRange,
      (newDynamicRange) => {
        if (
          newDynamicRange &&
          typeof newDynamicRange.min === 'number' &&
          typeof newDynamicRange.max === 'number'
        ) {
          // Only update if we don't have valid values yet or if the new range is different
          const currentMin = filters.value.transferValueRangeLocal.min
          const currentMax = filters.value.transferValueRangeLocal.max

          if (currentMin === 0 && currentMax === 100000000) {
            // We still have default values, so update with real data
            filters.value.transferValueRangeLocal = {
              min: newDynamicRange.min,
              max: newDynamicRange.max,
            }
          } else {
            // Clamp existing values to new valid range
            let _changed = false
            if (currentMin < newDynamicRange.min) {
              filters.value.transferValueRangeLocal.min = newDynamicRange.min
              _changed = true
            }
            if (currentMax > newDynamicRange.max) {
              filters.value.transferValueRangeLocal.max = newDynamicRange.max
              _changed = true
            }
          }
        }
      },
      { deep: true, immediate: true }
    )
    watch(
      () => props.initialDatasetRange,
      (newInitialRange) => {
        if (
          newInitialRange &&
          typeof newInitialRange.min === 'number' &&
          typeof newInitialRange.max === 'number'
        ) {
          // Only update if we still have default values
          const currentMin = filters.value.transferValueRangeLocal.min
          const currentMax = filters.value.transferValueRangeLocal.max

          if (currentMin === 0 && currentMax === 100000000) {
            filters.value.transferValueRangeLocal = {
              min: newInitialRange.min,
              max: newInitialRange.max,
            }
          }
        }
      },
      { deep: true, immediate: true }
    )
    watch(
      () => props.salaryRange,
      (newSalaryRange) => {
        if (newSalaryRange?.max && typeof newSalaryRange.max === 'number') {
          // Update if we still have the default value or if the new range is different
          if (
            filters.value.maxSalary === SALARY_SLIDER_MAX ||
            filters.value.maxSalary === null ||
            filters.value.maxSalary === 1000000
          ) {
            filters.value.maxSalary = newSalaryRange.max
          }
        }
      },
      { deep: true, immediate: true }
    )

    const applyFilters = () => {
      if (props.isLoading) return
      const clampedMin = Math.max(filters.value.transferValueRangeLocal.min, currentSliderMin.value)
      const clampedMax = Math.min(filters.value.transferValueRangeLocal.max, currentSliderMax.value)
      emit('filter-changed', {
        ...filters.value,
        transferValueRangeLocal: {
          min: clampedMin,
          max: clampedMax,
          userSet: filters.value.transferValueRangeLocal.userSet || false,
        },
      })
    }
    const debouncedApplyFilters = debounce(applyFilters, 150)

    const onPositionChange = () => {
      filters.value.role = null
      applyFilters()
    }

    const clearAllFilters = () => {
      filters.value = {
        name: '',
        club: null,
        position: [],
        role: null,
        nationality: [],
        division: [],
        continentNationalities: [],
        mediaHandling: [],
        personality: [],
        ageRange: { min: AGE_SLIDER_MIN, max: AGE_SLIDER_MAX },
        transferValueRangeLocal: {
          min: props.initialDatasetRange ? props.initialDatasetRange.min : 0,
          max: props.initialDatasetRange ? props.initialDatasetRange.max : 100000000,
        },
        maxSalary: salarySliderMax.value,
        minSalary: 0, // Reset new salary range
        minOverall: 0,
        minCA: 0,
        minPA: 0,
        minPHY: 0,
        minSHO: 0,
        minPAS: 0,
        minDRI: 0,
        minDEF: 0,
        minMEN: 0,
        minGK: 0,
        minMBR: 0,
      }
      for (const attr of allAttributeKeys) {
        filters.value[`min${formatAttrKey(attr)}`] = 0
      }
      Object.assign(filters.value, defaultHiddenFilters())
      filters.value.freeAgentsOnly = false
      filters.value.hideInjured = false
      filters.value.loanListedOnly = false
      selectedPreset.value = null
      activeStarterPreset.value = null
      applyFilters()
    }

    const filterClubOptions = (val, update, abort) => {
      if (val.length < 1 && val !== '') {
        abort()
        return
      }
      update(() => {
        const needle = val.toLowerCase()
        clubOptions.value = props.uniqueClubs.filter((v) => v.toLowerCase().indexOf(needle) > -1)
      })
    }
    const filterNationalityOptions = (val, update, abort) => {
      if (val.length < 1 && val !== '') {
        abort()
        return
      }
      update(() => {
        const needle = val.toLowerCase()
        nationalityOptions.value = props.uniqueNationalities.filter(
          (v) => v.toLowerCase().indexOf(needle) > -1
        )
      })
    }
    const filterDivisionOptions = (val, update, abort) => {
      if (val.length < 1 && val !== '') {
        abort()
        return
      }
      update(() => {
        const needle = val.toLowerCase()
        divisionOptions.value = props.uniqueDivisions.filter(
          (v) => v.toLowerCase().indexOf(needle) > -1
        )
      })
    }

    onMounted(async () => {
      if (playerStore.allAvailableRoles.length === 0 && playerStore.currentDatasetId) {
        await playerStore.fetchAllAvailableRoles()
      }

      // Initialize transfer value range from the correct prop
      if (
        props.initialDatasetRange &&
        typeof props.initialDatasetRange.min === 'number' &&
        typeof props.initialDatasetRange.max === 'number'
      ) {
        filters.value.transferValueRangeLocal = {
          min: props.initialDatasetRange.min,
          max: props.initialDatasetRange.max,
        }
      } else if (
        props.transferValueRange &&
        typeof props.transferValueRange.min === 'number' &&
        typeof props.transferValueRange.max === 'number'
      ) {
        filters.value.transferValueRangeLocal = {
          min: props.transferValueRange.min,
          max: props.transferValueRange.max,
        }
      } else {
      }

      // Initialize max salary from salary range prop
      if (props.salaryRange?.max && typeof props.salaryRange.max === 'number') {
        filters.value.maxSalary = props.salaryRange.max
      }

      filters.value.ageRange = {
        min: AGE_SLIDER_MIN,
        max: AGE_SLIDER_MAX,
      }
    })

    watch(
      () => playerStore.currentDatasetId,
      async (newId) => {
        if (newId && playerStore.allAvailableRoles.length === 0) {
          await playerStore.fetchAllAvailableRoles()
        }
        if (newId && props.initialDatasetRange) {
          filters.value.transferValueRangeLocal = {
            min: props.initialDatasetRange.min,
            max: props.initialDatasetRange.max,
          }
        }
      }
    )

    // Watch for uniqueDivisions prop changes to populate divisionOptions
    watch(
      () => props.uniqueDivisions,
      (newDivisions) => {
        if (Array.isArray(newDivisions)) {
          divisionOptions.value = newDivisions
        }
      },
      { immediate: true }
    )

    const resetMinimumStats = () => {
      filters.value.minOverall = 0
      filters.value.minCA = 0
      filters.value.minPA = 0
      filters.value.minPHY = 0
      filters.value.minSHO = 0
      filters.value.minPAS = 0
      filters.value.minDRI = 0
      filters.value.minDEF = 0
      filters.value.minMEN = 0
      filters.value.minGK = 0
      filters.value.minMBR = 0
      for (const attr of allAttributeKeys) {
        filters.value[`min${formatAttrKey(attr)}`] = 0
      }
      Object.assign(filters.value, defaultHiddenFilters())
    }

    const applyMinimumStats = () => {
      finishInlineEdit() // Ensure any pending inline edit is saved
      showMinimumStatsModal.value = false
      applyFilters()
    }

    const startInlineEdit = (attrKey) => {
      finishInlineEdit() // Save any previous edit first
      inlineEditingAttributeKey.value = attrKey
      const filterKey = filterKeyFor(attrKey)
      inlineEditingValue.value = filters.value[filterKey] ?? 0
      nextTick(() => {
        const inputEl = attributeInputRefs.value[attrKey]
        if (inputEl?.focus) {
          setTimeout(() => inputEl.focus(), 0) // Timeout to ensure focus works after render
        }
      })
    }

    const finishInlineEdit = () => {
      if (inlineEditingAttributeKey.value) {
        const attrKey = inlineEditingAttributeKey.value
        const filterKey = filterKeyFor(attrKey)
        let val = Number.parseInt(inlineEditingValue.value, 10)
        // Lower-is-better hidden attributes take a maximum; blank resets it to 20 (off).
        if (Number.isNaN(val)) val = LOWER_IS_BETTER.has(attrKey) ? 20 : 0
        if (val < 0) val = 0
        if (val > 20) val = 20
        filters.value[filterKey] = val
        inlineEditingAttributeKey.value = null
      }
    }

    // Format functions
    const formatCurrency = (value, symbol) => {
      if (!value || value === 0) return `${symbol}0`
      if (value >= 1000000) {
        return `${symbol}${(value / 1000000).toFixed(1)}M`
      }
      if (value >= 1000) {
        return `${symbol}${(value / 1000).toFixed(0)}K`
      }
      return `${symbol}${value.toLocaleString()}`
    }

    const formatAgeLabel = (value) => {
      return value === AGE_SLIDER_MAX ? 'Any' : `${value}`
    }

    const formatTransferValueLabel = (value) => {
      if (value === 0) return 'Any'
      return formatCurrency(value, props.currencySymbol)
    }

    const formatSalaryLabel = (value) => {
      if (value === 0) return 'Any'
      return formatCurrency(value, props.currencySymbol)
    }

    // Transfer value in millions for display
    const transferValueMinMillions = computed({
      get() {
        const minValue = filters.value.transferValueRangeLocal.min
        return minValue / 1000000
      },
      set(value) {
        const numValue = Number.parseFloat(value) || 0
        const newValue = numValue * 1000000
        filters.value.transferValueRangeLocal.min = newValue
        // Set userSet flag when user changes the value
        filters.value.transferValueRangeLocal.userSet = true
        applyFilters()
      },
    })

    const transferValueMaxMillions = computed({
      get() {
        const maxValue = filters.value.transferValueRangeLocal.max
        return maxValue / 1000000
      },
      set(value) {
        const numValue = Number.parseFloat(value) || 0
        const newValue = numValue * 1000000
        filters.value.transferValueRangeLocal.max = newValue
        // Set userSet flag when user changes the value
        filters.value.transferValueRangeLocal.userSet = true
        applyFilters()
      },
    })

    // Salary in thousands for display
    const salaryMinThousands = computed({
      get() {
        const minValue = filters.value.minSalary
        return minValue / 1000
      },
      set(value) {
        const numValue = Number.parseFloat(value) || 0
        const newValue = numValue * 1000
        filters.value.minSalary = newValue
        applyFilters()
      },
    })

    const salaryMaxThousands = computed({
      get() {
        const maxValue = filters.value.maxSalary
        return maxValue / 1000
      },
      set(value) {
        const numValue = Number.parseFloat(value) || 0
        const newValue = numValue * 1000
        filters.value.maxSalary = newValue
        applyFilters()
      },
    })

    // Change handlers
    const onTransferValueMinChange = () => {
      applyFilters()
    }

    const onTransferValueMaxChange = () => {
      applyFilters()
    }

    const onSalaryMinChange = () => {
      applyFilters()
    }

    const onSalaryMaxChange = () => {
      applyFilters()
    }

    return {
      quasarInstance,
      filters,
      hasActiveFilters,
      hasActiveStatFilters,
      showMinimumStatsModal,
      showAdvancedFilters,
      inlineEditingAttributeKey,
      inlineEditingValue,
      attributeInputRefs, // For inline editing
      getUnifiedRatingClass,
      formatAttrName,
      formatAttrKey,
      technicalAttributeKeys,
      mentalAttributeKeys,
      physicalAttributeKeys,
      goalkeeperAttributeKeys,
      resetMinimumStats,
      hiddenAttributeKeys: HIDDEN_ATTRIBUTES,
      lowerIsBetter: LOWER_IS_BETTER,
      hiddenFilterColourValue,
      filterKeyFor,
      applyMinimumStats,
      startInlineEdit,
      finishInlineEdit, // Inline editing methods
      clubOptions,
      nationalityOptions,
      divisionOptions,
      positionOptions,
      roleFilterOptions,
      mediaHandlingOptions,
      personalityOptions,
      isDataAvailable,
      applyFilters,
      debouncedApplyFilters,
      clearAllFilters,
      filterClubOptions,
      filterNationalityOptions,
      filterDivisionOptions,
      onPositionChange,
      ageSliderMin: AGE_SLIDER_MIN,
      ageSliderMax: AGE_SLIDER_MAX,
      formatCurrency,
      selectedPreset,
      activeStarterPreset,
      presetFilters,
      presetOptions,
      applyPresetFilter,
      applyStarterPreset,
      setFilters,
      formatAgeLabel,
      formatTransferValueLabel,
      formatSalaryLabel,
      transferValueMinMillions,
      transferValueMaxMillions,
      salaryMinThousands,
      salaryMaxThousands,
      onTransferValueMinChange,
      onTransferValueMaxChange,
      onSalaryMinChange,
      onSalaryMaxChange,
    }
  },
})
</script>

<style lang="scss" scoped>
@use "sass:color";

.filter-card {
    background: white;
    border-radius: 12px;
    box-shadow: 0 4px 6px rgba(0, 0, 0, 0.07), 0 1px 3px rgba(0, 0, 0, 0.06);
    border: 1px solid rgba(0, 0, 0, 0.06);
    margin-bottom: 0;
    transition: box-shadow 0.3s ease, transform 0.2s ease;
    
    .body--dark & {
        background: var(--surface-card);
        border: 1px solid rgba(255, 255, 255, 0.1);
        box-shadow: 0 2px 12px rgba(0, 0, 0, 0.3);
    }
    
    &:hover {
        box-shadow: 0 10px 15px rgba(0, 0, 0, 0.1), 0 4px 6px rgba(0, 0, 0, 0.05);
    }
    
    // Ensure card sections have proper backgrounds
    .body--dark & {
        :deep(.q-card-section) {
            background: transparent !important;
            color: rgba(255, 255, 255, 0.9) !important;
        }
        
        :deep(.q-card-actions) {
            background: transparent !important;
            border-top: 1px solid rgba(255, 255, 255, 0.1) !important;
        }
    }
}

.q-input,
.q-select {
    .q-field__control {
        border-radius: 8px;
        background: var(--accent-soft);
        border: 1px solid var(--accent-soft-strong);
        transition: all 0.2s ease;
        
        .body--dark & {
            background: rgba(96, 165, 250, 0.05);
            border: 1px solid rgba(255, 255, 255, 0.1);
        }
        
        &:hover {
            border-color: var(--accent-soft-strong);
            background: var(--accent-soft-strong);
            
            .body--dark & {
                border-color: rgba(255, 255, 255, 0.2);
                background: rgba(96, 165, 250, 0.08);
            }
        }
    }
    
    .q-field__native,
    .q-field__input {
        color: var(--text-primary);
        font-weight: 500;
        
        .body--dark & {
            color: rgba(255, 255, 255, 0.9);
        }
    }
    
    .q-field__label {
        color: var(--text-secondary);
        font-weight: 600;
        
        .body--dark & {
            color: rgba(255, 255, 255, 0.7);
        }
    }
}

.q-range {
    .q-slider__track {
        background: var(--accent-soft);
        
        .body--dark & {
            background: rgba(255, 255, 255, 0.1);
        }
    }
    
    .q-slider__track-active {
        background: var(--accent);
    }

    .q-slider__thumb {
        background: var(--accent);
        border: 2px solid white;
        box-shadow: 0 2px 4px rgba(0, 0, 0, 0.1);

        .body--dark & {
            border-color: rgba(255, 255, 255, 0.1);
        }
    }
}

.slider-label {
    color: var(--text-primary);
    font-weight: 600;
    font-size: 0.9rem;
    line-height: 1.2;
    
    .body--dark & {
        color: rgba(255, 255, 255, 0.9);
    }
}

.q-btn {
    border-radius: 8px;
    font-weight: 600;
    text-transform: none;
    transition: all 0.2s ease;
    
    &[color="primary"] {
        background: var(--accent);

        &:hover {
            background: #1e40af;
            transform: translateY(-1px);
            box-shadow: 0 4px 8px rgba(46, 116, 181, 0.3);
            
            .body--dark & {
                background: #3b82f6;
                box-shadow: 0 4px 8px rgba(96, 165, 250, 0.3);
            }
        }
    }
    
    &[color="grey"] {
        background: var(--accent-soft);
        color: var(--accent);
        
        .body--dark & {
            background: rgba(255, 255, 255, 0.1);
            color: rgba(255, 255, 255, 0.9);
        }
        
        &:hover {
            background: var(--accent-soft-strong);
            
            .body--dark & {
                background: rgba(255, 255, 255, 0.15);
            }
        }
    }
}

.minimum-stats-modal {
    background: white;
    border-radius: 12px;
    box-shadow: 0 10px 25px rgba(0, 0, 0, 0.15);
    
    .body--dark & {
        background: var(--surface-card);
        border: 1px solid rgba(255, 255, 255, 0.1);
        box-shadow: 0 10px 25px rgba(0, 0, 0, 0.5);
    }
    
    .modal-subtitle {
        color: var(--text-secondary);
        
        .body--dark & {
            color: rgba(255, 255, 255, 0.6);
        }
    }
}

.attributes-section-title {
    font-weight: 700;
    margin-bottom: 1rem;
    color: var(--text-primary);
    font-size: 1.1rem;
    
    .body--dark & {
        color: rgba(255, 255, 255, 0.9);
    }
}

.attribute-column {
    padding: 0.25rem;
}

.attribute-label-styled {
    font-size: 0.8rem;
    color: var(--text-secondary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    padding-right: 6px;
    font-weight: 500;

    .body--dark & {
        color: rgba(255, 255, 255, 0.7);
    }
}

.attribute-value-column-styled {
    min-width: 40px;
    display: flex;
    justify-content: flex-end;
}

.attribute-badge-styled {
    cursor: pointer;
    padding: 4px 8px;
    border-radius: 6px;
    transition: all 0.2s ease;
    display: inline-block;
    min-width: 32px;
    text-align: center;
    font-weight: 700;
    line-height: 1.2;
    font-size: 0.8rem;
    color: white;
    border: 1px solid transparent;
    text-shadow: 0 1px 2px rgba(0, 0, 0, 0.1);

    &:hover {
        transform: translateY(-1px);
        box-shadow: 0 2px 6px rgba(0, 0, 0, 0.15);
        
        .body--dark & {
            box-shadow: 0 2px 6px rgba(0, 0, 0, 0.3);
        }
    }
}

.inline-attribute-input {
    width: 60px;
    
    :deep(.q-field__control) {
        height: 32px;
        padding: 0 6px;
        min-height: 32px !important;
        border-radius: 6px;
        background: var(--accent-soft);
        border: 1px solid var(--accent-soft-strong);
        
        .body--dark & {
            background: rgba(96, 165, 250, 0.08);
            border: 1px solid rgba(255, 255, 255, 0.1);
        }
    }
    
    :deep(.q-field__native) {
        font-size: 0.8rem;
        text-align: center;
        font-weight: 600;
        padding: 0;
        color: var(--text-primary);
        
        .body--dark & {
            color: rgba(255, 255, 255, 0.9);
        }
    }
    
    :deep(input[type="number"]::-webkit-inner-spin-button),
    :deep(input[type="number"]::-webkit-outer-spin-button) {
        -webkit-appearance: none;
        margin: 0;
    }
    
    :deep(input[type="number"]) {
        -moz-appearance: textfield;
    }
}

.rating-tier-6 {
    background-color: #7e57c2;
    color: white !important;
    .body--dark & {
        background-color: #9575cd;
    }
}

.rating-tier-5 {
    background-color: #26a69a;
    color: white !important;
    .body--dark & {
        background-color: #00897b;
    }
}

.rating-tier-4 {
    background-color: #66bb6a;
    color: white !important;
    .body--dark & {
        background-color: #4caf50;
    }
}

.rating-tier-3 {
    background-color: #42a5f5;
    color: white !important;
    .body--dark & {
        background-color: #2196f3;
    }
}

.rating-tier-2 {
    background-color: #ffa726;
    color: #333333 !important;
    .body--dark & {
        background-color: #fb8c00;
        color: white !important;
    }
}

.rating-tier-1 {
    background-color: #ef5350;
    color: white !important;
    .body--dark & {
        background-color: #e53935;
    }
}

.rating-na {
    background-color: #bdbdbd;
    color: #424242 !important;
    .body--dark & {
        background-color: #424242;
        color: #bdbdbd !important;
    }
}

.rating-tier-1,
.rating-tier-2,
.rating-tier-3,
.rating-tier-4,
.rating-tier-5,
.rating-tier-6,
.rating-na {
    border: none !important;
}

.body--dark .q-select .q-field__control,
.body--dark .q-input .q-field__control {
    .q-field__native,
    .q-field__input {
        color: rgba(255, 255, 255, 0.9) !important;
    }
    
    .q-field__label {
        color: rgba(255, 255, 255, 0.7) !important;
    }
}

.body--dark .q-select .q-field__append,
.body--dark .q-input .q-field__append {
    color: rgba(255, 255, 255, 0.7) !important;
}

.toggle-filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 14px;
}

.filter-card :deep(.q-btn.text-primary) {
    color: var(--accent) !important;
}
</style>
