<template>
    <!-- Dataset-aware home: the marketing hero is a first-time/no-dataset
         conversion page; once a dataset is loaded it hands off to the
         dashboard. -->
    <DashboardHome v-if="currentDatasetId" />
    <q-page v-else class="landing-page">
        <!-- ── Hero ─────────────────────────────────────────────────────── -->
        <section class="hero">
            <div class="hero__glow" aria-hidden="true" />
            <div class="hero__inner">
                <div class="hero__copy">
                    <div class="hero__eyebrow">
                        <span class="hero__eyebrow-dot" />
                        Built for Football Manager 27 · Free &amp; open source
                    </div>
                    <h1 class="hero__title">
                        Know every player
                        <span class="hero__title-accent">in your save.</span>
                    </h1>
                    <p class="hero__subtitle">
                        Import your FM27 save and get exact attributes, role ratings and scouting tools for every
                        player in the game, from your own squad to the next wonderkid.
                    </p>
                    <div class="hero__actions">
                        <q-btn
                            unelevated
                            no-caps
                            size="lg"
                            class="hero__cta"
                            icon="save"
                            label="Import your save"
                            @click="navigateToSaveImport"
                        />
                        <q-btn
                            flat
                            no-caps
                            size="lg"
                            class="hero__ghost"
                            icon="play_circle_outline"
                            label="Try the demo"
                            :loading="demoLoading"
                            @click="navigateToDemo"
                        />
                    </div>
                    <ul class="hero__trust">
                        <li><q-icon name="lock" /> Your save never leaves your device</li>
                        <li><q-icon name="person_off" /> No account needed</li>
                        <li>
                            <q-icon name="code" />
                            <a href="https://github.com/LiamHardman/fm-dash" target="_blank" rel="noopener noreferrer">Open source on GitHub</a>
                        </li>
                    </ul>
                </div>

                <!-- How it works -->
                <div class="how-card" aria-labelledby="how-title">
                    <div class="how-card__header">
                        <h2 id="how-title" class="how-card__title">How it works</h2>
                        <span class="how-card__time"><q-icon name="bolt" /> No export needed</span>
                    </div>
                    <ol class="how-card__steps">
                        <li v-for="(step, i) in steps" :key="step.title" class="how-step">
                            <span class="how-step__num">{{ i + 1 }}</span>
                            <div class="how-step__text">
                                <div class="how-step__title">{{ step.title }}</div>
                                <div class="how-step__desc">{{ step.desc }}</div>
                            </div>
                            <q-icon :name="step.icon" class="how-step__icon" />
                        </li>
                    </ol>
                    <q-btn
                        unelevated
                        no-caps
                        color="primary"
                        class="how-card__btn"
                        icon-right="arrow_forward"
                        label="Get started"
                        @click="navigateToSaveImport"
                    />
                </div>
            </div>
        </section>

        <!-- ── Features ─────────────────────────────────────────────────── -->
        <section class="section">
            <div class="section__inner">
                <div class="section__head">
                    <span class="section__kicker">What you get</span>
                    <h2 class="section__title">A complete FM27 analysis suite</h2>
                    <p class="section__subtitle">Everything you'd want from a scouting department, without the fog.</p>
                </div>
                <div class="feature-grid">
                    <article v-for="feature in features" :key="feature.name" class="feature-card">
                        <div class="feature-card__icon" :class="`feature-card__icon--${feature.tone}`">
                            <q-icon :name="feature.icon" />
                        </div>
                        <h3 class="feature-card__name">{{ feature.name }}</h3>
                        <p class="feature-card__desc">{{ feature.description }}</p>
                    </article>
                </div>
            </div>
        </section>

        <!-- ── Import options ───────────────────────────────────────────── -->
        <section class="section section--alt">
            <div class="section__inner">
                <div class="section__head">
                    <span class="section__kicker">Getting your data in</span>
                    <h2 class="section__title">Two ways to import</h2>
                </div>
                <div class="import-options">
                    <article class="import-option import-option--recommended">
                        <span class="import-option__badge">Recommended</span>
                        <div class="import-option__icon"><q-icon name="save" /></div>
                        <h3 class="import-option__title">Import your save file</h3>
                        <p class="import-option__desc">Drop in your <code>.fm</code> save and FM-Dash reads it directly.</p>
                        <ul class="import-option__list">
                            <li><q-icon name="check" /> Every player in the database</li>
                            <li><q-icon name="check" /> Exact attributes and hidden personality</li>
                            <li><q-icon name="check" /> No mods, views or exports needed</li>
                        </ul>
                        <q-btn unelevated no-caps color="primary" label="Import a save" icon="save" to="/save-import" />
                    </article>
                    <article class="import-option">
                        <div class="import-option__icon"><q-icon name="upload_file" /></div>
                        <h3 class="import-option__title">Upload an HTML / CSV export</h3>
                        <p class="import-option__desc">Print a player list from FM's scouting screen using our search view.</p>
                        <ul class="import-option__list">
                            <li><q-icon name="check" /> Choose exactly which players to include</li>
                            <li><q-icon name="check" /> Uses the attributes your scouts can see</li>
                            <li><q-icon name="check" /> Needs the FM Dash Search View</li>
                        </ul>
                        <q-btn outline no-caps color="primary" label="Upload an export" icon="upload_file" to="/upload" />
                    </article>
                </div>
            </div>
        </section>

        <footer class="landing-footer">
            FM-Dash is a free, open-source fan project and isn't affiliated with Sports Interactive or SEGA.
        </footer>
    </q-page>
</template>

<script>
import { computed, defineComponent, ref } from 'vue'
import { useRouter } from 'vue-router'
import DashboardHome from '@/components/dashboard/DashboardHome.vue'
import { usePlayerStore } from '@/stores/playerStore'
import { findDemoRoute } from '@/utils/demoDataset'

const STEPS = [
  {
    title: 'Find your save',
    desc: 'The .fm file in FM27’s games folder',
    icon: 'folder_open',
  },
  {
    title: 'Drop it into FM-Dash',
    desc: 'It’s read in your browser, never uploaded',
    icon: 'file_download',
  },
  {
    title: 'Explore your squad',
    desc: 'My Team opens first, the rest follows',
    icon: 'insights',
  },
]

const FEATURES = [
  {
    name: 'Player search',
    icon: 'manage_search',
    tone: 'indigo',
    description: 'Filter by position, role, age, value, stats and more.',
  },
  {
    name: 'Scouting tools',
    icon: 'stars',
    tone: 'amber',
    description: 'Find wonderkids, bargains and upgrades for your XI.',
  },
  {
    name: 'My Team',
    icon: 'sports_soccer',
    tone: 'green',
    description: 'See your squad’s strengths, depth and best line-up.',
  },
  {
    name: 'Top performers',
    icon: 'leaderboard',
    tone: 'blue',
    description: 'Who leads in passes, dribbles and other per-90 stats.',
  },
  {
    name: 'Nations & leagues',
    icon: 'public',
    tone: 'teal',
    description: 'Scout national teams and browse every competition.',
  },
  {
    name: 'Shortlists & wishlist',
    icon: 'favorite',
    tone: 'rose',
    description: 'Save and track players across all your datasets.',
  },
  {
    name: 'Progression',
    icon: 'trending_up',
    tone: 'violet',
    description: 'Follow how players develop from season to season.',
  },
  {
    name: 'Player cards',
    icon: 'style',
    tone: 'orange',
    description: 'Turn your stars into shareable trading cards.',
  },
]

export default defineComponent({
  name: 'LandingPage',
  components: { DashboardHome },
  setup() {
    const router = useRouter()
    const playerStore = usePlayerStore()
    const currentDatasetId = computed(() => playerStore.currentDatasetId)

    const navigateToSaveImport = () => router.push('/save-import')
    const demoLoading = ref(false)
    const navigateToDemo = async () => {
      demoLoading.value = true
      try {
        await router.push((await findDemoRoute()) ?? '/upload?demo=true')
      } finally {
        demoLoading.value = false
      }
    }

    return {
      currentDatasetId,
      steps: STEPS,
      features: FEATURES,
      navigateToSaveImport,
      demoLoading,
      navigateToDemo,
    }
  },
})
</script>

<style lang="scss" scoped>
@keyframes riseIn {
    from { opacity: 0; transform: translateY(14px); }
    to   { opacity: 1; transform: translateY(0); }
}

@keyframes glowDrift {
    0%, 100% { transform: translate(0, 0) scale(1); }
    50%      { transform: translate(-40px, 30px) scale(1.08); }
}

.landing-page {
    background: var(--surface-page);
}

// ── Hero ─────────────────────────────────────────────────────────────────

.hero {
    position: relative;
    overflow: hidden;
    background: var(--brand-gradient);
    color: var(--text-on-brand);
    padding: 5rem var(--page-gutter) 5.5rem;

    // Subtle pitch-grid texture
    &::before {
        content: "";
        position: absolute;
        inset: 0;
        background-image:
            linear-gradient(rgba(255, 255, 255, 0.04) 1px, transparent 1px),
            linear-gradient(90deg, rgba(255, 255, 255, 0.04) 1px, transparent 1px);
        background-size: 48px 48px;
        mask-image: radial-gradient(ellipse at 70% 40%, #000 20%, transparent 75%);
        pointer-events: none;
    }

    .body--dark & {
        background: linear-gradient(135deg, #0b1024 0%, #131a3f 55%, #1a237e 140%);
    }

    &__glow {
        position: absolute;
        width: 620px;
        height: 620px;
        right: -120px;
        top: -200px;
        border-radius: 50%;
        background: radial-gradient(circle, rgba(129, 140, 248, 0.35) 0%, transparent 65%);
        animation: glowDrift 16s ease-in-out infinite;
        pointer-events: none;
    }

    &__inner {
        position: relative;
        z-index: 1;
        max-width: 1200px;
        margin: 0 auto;
        display: grid;
        grid-template-columns: minmax(0, 1.15fr) minmax(0, 0.85fr);
        gap: 4rem;
        align-items: center;
    }

    &__copy {
        animation: riseIn 0.6s cubic-bezier(0.22, 1, 0.36, 1) both;
    }

    &__eyebrow {
        display: inline-flex;
        align-items: center;
        gap: 0.5rem;
        padding: 0.35rem 0.85rem;
        border-radius: 999px;
        background: rgba(255, 255, 255, 0.1);
        border: 1px solid rgba(255, 255, 255, 0.16);
        font-size: 0.8rem;
        font-weight: 500;
        color: rgba(255, 255, 255, 0.9);
        margin-bottom: 1.5rem;
    }

    &__eyebrow-dot {
        width: 7px;
        height: 7px;
        border-radius: 50%;
        background: #4ade80;
        box-shadow: 0 0 0 3px rgba(74, 222, 128, 0.25);
    }

    &__title {
        margin: 0 0 1.25rem;
        font-size: clamp(2.3rem, 4.6vw, 3.6rem);
        font-weight: 800;
        line-height: 1.05;
        letter-spacing: -0.03em;
    }

    &__title-accent {
        display: block;
        background: linear-gradient(90deg, #c7d2fe 0%, #a5b4fc 45%, #93c5fd 100%);
        -webkit-background-clip: text;
        background-clip: text;
        -webkit-text-fill-color: transparent;
    }

    &__subtitle {
        margin: 0 0 2rem;
        max-width: 34rem;
        font-size: 1.125rem;
        line-height: 1.6;
        color: rgba(255, 255, 255, 0.78);
    }

    &__actions {
        display: flex;
        flex-wrap: wrap;
        gap: 0.75rem;
        margin-bottom: 2rem;
    }

    &__cta {
        background: #fff;
        color: var(--brand);
        font-weight: 700;
        border-radius: var(--radius-md);
        padding: 0.35rem 1.4rem;
        box-shadow: 0 10px 30px rgba(0, 0, 0, 0.25);
        transition: transform 0.2s ease, box-shadow 0.2s ease;

        &:hover {
            transform: translateY(-2px);
            box-shadow: 0 14px 34px rgba(0, 0, 0, 0.3);
        }
    }

    &__ghost {
        color: #fff;
        font-weight: 600;
        border-radius: var(--radius-md);
        padding: 0.35rem 1.1rem;
        border: 1px solid rgba(255, 255, 255, 0.28);

        &:hover {
            background: rgba(255, 255, 255, 0.08);
        }
    }

    &__trust {
        list-style: none;
        margin: 0;
        padding: 0;
        display: flex;
        flex-wrap: wrap;
        gap: 0.5rem 1.5rem;
        font-size: 0.85rem;
        color: rgba(255, 255, 255, 0.7);

        li {
            display: inline-flex;
            align-items: center;
            gap: 0.4rem;
        }

        .q-icon {
            font-size: 1rem;
            color: #a5b4fc;
        }

        a {
            color: inherit;
            text-decoration: underline;
            text-underline-offset: 3px;
            text-decoration-color: rgba(255, 255, 255, 0.35);

            &:hover {
                color: #fff;
            }
        }
    }
}

// ── How it works card ────────────────────────────────────────────────────

.how-card {
    background: var(--surface-card);
    color: var(--text-primary);
    border-radius: 20px;
    padding: 1.5rem;
    box-shadow: 0 24px 60px rgba(8, 12, 40, 0.35);
    border: 1px solid var(--surface-border);
    animation: riseIn 0.7s cubic-bezier(0.22, 1, 0.36, 1) 0.12s both;

    &__header {
        display: flex;
        align-items: center;
        justify-content: space-between;
        margin-bottom: 1rem;
    }

    &__title {
        margin: 0;
        font-size: 1.1rem;
        font-weight: 700;
    }

    &__time {
        display: inline-flex;
        align-items: center;
        gap: 0.2rem;
        font-size: 0.78rem;
        font-weight: 600;
        color: var(--accent);
        background: var(--accent-soft);
        border-radius: 999px;
        padding: 0.2rem 0.6rem;
    }

    &__steps {
        list-style: none;
        margin: 0 0 1.25rem;
        padding: 0;
        display: grid;
        gap: 0.6rem;
    }

    &__btn {
        width: 100%;
        border-radius: var(--radius-md);
        padding: 0.55rem;
        font-weight: 600;
    }
}

.how-step {
    display: flex;
    align-items: center;
    gap: 0.9rem;
    padding: 0.85rem;
    border-radius: var(--radius-md);
    background: var(--surface-raised);
    border: 1px solid var(--surface-border);

    &__num {
        display: grid;
        place-items: center;
        flex-shrink: 0;
        width: 32px;
        height: 32px;
        border-radius: 10px;
        background: var(--accent);
        color: #fff;
        font-weight: 700;
        font-size: 0.9rem;
    }

    &__text {
        flex: 1;
        min-width: 0;
    }

    &__title {
        font-weight: 600;
        font-size: 0.95rem;
    }

    &__desc {
        font-size: 0.82rem;
        color: var(--text-secondary);
    }

    &__icon {
        font-size: 1.3rem;
        color: var(--text-muted);
    }
}

// ── Sections ─────────────────────────────────────────────────────────────

.section {
    padding: 4.5rem var(--page-gutter);

    &--alt {
        background: var(--surface-card);
        border-top: 1px solid var(--surface-border);
        border-bottom: 1px solid var(--surface-border);
    }

    &__inner {
        max-width: 1200px;
        margin: 0 auto;
    }

    &__head {
        text-align: center;
        margin-bottom: 2.5rem;
    }

    &__kicker {
        font-size: 0.78rem;
        font-weight: 700;
        text-transform: uppercase;
        letter-spacing: 0.08em;
        color: var(--accent);
    }

    &__title {
        margin: 0.4rem 0 0.5rem;
        font-size: clamp(1.6rem, 3vw, 2.1rem);
        font-weight: 800;
        letter-spacing: -0.02em;
        color: var(--text-primary);
    }

    &__subtitle {
        margin: 0;
        color: var(--text-secondary);
        font-size: 1rem;
    }
}

.feature-grid {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 1rem;
}

.feature-card {
    background: var(--surface-card);
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-lg);
    padding: 1.35rem;
    box-shadow: var(--shadow-1);

    &__icon {
        --tone: #4f46e5;
        display: grid;
        place-items: center;
        width: 42px;
        height: 42px;
        border-radius: 12px;
        margin-bottom: 0.9rem;
        font-size: 1.35rem;
        color: var(--tone);
        background: color-mix(in srgb, var(--tone) 12%, transparent);

        &--indigo { --tone: #4f46e5; }
        &--amber  { --tone: #d97706; }
        &--green  { --tone: #16a34a; }
        &--blue   { --tone: #2563eb; }
        &--teal   { --tone: #0d9488; }
        &--rose   { --tone: #e11d48; }
        &--violet { --tone: #7c3aed; }
        &--orange { --tone: #ea580c; }

        .body--dark & {
            background: color-mix(in srgb, var(--tone) 22%, transparent);
            color: color-mix(in srgb, var(--tone) 60%, white);
        }
    }

    &__name {
        margin: 0 0 0.3rem;
        font-size: 1rem;
        font-weight: 700;
        color: var(--text-primary);
    }

    &__desc {
        margin: 0;
        font-size: 0.875rem;
        line-height: 1.5;
        color: var(--text-secondary);
    }
}

// ── Import options ───────────────────────────────────────────────────────

.import-options {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 1.25rem;
    max-width: 900px;
    margin: 0 auto;
}

.import-option {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    background: var(--surface-raised);
    border: 1px solid var(--surface-border);
    border-radius: var(--radius-lg);
    padding: 1.5rem;

    &--recommended {
        background: var(--surface-card);
        border: 2px solid color-mix(in srgb, var(--accent) 45%, transparent);
        box-shadow: var(--shadow-2);
    }

    &__badge {
        position: absolute;
        top: 1.25rem;
        right: 1.25rem;
        font-size: 0.72rem;
        font-weight: 700;
        text-transform: uppercase;
        letter-spacing: 0.05em;
        color: var(--accent);
        background: var(--accent-soft-strong);
        padding: 0.2rem 0.6rem;
        border-radius: 999px;
    }

    &__icon {
        display: grid;
        place-items: center;
        width: 44px;
        height: 44px;
        border-radius: 12px;
        background: var(--accent-soft-strong);
        color: var(--accent);
        font-size: 1.4rem;
        margin-bottom: 1rem;
    }

    &__title {
        margin: 0 0 0.35rem;
        font-size: 1.15rem;
        font-weight: 700;
        color: var(--text-primary);
    }

    &__desc {
        margin: 0 0 1rem;
        font-size: 0.9rem;
        color: var(--text-secondary);

        code {
            font-size: 0.85em;
            padding: 0.05rem 0.3rem;
            border-radius: 4px;
            background: var(--surface-raised);
            border: 1px solid var(--surface-border);
            color: var(--text-primary);
        }
    }

    &__list {
        list-style: none;
        margin: 0 0 1.5rem;
        padding: 0;
        display: grid;
        gap: 0.45rem;
        flex: 1;

        li {
            display: flex;
            align-items: center;
            gap: 0.5rem;
            font-size: 0.875rem;
            color: var(--text-primary);
        }

        .q-icon {
            color: #16a34a;
            font-size: 1.05rem;
        }
    }

    .q-btn {
        border-radius: var(--radius-sm);
        font-weight: 600;
    }
}

.landing-footer {
    text-align: center;
    padding: 2rem var(--page-gutter);
    font-size: 0.8rem;
    color: var(--text-muted);
}

// ── Responsive ───────────────────────────────────────────────────────────

@media (max-width: 1100px) {
    .feature-grid {
        grid-template-columns: repeat(2, 1fr);
    }
}

@media (max-width: 960px) {
    .hero {
        padding: 3.5rem var(--page-gutter) 4rem;

        &__inner {
            grid-template-columns: 1fr;
            gap: 2.5rem;
        }
    }

    .how-card {
        max-width: 560px;
    }
}

@media (max-width: 700px) {
    .hero {
        padding: 2.5rem var(--page-gutter-sm) 3rem;

        &__subtitle {
            font-size: 1rem;
        }

        &__actions .q-btn {
            flex: 1 1 100%;
        }
    }

    .section {
        padding: 3rem var(--page-gutter-sm);
    }

    .feature-grid,
    .import-options {
        grid-template-columns: 1fr;
    }
}
</style>
