<template>
    <div
        class="file-dropzone"
        :class="{
            'file-dropzone--dragging': dragging,
            'file-dropzone--disabled': disabled,
            'file-dropzone--compact': compact,
        }"
        role="button"
        :tabindex="disabled ? -1 : 0"
        :aria-disabled="disabled"
        :aria-label="`${title}. ${hint}`"
        @click="browse"
        @keydown.enter.prevent="browse"
        @keydown.space.prevent="browse"
        @dragenter.prevent="onDragEnter"
        @dragover.prevent
        @dragleave.prevent="onDragLeave"
        @drop.prevent="onDrop"
    >
        <input
            ref="input"
            type="file"
            class="file-dropzone__input"
            :accept="accept"
            tabindex="-1"
            aria-hidden="true"
            @change="onInputChange"
        />
        <div class="file-dropzone__icon-wrap">
            <q-icon :name="dragging ? 'file_download' : icon" class="file-dropzone__icon" />
        </div>
        <div class="file-dropzone__title">
            {{ dragging ? 'Drop to select this file' : title }}
        </div>
        <div class="file-dropzone__hint">{{ hint }}</div>
        <q-btn
            v-if="!compact"
            unelevated
            no-caps
            color="primary"
            :label="buttonLabel"
            icon="folder_open"
            class="file-dropzone__btn"
            :disable="disabled"
            tabindex="-1"
            @click.stop="browse"
        />
    </div>
</template>

<script>
import { defineComponent, ref } from 'vue'

/**
 * Drag-and-drop or click-to-browse file picker. Emits `select` with the
 * chosen File; the parent owns validation messaging and the selected state.
 */
export default defineComponent({
  name: 'FileDropzone',
  props: {
    accept: { type: String, default: '' },
    title: { type: String, default: 'Drag & drop your file here' },
    hint: { type: String, default: '' },
    icon: { type: String, default: 'upload_file' },
    buttonLabel: { type: String, default: 'Browse files' },
    disabled: { type: Boolean, default: false },
    compact: { type: Boolean, default: false },
    // Opt-in to the File System Access picker (Chromium, secure contexts only),
    // which can start in a well-known folder and remembers the last folder per
    // pickerId. Browsers can't open a picker at an arbitrary path, so this is the
    // closest a page can get to "open in the games folder". Elsewhere the plain
    // <input type="file"> is used.
    // pickerTypes: e.g. [{ description: 'Save', accept: { 'application/octet-stream': ['.fm'] } }]
    pickerTypes: { type: Array, default: null },
    pickerId: { type: String, default: '' },
    // 'documents' | 'desktop' | 'downloads' | ... (the spec's well-known directories)
    startIn: { type: String, default: '' },
  },
  emits: ['select'],
  setup(props, { emit }) {
    const input = ref(null)
    const dragging = ref(false)
    // dragenter/dragleave fire for every child element crossed; count depth so
    // the highlight doesn't flicker while the pointer moves over the content.
    let dragDepth = 0

    const canUseAccessPicker = () =>
      !!props.pickerTypes && typeof globalThis.showOpenFilePicker === 'function'

    const browse = async () => {
      if (props.disabled) return
      if (canUseAccessPicker()) {
        const options = { types: props.pickerTypes, multiple: false }
        if (props.pickerId) options.id = props.pickerId
        if (props.startIn) options.startIn = props.startIn
        try {
          const [handle] = await globalThis.showOpenFilePicker(options)
          emit('select', await handle.getFile())
          return
        } catch (error) {
          // The user closed the picker.
          if (error?.name === 'AbortError') return
          // Anything else (e.g. a rejected option): fall back to the plain input.
        }
      }
      input.value?.click()
    }

    const onInputChange = (event) => {
      const [file] = event.target.files || []
      if (file) emit('select', file)
      // Clear so picking the same file again still fires change.
      event.target.value = ''
    }

    const onDragEnter = () => {
      if (props.disabled) return
      dragDepth++
      dragging.value = true
    }

    const onDragLeave = () => {
      dragDepth = Math.max(0, dragDepth - 1)
      if (dragDepth === 0) dragging.value = false
    }

    const onDrop = (event) => {
      dragDepth = 0
      dragging.value = false
      if (props.disabled) return
      const [file] = event.dataTransfer?.files || []
      if (file) emit('select', file)
    }

    return { input, dragging, browse, onInputChange, onDragEnter, onDragLeave, onDrop }
  },
})
</script>

<style lang="scss" scoped>
.file-dropzone {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    gap: 0.4rem;
    padding: 2.75rem 1.5rem;
    border: 2px dashed color-mix(in srgb, var(--accent) 28%, transparent);
    border-radius: var(--radius-lg);
    background: color-mix(in srgb, var(--accent) 3%, var(--surface-card));
    cursor: pointer;
    transition: border-color 0.2s ease, background 0.2s ease, transform 0.2s ease;
    outline: none;

    &:hover,
    &:focus-visible {
        border-color: color-mix(in srgb, var(--accent) 55%, transparent);
        background: var(--accent-soft);
    }

    &:focus-visible {
        box-shadow: 0 0 0 3px var(--accent-soft-strong);
    }

    &--dragging {
        border-style: solid;
        border-color: var(--accent);
        background: var(--accent-soft-strong);
        transform: scale(1.01);

        .file-dropzone__icon-wrap {
            transform: translateY(-3px);
        }
    }

    &--disabled {
        cursor: not-allowed;
        opacity: 0.55;
        pointer-events: none;
    }

    &--compact {
        padding: 1.5rem 1rem;
    }

    &__input {
        display: none;
    }

    &__icon-wrap {
        display: grid;
        place-items: center;
        width: 64px;
        height: 64px;
        margin-bottom: 0.5rem;
        border-radius: 50%;
        background: var(--accent-soft-strong);
        transition: transform 0.2s ease;
    }

    &__icon {
        font-size: 2rem;
        color: var(--accent);
    }

    &__title {
        font-size: 1.1rem;
        font-weight: 600;
        color: var(--text-primary);
    }

    &__hint {
        font-size: 0.875rem;
        color: var(--text-secondary);
        max-width: 32rem;
    }

    &__btn {
        margin-top: 0.9rem;
        border-radius: var(--radius-sm);
        padding: 0.35rem 1.1rem;
        font-weight: 600;
    }
}

@media (max-width: 600px) {
    .file-dropzone {
        padding: 2rem 1rem;
    }
}
</style>
