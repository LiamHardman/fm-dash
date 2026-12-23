<template>
    <q-layout view="hHh lpR fFf">
        <q-header flat class="app-header">
            <q-toolbar class="header-toolbar">
                <q-btn
                    flat
                    round
                    icon="menu"
                    @click="toggleSidebar"
                    class="sidebar-toggle-btn"
                    aria-label="Toggle navigation"
                />
                <q-toolbar-title class="header-title">
                    <router-link to="/" class="app-title-link">
                        <span class="brand-mark"><q-icon name="sports_soccer" /></span>
                        <span class="brand-name">FM-Dash</span>
                    </router-link>
                </q-toolbar-title>

                <!-- Universal Search Component - only show when data is uploaded -->
                <div v-if="currentDatasetId" class="search-container">
                    <UniversalSearch />
                </div>
                <DatasetSwitcher />

                <q-space />

                <!-- Buy me a coffee button -->
                <div class="bmc-button-wrapper">
                    <a
                        href="https://www.buymeacoffee.com/LiamHardman"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="bmc-button"
                    >
                        <span class="bmc-text">☕ Buy me a coffee</span>
                    </a>
                </div>

                <!-- Settings button -->
                <q-btn
                    flat
                    round
                    icon="settings"
                    @click="showSettingsModal = true"
                    class="settings-btn"
                >
                    <q-tooltip>Settings</q-tooltip>
                </q-btn>

                <!-- Dark mode toggle -->
                <q-btn
                    flat
                    round
                    :icon="$q.dark.isActive ? 'light_mode' : 'dark_mode'"
                    @click="toggleDarkMode"
                    class="dark-mode-btn"
                >
                    <q-tooltip>{{ $q.dark.isActive ? 'Light Mode' : 'Dark Mode' }}</q-tooltip>
                </q-btn>
            </q-toolbar>
        </q-header>

        <!-- Persistent sidebar navigation: embedded panel above 768px (collapsible to
             an icon rail via sidebarMini), overlay drawer below it (toggled by the
             header's menu button via sidebarOpen). Replaces the old flat top-nav
             link list, which had grown to 8+ links with no room to grow further. -->
        <q-drawer
            v-model="sidebarOpen"
            show-if-above
            :mini="sidebarMini"
            :width="248"
            :mini-width="72"
            :breakpoint="SIDEBAR_BREAKPOINT"
            bordered
            class="app-sidebar"
        >
            <div class="sidebar-inner">
                <nav class="sidebar-nav" aria-label="Main navigation">
                    <!-- Nudge towards importing when nothing is loaded: most items
                         only appear once a dataset exists. -->
                    <div v-if="showEmptyPrompt" class="sidebar-empty">
                        <div class="sidebar-empty__icon"><q-icon name="upload_file" /></div>
                        <div class="sidebar-empty__title">No save loaded</div>
                        <p class="sidebar-empty__text">
                            Import a save to unlock My Team, Players, Performance and more.
                        </p>
                        <q-btn
                            unelevated
                            no-caps
                            dense
                            color="primary"
                            label="Import a save"
                            icon="save"
                            to="/save-import"
                            class="sidebar-empty__btn"
                            @click="closeOverlaySidebar"
                        />
                    </div>

                    <div
                        v-for="(group, groupIndex) in navGroups"
                        :key="group.id"
                        class="sidebar-group"
                    >
                        <div v-if="!sidebarMini" class="sidebar-group__label">{{ group.label }}</div>
                        <div v-else-if="groupIndex > 0" class="sidebar-group__divider" />
                        <q-list class="sidebar-nav-list">
                            <q-item
                                v-for="item in group.items"
                                :key="item.id"
                                clickable
                                v-ripple
                                :to="item.to"
                                :exact="item.exact"
                                active-class="sidebar-nav-item--active"
                                class="sidebar-nav-item"
                                @click="closeOverlaySidebar"
                            >
                                <q-item-section avatar class="sidebar-nav-item__icon">
                                    <q-icon :name="item.icon" />
                                    <span v-if="sidebarMini && item.badge" class="sidebar-nav-item__dot" />
                                </q-item-section>
                                <q-item-section v-if="!sidebarMini" class="sidebar-nav-item__label">
                                    {{ item.label }}
                                </q-item-section>
                                <q-item-section v-if="!sidebarMini && item.badge" side>
                                    <span class="sidebar-nav-item__badge">{{ item.badge }}</span>
                                </q-item-section>
                                <q-tooltip v-if="sidebarMini" anchor="center right" self="center left" :offset="[10, 0]">
                                    {{ item.label }}
                                </q-tooltip>
                            </q-item>
                        </q-list>
                    </div>
                </nav>

                <div class="sidebar-footer" :class="{ 'sidebar-footer--mini': sidebarMini }">
                    <q-btn
                        flat
                        dense
                        no-caps
                        icon="tune"
                        :label="sidebarMini ? '' : 'Customize'"
                        class="sidebar-footer-btn"
                        @click="showCustomizeDialog = true"
                    >
                        <q-tooltip v-if="sidebarMini">Customize navigation</q-tooltip>
                    </q-btn>
                    <q-btn
                        flat
                        dense
                        round
                        :icon="sidebarMini ? 'keyboard_double_arrow_right' : 'keyboard_double_arrow_left'"
                        class="sidebar-collapse-btn gt-xs"
                        :aria-label="sidebarMini ? 'Expand sidebar' : 'Collapse sidebar'"
                        @click="sidebarMini = !sidebarMini"
                    >
                        <q-tooltip>{{ sidebarMini ? 'Expand' : 'Collapse' }}</q-tooltip>
                    </q-btn>
                </div>
            </div>
        </q-drawer>

        <q-page-container>
            <SaveImportStatus />
            <DatasetSaveWarning />
            <CardExportBar v-if="cardExport.active" />
            <ErrorBoundary><router-view /></ErrorBoundary>
        </q-page-container>

        <!-- Settings Modal -->
        <SettingsModal v-model="showSettingsModal" />

        <!-- First Time Tutorial Modal -->
        <FirstTimeTutorialModal v-model="showTutorialModal" />

        <!-- Sidebar navigation customization (hide/reorder items) -->
        <CustomizeListDialog
            v-model="showCustomizeDialog"
            title="Customize navigation"
            hint="Reorder or hide sidebar items. Items keep to their section (Get started, Your save, Library, Help); dataset-only items stay hidden until a dataset is loaded."
            :items="allNavItemsMeta"
            :hidden-ids="uiStore.sidebarHiddenItems"
            :order-ids="uiStore.sidebarItemOrder"
            @update:hidden="uiStore.setSidebarHiddenItems"
            @update:order="uiStore.setSidebarItemOrder"
            @reset="() => { uiStore.setSidebarHiddenItems([]); uiStore.setSidebarItemOrder([]) }"
        />

        <!-- FM-Dash Chatbot — dataset-scoped, only mounted once a dataset is loaded -->
        <ChatWidget v-if="currentDatasetId" />
    </q-layout>
</template>

<script>
import { useQuasar } from 'quasar'
import { computed, defineAsyncComponent, defineComponent, onMounted, provide, ref } from 'vue'
import { useRoute } from 'vue-router'
import DatasetSaveWarning from './components/DatasetSaveWarning.vue'
import DatasetSwitcher from './components/DatasetSwitcher.vue'
import ErrorBoundary from './components/ErrorBoundary.vue'
import SaveImportStatus from './components/SaveImportStatus.vue'
import { useAnalytics } from './composables/useAnalytics'
import playerService from './services/playerService'
import { useCardExportStore } from './stores/cardExportStore'
import { usePlayerStore } from './stores/playerStore'
import { useSavedSearchStore } from './stores/savedSearchStore'
import { useShortlistStore } from './stores/shortlistStore'
import { useUiStore } from './stores/uiStore'
import { useWeightsStore } from './stores/weightsStore'
import { lazyCardExportBar } from './utils/lazyCardExportBar'
import { lazyDialog } from './utils/lazyDialog'

const NAV_SECTIONS = [
  { id: 'start', label: 'Get started' },
  { id: 'save', label: 'Your save' },
  { id: 'library', label: 'Library' },
  { id: 'help', label: 'Help' },
]

export default defineComponent({
  name: 'App',
  components: {
    // Shown only once a dataset is loaded.
    UniversalSearch: defineAsyncComponent(() => import('./components/UniversalSearch.vue')),
    ChatWidget: defineAsyncComponent(() => import('./components/ChatWidget.vue')),
    SettingsModal: lazyDialog(
      'SettingsModal',
      () => import('./components/SettingsModal.vue'),
      'modelValue'
    ),
    FirstTimeTutorialModal: lazyDialog(
      'FirstTimeTutorialModal',
      () => import('./components/FirstTimeTutorialModal.vue'),
      'modelValue'
    ),
    CustomizeListDialog: lazyDialog(
      'CustomizeListDialog',
      () => import('./components/layout/CustomizeListDialog.vue'),
      'modelValue'
    ),
    ErrorBoundary,
    DatasetSwitcher,
    SaveImportStatus,
    DatasetSaveWarning,
    // Loaded with the card renderer only when a squad card export starts.
    CardExportBar: lazyCardExportBar(),
  },
  setup() {
    const $q = useQuasar()
    const route = useRoute()
    const uiStore = useUiStore()
    const cardExport = useCardExportStore()
    const playerStore = usePlayerStore()
    const shortlistStore = useShortlistStore()
    const savedSearchStore = useSavedSearchStore()
    const weightsStore = useWeightsStore()

    // Initialize analytics with automatic page view tracking
    const _analytics = useAnalytics()

    // Settings modal state
    const showSettingsModal = ref(false)
    provide('openSettings', () => {
      showSettingsModal.value = true
    })

    // Sidebar customization dialog state
    const showCustomizeDialog = ref(false)

    // Sidebar state: sidebarOpen controls the overlay drawer below the 768px
    // breakpoint; sidebarMini controls the icon-rail collapse above it.
    const sidebarOpen = ref(false)
    const sidebarMini = ref(false)

    // Must match the q-drawer's own :breakpoint -- using Quasar's
    // $q.screen.lt.sm (600px) here instead left a 600-767px gap where the
    // drawer was already in mobile-overlay mode (only responds to
    // sidebarOpen) but this toggled sidebarMini instead, so the hamburger
    // button did nothing visible in that width range.
    const SIDEBAR_BREAKPOINT = 768

    // QDrawer's breakpoint is inclusive: at exactly 768px it's an overlay.
    const isOverlaySidebar = () => $q.screen.width <= SIDEBAR_BREAKPOINT

    const toggleSidebar = () => {
      if (isOverlaySidebar()) {
        sidebarOpen.value = !sidebarOpen.value
      } else {
        sidebarMini.value = !sidebarMini.value
      }
    }

    // Only the overlay closes after navigating. sidebarOpen also controls the
    // embedded desktop panel, so clearing it there would hide the panel with no
    // way to get it back: the menu button only toggles sidebarMini on desktop.
    const closeOverlaySidebar = () => {
      if (isOverlaySidebar()) {
        sidebarOpen.value = false
      }
    }

    // Tutorial modal state
    const showTutorialModal = computed({
      get: () => uiStore.showFirstTimeTutorial,
      set: (value) => {
        if (value) {
          uiStore.showTutorial()
        } else {
          uiStore.hideTutorial()
        }
      },
    })

    onMounted(() => {
      // Expose Quasar instance globally for the UI store
      window.$q = $q

      uiStore.initSettings() // Initialize all settings including the new rating calculation setting
      shortlistStore.load()
      savedSearchStore.load()

      weightsStore.load()
      // Re-apply the saved active weight profile to the backend -- the API's
      // in-memory weights reset to defaults on restart, but the browser's
      // choice of active profile should survive that.
      if (weightsStore.activeProfile) {
        playerService
          .updateConfig({ attributeWeights: weightsStore.activeProfile.weights })
          .catch(() => {})
      }
    })

    const currentDatasetId = computed(() => playerStore.currentDatasetId)
    const shortlistCount = computed(() => shortlistStore.activeList?.items?.length || 0)

    // Full nav metadata. requiresDataset items only render once a dataset is
    // loaded; `to` is computed per-item since Players needs the current
    // dataset id in its path.
    const allNavItemsMeta = computed(() => [
      { id: 'home', section: 'start', label: 'Home', icon: 'home', to: '/', exact: true },
      {
        id: 'save-import',
        section: 'start',
        label: 'Import Save',
        icon: 'save',
        to: '/save-import',
      },
      {
        id: 'upload',
        section: 'start',
        label: 'HTML / CSV Import',
        icon: 'upload_file',
        to: '/upload',
      },
      {
        id: 'progression',
        section: 'library',
        label: 'Progression',
        icon: 'trending_up',
        to: '/progression',
      },
      {
        id: 'saved-searches',
        section: 'library',
        label: 'Saved searches',
        icon: 'bookmarks',
        to: '/saved-searches',
      },
      { id: 'docs', section: 'help', label: 'Docs', icon: 'help_outline', to: '/docs' },
      {
        id: 'my-team',
        section: 'save',
        label: 'My Team',
        icon: 'sports_soccer',
        to: `/my-team/${currentDatasetId.value}`,
        requiresDataset: true,
      },
      {
        id: 'players',
        section: 'save',
        label: 'Players',
        icon: 'groups',
        to: currentDatasetId.value ? `/dataset/${currentDatasetId.value}` : '/save-import',
        requiresDataset: true,
      },
      {
        id: 'scouting',
        section: 'save',
        label: 'Scouting',
        icon: 'person_search',
        to: currentDatasetId.value ? `/scouting/${currentDatasetId.value}` : '/save-import',
        requiresDataset: true,
      },
      {
        id: 'performance',
        section: 'save',
        label: 'Performance',
        icon: 'leaderboard',
        to: currentDatasetId.value ? `/performance/${currentDatasetId.value}` : '/save-import',
        requiresDataset: true,
      },
      {
        id: 'nations',
        section: 'save',
        label: 'Nations',
        icon: 'flag',
        to: `/nations/${currentDatasetId.value}`,
        requiresDataset: true,
      },
      {
        id: 'teams',
        section: 'save',
        label: 'Teams',
        icon: 'shield',
        to: `/teams/${currentDatasetId.value}`,
        requiresDataset: true,
      },
      {
        id: 'leagues',
        section: 'save',
        label: 'Leagues',
        icon: 'emoji_events',
        to: `/leagues/${currentDatasetId.value}`,
        requiresDataset: true,
      },
      {
        id: 'shortlists',
        section: 'library',
        label: 'Shortlists',
        icon: 'favorite',
        to: '/shortlists',
        badge: shortlistCount.value > 0 ? shortlistCount.value : null,
      },
      {
        id: 'scouting-book',
        section: 'save',
        label: 'Scouting Book',
        icon: 'menu_book',
        to: '/scouting-book',
        requiresDataset: true,
      },
    ])

    const visibleNavItems = computed(() => {
      const hidden = new Set(uiStore.sidebarHiddenItems)
      const order = uiStore.sidebarItemOrder
      let items = allNavItemsMeta.value.filter(
        (item) => (!item.requiresDataset || currentDatasetId.value) && !hidden.has(item.id)
      )
      if (order.length) {
        items = [...items].sort((a, b) => {
          const ai = order.indexOf(a.id)
          const bi = order.indexOf(b.id)
          return (ai === -1 ? Infinity : ai) - (bi === -1 ? Infinity : bi)
        })
      }
      return items
    })

    // Items render grouped by section; the user's custom order applies within each.
    const navGroups = computed(() =>
      NAV_SECTIONS.map((section) => ({
        ...section,
        items: visibleNavItems.value.filter((item) => item.section === section.id),
      })).filter((group) => group.items.length)
    )

    const showEmptyPrompt = computed(
      () => !currentDatasetId.value && !sidebarMini.value && route.path !== '/save-import'
    )

    return {
      cardExport,
      uiStore,
      isDarkModeActive: uiStore.isDarkModeActive,
      toggleDarkMode: uiStore.toggleDarkMode,
      currentDatasetId,
      shortlistCount,
      showSettingsModal,
      showTutorialModal,
      showCustomizeDialog,
      sidebarOpen,
      sidebarMini,
      toggleSidebar,
      closeOverlaySidebar,
      SIDEBAR_BREAKPOINT,
      allNavItemsMeta,
      visibleNavItems,
      navGroups,
      showEmptyPrompt,
    }
  },
})
</script>

<style lang="scss" scoped>
.app-header {
    background: rgba(255, 255, 255, 0.96);
    backdrop-filter: blur(14px);
    box-shadow: 0 2px 16px rgba(26, 35, 126, 0.08);

    .body--dark & {
        background: rgba(16, 16, 28, 0.88);
        box-shadow: 0 2px 16px rgba(0, 0, 0, 0.35);
        backdrop-filter: blur(14px);
    }
}

.header-toolbar {
    padding: 0 1.25rem;
    min-height: 60px;
}

.sidebar-toggle-btn {
    color: var(--text-secondary);
    margin-right: 0.25rem;
}

.header-title {
    flex: 0 0 auto;
}

.app-title-link {
    text-decoration: none;
    color: var(--text-primary);
    display: flex;
    align-items: center;
    gap: 0.6rem;
    transition: opacity 0.2s ease;

    &:hover {
        opacity: 0.8;
    }
}

.brand-mark {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 9px;
    background: var(--brand-gradient);
    color: #fff;
    font-size: 1.15rem;
    box-shadow: 0 2px 8px rgba(26, 35, 126, 0.3);
}

.brand-name {
    font-size: 1.2rem;
    font-weight: 800;
    letter-spacing: -0.02em;
}

.search-container {
    margin-left: 1.5rem;
    margin-right: 1rem;
}

.dark-mode-btn {
    color: var(--text-secondary);

    &:hover {
        color: var(--accent);
        background: var(--accent-soft);
    }

    .body--dark & {
        &:hover {
            background: rgba(255, 255, 255, 0.1);
        }
    }
}

.settings-btn {
    color: var(--text-secondary);
    margin-right: 0.5rem;

    &:hover {
        color: var(--accent);
        background: var(--accent-soft);
    }

    .body--dark & {
        &:hover {
            background: rgba(255, 255, 255, 0.1);
        }
    }
}

.bmc-button-wrapper {
    margin-right: 1rem;
    display: flex;
    align-items: center;

    .bmc-button {
        background: transparent;
        border: 1.5px solid var(--accent);
        border-radius: 8px;
        height: 36px;
        display: flex;
        align-items: center;
        justify-content: center;
        padding: 0 1rem;
        text-decoration: none;
        color: var(--accent);
        font-size: 13px;
        font-weight: 500;
        transition: all 0.2s ease;
        white-space: nowrap;

        &:hover {
            background: var(--accent-soft);
            transform: translateY(-1px);
            box-shadow: 0 2px 8px var(--accent-soft-strong);
        }

        .body--dark & {
            border-color: rgba(255, 255, 255, 0.45);
            color: rgba(255, 255, 255, 0.85);

            &:hover {
                background: rgba(255, 255, 255, 0.1);
                box-shadow: 0 2px 8px rgba(0, 0, 0, 0.3);
            }
        }

        .bmc-text {
            display: flex;
            align-items: center;
            gap: 0.5rem;
        }
    }
}

// ─── Sidebar ──────────────────────────────────────────────────────────────

.app-sidebar {
    background: var(--surface-card);

    :deep(.q-drawer__content) {
        display: flex;
        flex-direction: column;
        overflow: hidden;
    }
}

.sidebar-inner {
    display: flex;
    flex-direction: column;
    height: 100%;
}

.sidebar-nav {
    flex: 1 1 auto;
    overflow-y: auto;
    overflow-x: hidden;
    padding: 0.75rem 0 0.5rem;
    scrollbar-width: thin;
}

.sidebar-group {
    & + & {
        margin-top: 0.85rem;
    }

    &__label {
        padding: 0 1.4rem 0.35rem;
        font-size: 0.7rem;
        font-weight: 700;
        letter-spacing: 0.08em;
        text-transform: uppercase;
        color: var(--text-muted);
        white-space: nowrap;
    }

    &__divider {
        height: 1px;
        margin: 0 1rem 0.6rem;
        background: var(--surface-border);
    }
}

.sidebar-nav-list {
    padding: 0;
}

.sidebar-nav-item {
    position: relative;
    min-height: 40px;
    padding: 0 0.75rem;
    margin: 0 0.6rem 2px;
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
    font-size: 0.9rem;
    font-weight: 500;
    transition: background 0.15s ease, color 0.15s ease;

    &__icon {
        position: relative;
        min-width: 0;
        padding-right: 0.8rem;

        .q-icon {
            font-size: 1.3rem;
            color: var(--text-muted);
            transition: color 0.15s ease;
        }
    }

    &__label {
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
    }

    &__badge {
        min-width: 22px;
        padding: 0.05rem 0.45rem;
        border-radius: 999px;
        font-size: 0.72rem;
        font-weight: 700;
        text-align: center;
        color: var(--accent);
        background: var(--accent-soft-strong);
    }

    &__dot {
        position: absolute;
        top: 6px;
        right: 2px;
        width: 8px;
        height: 8px;
        border-radius: 50%;
        background: var(--accent);
        box-shadow: 0 0 0 2px var(--surface-card);
    }

    // Quasar's default hover/focus overlay is a grey wash; use the accent tint.
    :deep(.q-focus-helper) {
        display: none;
    }

    &:hover {
        background: var(--surface-raised);
        color: var(--text-primary);

        .sidebar-nav-item__icon .q-icon {
            color: var(--text-primary);
        }
    }

    &--active {
        background: var(--accent-soft-strong);
        color: var(--accent);
        font-weight: 600;

        &::before {
            content: "";
            position: absolute;
            left: -0.6rem;
            top: 8px;
            bottom: 8px;
            width: 3px;
            border-radius: 0 3px 3px 0;
            background: var(--accent);
        }

        .sidebar-nav-item__icon .q-icon {
            color: var(--accent);
        }

        &:hover {
            background: var(--accent-soft-strong);
            color: var(--accent);

            .sidebar-nav-item__icon .q-icon {
                color: var(--accent);
            }
        }
    }
}

// Icon rail: centre the icons in the 72px column.
.q-drawer--mini .sidebar-nav-item {
    justify-content: center;
    padding: 0;

    .sidebar-nav-item__icon {
        padding-right: 0;
        align-items: center;
    }
}

.sidebar-empty {
    margin: 0 0.75rem 1rem;
    padding: 1rem;
    border-radius: var(--radius-md);
    border: 1px dashed color-mix(in srgb, var(--accent) 35%, transparent);
    background: var(--accent-soft);

    &__icon {
        display: grid;
        place-items: center;
        width: 34px;
        height: 34px;
        border-radius: 10px;
        margin-bottom: 0.6rem;
        background: var(--accent-soft-strong);
        color: var(--accent);
        font-size: 1.2rem;
    }

    &__title {
        font-weight: 700;
        font-size: 0.9rem;
        color: var(--text-primary);
    }

    &__text {
        margin: 0.2rem 0 0.75rem;
        font-size: 0.8rem;
        line-height: 1.4;
        color: var(--text-secondary);
    }

    &__btn {
        width: 100%;
        border-radius: var(--radius-sm);
        font-weight: 600;
        padding: 0.3rem 0;
    }
}

.sidebar-footer {
    flex: 0 0 auto;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.25rem;
    padding: 0.5rem 0.6rem;
    border-top: 1px solid var(--surface-border);

    &--mini {
        flex-direction: column;
    }
}

.sidebar-footer-btn,
.sidebar-collapse-btn {
    color: var(--text-secondary);
    border-radius: var(--radius-sm);

    &:hover {
        color: var(--text-primary);
        background: var(--surface-raised);
    }
}

.sidebar-footer-btn {
    padding: 0.25rem 0.6rem;
    font-size: 0.85rem;
}

// ─── Responsive header ───────────────────────────────────────────────────
// Ported forward from the pre-redesign top-nav's own 768px media query (see
// git history), which shrank the header's chrome on narrow viewports. The
// old rule also hid `.nav-links`/showed a `.mobile-menu-btn` -- both no
// longer exist now that nav lives entirely in the q-drawer sidebar (which
// has its own :breakpoint="768" prop) -- but the header padding/title/
// bmc-button sizing adjustments still apply since those elements are still
// in the top bar and were otherwise left un-migrated when the flat nav was
// replaced.
@media (max-width: 768px) {
    .header-toolbar {
        padding: 0 0.75rem;
        min-height: 56px;
    }

    .brand-name {
        font-size: 1.05rem;
    }

    .brand-mark {
        width: 28px;
        height: 28px;
    }

    .search-container {
        margin-left: 0.75rem;
        margin-right: 0.5rem;
    }

    .bmc-button-wrapper {
        margin-right: 0.25rem;

        .bmc-button {
            height: 32px;
            padding: 0 0.6rem;
            font-size: 12px;
        }
    }
}
</style>
