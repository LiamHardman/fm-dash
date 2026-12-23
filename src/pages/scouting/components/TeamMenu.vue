<template>
  <button type="button" class="team-menu">
    <span>{{ summary }}</span> <u>{{ team ? 'Change' : 'Choose a team' }}</u>
    <!-- The address follows the choices made here, which would otherwise close the menu. -->
    <q-menu v-model="open" no-route-dismiss class="team-menu__popover" anchor="bottom left" self="top left" :offset="[0, 6]">
      <q-select
        v-bind="selectStyle"
        :model-value="team?.club ?? null"
        :options="shownTeams"
        label="Team"
        use-input
        fill-input
        hide-selected
        input-debounce="150"
        options-dense
        @filter="filterTeams"
        @update:model-value="chooseTeam"
      >
        <template #no-option>
          <q-item><q-item-section class="text-grey">No teams found</q-item-section></q-item>
        </template>
      </q-select>
      <q-select
        v-if="team"
        v-bind="selectStyle"
        :model-value="formation"
        :options="formations"
        label="Formation"
        emit-value
        map-options
        options-dense
        @update:model-value="$emit('update:formation', $event)"
      />
      <input ref="fileInput" type="file" accept=".html,.csv,.gz" hidden @change="onFile" />
      <q-btn
        outline
        no-caps
        label="Use a squad from another file"
        :loading="uploading"
        @click="fileInput.click()"
      />
      <q-btn v-if="fromFile" flat no-caps label="Back to this save's teams" @click="$emit('clear-file')" />
    </q-menu>
  </button>
</template>

<script>
import { computed, defineComponent, ref } from 'vue'
import { computeSquadComposition } from '../../../composables/useBestXI'
import { useSelectStyle } from '../../../composables/useSelectStyle'
import { getFormationLayout } from '../../../utils/formations'

/** Whose squad the market is compared with, and in what formation. */
export default defineComponent({
  name: 'TeamMenu',
  props: {
    team: { type: Object, default: null }, // { club, division }
    teamNames: { type: Array, required: true },
    squad: { type: Array, required: true },
    formation: { type: String, default: null },
    formationOptions: { type: Array, required: true },
    fromFile: { type: Boolean, default: false },
    uploading: { type: Boolean, default: false },
  },
  emits: ['update:team', 'update:formation', 'upload', 'clear-file'],
  setup(props, { emit }) {
    const open = ref(false)
    const fileInput = ref(null)
    const needle = ref('')

    const formations = computed(() =>
      props.formationOptions.map(({ label, value }) => {
        // Only worked out while the menu is open.
        const average = open.value
          ? computeSquadComposition(props.squad, getFormationLayout(value)).bestTeamAverageOverall
          : null
        return { value, label: average ? `${label} (average ${average})` : label }
      })
    )
    const summary = computed(() => {
      if (!props.team) return props.fromFile ? 'Squad file loaded.' : 'No team to compare with.'
      const name = props.formationOptions.find(({ value }) => value === props.formation)?.label
      return [props.team.club, name].filter(Boolean).join(', ')
    })

    const onFile = ({ target }) => {
      const [file] = target.files
      target.value = ''
      if (file) emit('upload', file)
    }

    return {
      open,
      fileInput,
      selectStyle: useSelectStyle(),
      shownTeams: computed(() =>
        props.teamNames.filter((name) => name.toLowerCase().includes(needle.value))
      ),
      filterTeams: (text, update) =>
        update(() => {
          needle.value = text.toLowerCase()
        }),
      chooseTeam: (club) => {
        if (club) emit('update:team', { club, division: '' })
      },
      formations,
      summary,
      onFile,
    }
  },
})
</script>

<style lang="scss">
// The menu is teleported out of the component, so these styles cannot be scoped.
.team-menu {
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;

  u {
    color: var(--text-primary);
    text-underline-offset: 3px;
  }

  &:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 3px;
  }

  &__popover {
    display: grid;
    gap: 12px;
    width: 340px;
    max-width: 92vw !important;
    padding: 16px;
    border: 1px solid var(--surface-border-strong);
    background: var(--surface-card);
    color: var(--text-primary);
  }
}
</style>
