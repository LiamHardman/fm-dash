<template>
    <q-dialog :model-value="show" persistent @hide="$emit('close')">
        <q-card class="managed-team-dialog">
            <!-- Dialog chrome: header (icon/title/close), the same convention used by
                 PlayerDetailDialog — an icon, a title, then a close
                 button, all in normal flow. -->
            <div class="dialog-chrome">
                <div class="dialog-chrome__header">
                    <q-icon name="shield" class="dialog-chrome__icon" />
                    <div class="dialog-chrome__title">Which team do you manage?</div>
                    <q-space />
                    <div class="dialog-chrome__actions">
                        <q-btn icon="close" flat round dense class="dialog-chrome__close" @click="$emit('skip')" />
                    </div>
                </div>
            </div>

            <q-card-section class="q-pt-md">
                <div class="text-caption text-grey-6 q-mb-md">
                    Used to compare players against your own squad (AI Scout Report) and to
                    start the Scouting page with your club. You can change this any time, or skip it entirely.
                </div>

                <q-select
                    filled
                    v-model="club"
                    :options="clubOptions"
                    label="Club"
                    class="q-mb-md"
                    use-input
                    hide-selected
                    fill-input
                    input-debounce="300"
                    behavior="menu"
                    @filter="filterClubOptions"
                    @update:model-value="onClubChange"
                >
                    <template v-slot:no-option>
                        <q-item><q-item-section class="text-grey">No results</q-item-section></q-item>
                    </template>
                </q-select>
                <q-select
                    filled
                    v-model="division"
                    :options="divisionOptions"
                    label="Division"
                    hint="Auto-filled from your club's players — change if it's wrong"
                />
            </q-card-section>

            <q-card-actions align="right">
                <q-btn flat label="Skip for now" @click="$emit('skip')" />
                <q-btn
                    unelevated
                    color="primary"
                    label="Save"
                    :disable="!club || !division"
                    @click="save"
                />
            </q-card-actions>
        </q-card>
    </q-dialog>
</template>

<script>
import { Notify } from 'quasar'
import { defineComponent, ref, watch } from 'vue'
import { fetchClubDivisions } from '../services/datasetPlayers'

export default defineComponent({
  name: 'ManagedTeamDialog',
  props: {
    show: { type: Boolean, default: false },
    datasetId: { type: String, default: null },
    clubs: { type: Array, default: () => [] },
    initialClub: { type: String, default: '' },
    initialDivision: { type: String, default: '' },
  },
  emits: ['close', 'skip', 'saved'],
  setup(props, { emit }) {
    const club = ref(props.initialClub || '')
    const division = ref(props.initialDivision || '')
    const clubOptions = ref(props.clubs)

    function filterClubOptions(val, update, abort) {
      if (val.length < 1 && val !== '') {
        abort()
        return
      }
      update(() => {
        const needle = val.toLowerCase()
        clubOptions.value = props.clubs.filter((c) => c.toLowerCase().indexOf(needle) > -1)
      })
    }

    // Every division any player at the chosen club plays in, most-common first — so the
    // auto-fill lands on the right value even if a club's players disagree on division
    // (data-quality edge case), while still leaving the field editable.
    const divisionOptions = ref([])
    async function loadDivisions() {
      const asked = club.value
      divisionOptions.value = []
      if (!asked || !props.datasetId) return
      try {
        const divisions = await fetchClubDivisions(props.datasetId, asked)
        if (asked === club.value) divisionOptions.value = divisions
      } catch (e) {
        console.error("[ManagedTeamDialog] failed to load the club's divisions", e)
      }
    }

    async function onClubChange() {
      const asked = club.value
      division.value = ''
      await loadDivisions()
      if (asked === club.value) division.value = divisionOptions.value[0] || ''
    }

    watch(
      () => props.show,
      (visible) => {
        if (visible) {
          club.value = props.initialClub || ''
          division.value = props.initialDivision || ''
          loadDivisions()
        }
      },
      { immediate: true }
    )

    async function save() {
      if (!club.value || !division.value) return
      try {
        const res = await fetch(`/api/managed-team/${encodeURIComponent(props.datasetId)}`, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ club: club.value, division: division.value }),
        })
        if (!res.ok) {
          const body = await res.json().catch(() => null)
          throw new Error(body?.message || `Unexpected error (${res.status}).`)
        }
        emit('saved', { club: club.value, division: division.value })
      } catch (e) {
        console.error('[ManagedTeamDialog] failed to save managed team', e)
        Notify.create({ type: 'negative', message: e.message, position: 'top' })
      }
    }

    return { club, division, divisionOptions, clubOptions, filterClubOptions, onClubChange, save }
  },
})
</script>

<style scoped>
.managed-team-dialog {
    width: 420px;
    max-width: 95vw;
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-3);
    background: var(--surface-card);
}

/* Dialog chrome: unified header convention shared with PlayerDetailDialog — icon, title, actions, close, all in normal flow. */
.dialog-chrome {
    display: flex;
    flex-direction: column;
    flex-shrink: 0;
    background: var(--surface-raised);
    border-bottom: 1px solid var(--surface-border);
}

.dialog-chrome__header {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 12px var(--density-card-padding, 16px);
}

.dialog-chrome__icon {
    font-size: 1.3rem;
    color: var(--accent);
    flex-shrink: 0;
}

.dialog-chrome__title {
    font-size: 1.1rem;
    font-weight: 600;
    color: var(--text-primary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}

.dialog-chrome__actions {
    display: flex;
    align-items: center;
    gap: 4px;
    flex-shrink: 0;
}

.dialog-chrome__close {
    transition: transform 0.15s ease;
}

.dialog-chrome__close:hover {
    transform: scale(1.08);
}
</style>
