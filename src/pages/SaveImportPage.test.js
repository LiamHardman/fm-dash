import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { QBtnToggle, Quasar } from 'quasar'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import FileDropzone from '../components/layout/FileDropzone.vue'
import { useSaveImportStore } from '../stores/saveImportStore'
import SaveImportPage from './SaveImportPage.vue'

vi.mock('../services/playerService.js', () => ({
  default: { getConfig: vi.fn().mockResolvedValue({ datasetRetentionDays: 14 }) },
}))

const file = (name) => new File(['x'], name)

async function mountPage() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/:rest(.*)*', name: 'save-import', component: { template: '<div />' } }],
  })
  await router.push('/save-import')
  const wrapper = mount(SaveImportPage, {
    global: {
      plugins: [[Quasar, {}], router],
      components: { QBtnToggle },
      stubs: { QPage: { template: '<div><slot /></div>' } },
    },
  })
  await flushPromises()
  return wrapper
}

describe('SaveImportPage', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('shows the selected .fm save ready to import', async () => {
    const wrapper = await mountPage()
    wrapper.findComponent(FileDropzone).vm.$emit('select', file('Career.fm'))
    await flushPromises()

    expect(wrapper.find('.selected-file__name').text()).toBe('Career.fm')
    expect(wrapper.findComponent(FileDropzone).exists()).toBe(false)
  })

  it('points HTML / CSV exports to the other import page', async () => {
    const wrapper = await mountPage()
    wrapper.findComponent(FileDropzone).vm.$emit('select', file('players.html'))
    await flushPromises()

    const notice = wrapper.find('.notice--warning')
    expect(notice.text()).toContain('exported player list')
    expect(notice.find('a').attributes('href')).toBe('/upload')
    expect(wrapper.find('.selected-file').exists()).toBe(false)
  })

  it('rejects other files without offering the export page', async () => {
    const wrapper = await mountPage()
    wrapper.findComponent(FileDropzone).vm.$emit('select', file('photo.png'))
    await flushPromises()

    const notice = wrapper.find('.notice--warning')
    expect(notice.text()).toContain('isn’t a Football Manager save')
    expect(notice.find('a').exists()).toBe(false)
  })

  it('starts the import with the chosen file', async () => {
    const wrapper = await mountPage()
    const store = useSaveImportStore()
    store.start = vi.fn()
    const save = file('Career.fm')
    wrapper.findComponent(FileDropzone).vm.$emit('select', save)
    await flushPromises()

    await wrapper.find('.selected-file__import').trigger('click')
    expect(store.start).toHaveBeenCalledWith(save, expect.anything(), {
      topPercent: 100,
      careerScope: 'all',
    })
  })

  it('imports the chosen share of players and careers, without naming potential', async () => {
    const wrapper = await mountPage()
    const store = useSaveImportStore()
    store.start = vi.fn()
    wrapper.findComponent(FileDropzone).vm.$emit('select', file('Career.fm'))
    await flushPromises()
    expect(wrapper.find('.import-options__note').exists()).toBe(false)

    const choose = (label) =>
      wrapper
        .findAll('.import-options [label]')
        .find((button) => button.attributes('label') === label)
        .trigger('click')
    await choose('Best 25%')
    await choose('My team only')
    expect(wrapper.findAll('.import-options__note')).toHaveLength(2)
    expect(wrapper.text()).not.toMatch(/potential/i)

    await wrapper.find('.selected-file__import').trigger('click')
    expect(store.start).toHaveBeenCalledWith(expect.anything(), expect.anything(), {
      topPercent: 25,
      careerScope: 'team',
    })
  })

  it('shows the retention period from the server config', async () => {
    const wrapper = await mountPage()
    expect(wrapper.text()).toContain('after 14 days')
  })
})

describe('SaveImportPage save locations', () => {
  beforeEach(() => setActivePinia(createPinia()))
  afterEach(() => vi.unstubAllGlobals())

  const labels = (wrapper) =>
    wrapper.findAll('.save-path__label').map((l) => l.text().replace('Your system', '').trim())

  it('lists and tags the Mac path first on a Mac', async () => {
    vi.stubGlobal('navigator', { platform: 'MacIntel' })
    const wrapper = await mountPage()
    expect(labels(wrapper)[0]).toBe('Mac')
    expect(wrapper.findAll('.save-path--yours')).toHaveLength(1)
    expect(wrapper.find('.paste-tip').text()).toContain('⌘')
  })

  it('tags both Windows paths and starts the picker in Documents on Windows', async () => {
    vi.stubGlobal('navigator', { platform: 'Win32' })
    const wrapper = await mountPage()
    expect(labels(wrapper)).toEqual(['Windows', 'Windows (cloud saves)', 'Mac'])
    expect(wrapper.findAll('.save-path--yours')).toHaveLength(2)
    expect(wrapper.findComponent(FileDropzone).props('startIn')).toBe('documents')
  })

  it('gives paths that paste without a username', async () => {
    const wrapper = await mountPage()
    const paths = wrapper.findAll('.save-path__value').map((p) => p.text())
    expect(paths.some((p) => p.includes('<'))).toBe(false)
  })
})

describe('FileDropzone', () => {
  afterEach(() => vi.unstubAllGlobals())

  const pickerTypes = [{ description: 'Save', accept: { 'application/octet-stream': ['.fm'] } }]

  it('uses the File System Access picker when offered, with its start folder and id', async () => {
    const picked = file('Career.fm')
    const showOpenFilePicker = vi.fn().mockResolvedValue([{ getFile: async () => picked }])
    vi.stubGlobal('showOpenFilePicker', showOpenFilePicker)
    const wrapper = mount(FileDropzone, {
      props: { pickerTypes, pickerId: 'fm-dash-save', startIn: 'documents' },
      global: { plugins: [[Quasar, {}]] },
    })
    const click = vi.spyOn(wrapper.find('input').element, 'click')

    await wrapper.trigger('click')
    await flushPromises()

    expect(showOpenFilePicker).toHaveBeenCalledWith({
      types: pickerTypes,
      multiple: false,
      id: 'fm-dash-save',
      startIn: 'documents',
    })
    expect(wrapper.emitted('select')).toEqual([[picked]])
    expect(click).not.toHaveBeenCalled()
  })

  it('does nothing when the picker is closed', async () => {
    const abort = Object.assign(new Error('closed'), { name: 'AbortError' })
    vi.stubGlobal('showOpenFilePicker', vi.fn().mockRejectedValue(abort))
    const wrapper = mount(FileDropzone, {
      props: { pickerTypes },
      global: { plugins: [[Quasar, {}]] },
    })
    const click = vi.spyOn(wrapper.find('input').element, 'click')

    await wrapper.trigger('click')
    await flushPromises()

    expect(wrapper.emitted('select')).toBeUndefined()
    expect(click).not.toHaveBeenCalled()
  })

  it('falls back to the plain file input without the picker API', async () => {
    vi.stubGlobal('showOpenFilePicker', undefined)
    const wrapper = mount(FileDropzone, {
      props: { pickerTypes },
      global: { plugins: [[Quasar, {}]] },
    })
    const click = vi.spyOn(wrapper.find('input').element, 'click')

    await wrapper.trigger('click')
    await flushPromises()

    expect(click).toHaveBeenCalled()
  })

  it('emits the dropped file', async () => {
    const wrapper = mount(FileDropzone, { global: { plugins: [[Quasar, {}]] } })
    const dropped = file('Career.fm')
    await wrapper.trigger('drop', { dataTransfer: { files: [dropped] } })
    expect(wrapper.emitted('select')).toEqual([[dropped]])
  })

  it('ignores drops while disabled', async () => {
    const wrapper = mount(FileDropzone, {
      props: { disabled: true },
      global: { plugins: [[Quasar, {}]] },
    })
    await wrapper.trigger('drop', { dataTransfer: { files: [file('Career.fm')] } })
    expect(wrapper.emitted('select')).toBeUndefined()
  })
})
