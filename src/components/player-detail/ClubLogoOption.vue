<template>
    <div class="row items-center q-gutter-x-xs">
        <img
            v-if="team.logoUrl && !isMissing"
            :src="team.logoUrl"
            alt=""
            width="24"
            height="24"
            style="object-fit: contain"
            @error="isMissing = true"
        />
        <span>{{ team.name }}</span>
        <q-btn
            flat dense round size="xs" icon="check" color="positive"
            :aria-label="`Use ${team.name}`"
            :disable="disable"
            @click="$emit('select')"
        >
            <q-tooltip>Use {{ team.name }}</q-tooltip>
        </q-btn>
    </div>
</template>

<script setup>
import { ref } from 'vue'

defineProps({
  // { id, name, logoUrl }
  team: { type: Object, required: true },
  disable: { type: Boolean, default: false },
})
defineEmits(['select'])

const isMissing = ref(false)
</script>
