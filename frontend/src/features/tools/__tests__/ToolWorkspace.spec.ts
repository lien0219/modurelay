import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import en from '@/i18n/locales/en/tools'
import zh from '@/i18n/locales/zh/tools'
import { TOOL_REGISTRY, type ToolId } from '../registry'
import ToolWorkspace from '../ToolWorkspace.vue'

const state = vi.hoisted(() => ({
  locale: 'en' as 'en' | 'zh',
  showSuccess: vi.fn(),
  generateTotp: vi.fn(),
  qrData: vi.fn(),
  qrSvg: vi.fn(),
}))
const originalClipboard = Object.getOwnPropertyDescriptor(navigator, 'clipboard')

function translate(key: string): string {
  const messages = state.locale === 'zh' ? zh : en
  const message = key.split('.').reduce<unknown>((value, part) => (
    value && typeof value === 'object' ? (value as Record<string, unknown>)[part] : undefined
  ), messages)
  return typeof message === 'string' ? message : key
}

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: translate }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: state.showSuccess }) }))
vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span />' } }))
vi.mock('@/components/common/Select.vue', () => ({
  default: {
    props: ['modelValue', 'options'],
    emits: ['update:modelValue'],
    template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option></select>',
  },
}))
vi.mock('../core', async () => ({
  ...await vi.importActual<typeof import('../core')>('../core'),
  generateTotp: state.generateTotp,
}))
vi.mock('qrcode', () => ({ toDataURL: state.qrData, toString: state.qrSvg }))

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.clearAllTimers()
  vi.useRealTimers()
  if (originalClipboard) Object.defineProperty(navigator, 'clipboard', originalClipboard)
  else Reflect.deleteProperty(navigator, 'clipboard')
})
beforeEach(() => {
  state.locale = 'en'
  state.showSuccess.mockReset()
  state.generateTotp.mockReset().mockResolvedValue({
    code: '123456', remainingSeconds: 20, counter: 1, algorithm: 'SHA-1', digits: 6, period: 30,
  })
  state.qrData.mockReset().mockResolvedValue('data:image/png;base64,cXItZml4dHVyZQ==')
  state.qrSvg.mockReset().mockResolvedValue('<svg xmlns="http://www.w3.org/2000/svg"><path /></svg>')
})

function mountTool(tool: ToolId, locale: 'en' | 'zh' = 'en') {
  state.locale = locale
  return mount(ToolWorkspace, { props: { tool }, attachTo: document.body })
}
type Wrapper = ReturnType<typeof mountTool>

function inputButton(wrapper: Wrapper, key: string) {
  const button = wrapper.get('.tool-panel--input').findAll('button').find(item => item.text() === translate(key))
  expect(button, 'Missing input action: ' + key).toBeDefined()
  return button!
}
function outputButton(wrapper: Wrapper, key: string) {
  const button = wrapper.get('.tool-panel--output').findAll('button').find(item => item.text() === translate(key))
  expect(button, 'Missing output action: ' + key).toBeDefined()
  return button!
}
async function run(wrapper: Wrapper) {
  await wrapper.get('form.tool-panel--input').trigger('submit')
  await flushPromises()
}

describe('tool workspace presentation and local interactions', () => {
  describe.each(['en', 'zh'] as const)('%s catalog tools', (locale) => {
    it.each(TOOL_REGISTRY.filter(tool => tool.id !== 'doodle').map(tool => [tool.id, tool] as const))('%s preserves its title, description, local privacy information, fields and output panel', (_id, tool) => {
      const wrapper = mountTool(tool.id, locale)
      expect(wrapper.get('h1').text()).toBe(translate(tool.titleKey))
      expect(wrapper.text()).toContain(translate(tool.descriptionKey))
      expect(wrapper.text()).toContain(translate('tools.categories.' + tool.category))
      expect(wrapper.text()).toContain(translate('tools.workspace.localBadge'))
      expect(wrapper.text()).toContain(translate('tools.workspace.privacyBadge'))
      expect(wrapper.text()).toContain(translate('tools.workspace.privacyBanner'))
      const form = wrapper.get('form.tool-panel--input')
      expect(form.findAll('input, textarea, select').length).toBeGreaterThan(0)
      expect(form.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
      expect(wrapper.get('.tool-panel--output').text()).toContain(translate('tools.workspace.emptyTitle'))
      expect(wrapper.find('.tool-empty').exists()).toBe(true)
      expect(wrapper.text()).toContain(translate('tools.workspace.guideTitle'))
      expect(wrapper.text()).not.toContain('tools.workspace.')
    })
  })

  it('formats local JSON through the form, exposes output actions, reports errors and resets the workspace', async () => {
    const wrapper = mountTool('json')
    await wrapper.get('textarea').setValue('{"message":"local value","count":2}')
    await run(wrapper)
    expect(wrapper.get('.tool-output').text()).toContain('"message": "local value"')
    expect(wrapper.find('.tool-empty').exists()).toBe(false)
    expect(outputButton(wrapper, 'tools.workspace.copy').exists()).toBe(true)
    expect(outputButton(wrapper, 'tools.workspace.download').exists()).toBe(true)
    await wrapper.get('textarea').setValue('{"broken":}')
    await run(wrapper)
    expect(wrapper.get('[role="alert"]').text().length).toBeGreaterThan(0)
    expect(wrapper.find('.tool-output').exists()).toBe(false)
    await inputButton(wrapper, 'tools.workspace.reset').trigger('click')
    expect(wrapper.get<HTMLTextAreaElement>('textarea').element.value).toBe('')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('.tool-empty').exists()).toBe(true)
  })

  it('queries local JSON with the supported JSONPath selectors', async () => {
    const wrapper = mountTool('json-path' as ToolId)
    expect(wrapper.findAll('textarea')).toHaveLength(1)
    await wrapper.get('textarea').setValue('{"items":[{"name":"Ada"},{"name":"Lin"}]}')
    await wrapper.get('[data-testid="json-path-expression"]').setValue('$.items[*].name')
    await run(wrapper)
    expect(JSON.parse(wrapper.get('.tool-output').text())).toEqual(['Ada', 'Lin'])
  })

  it('converts local JSON records to escaped CSV', async () => {
    const wrapper = mountTool('json-to-csv' as ToolId)
    expect(wrapper.findAll('textarea')).toHaveLength(1)
    await wrapper.get('textarea').setValue(JSON.stringify([{ name: 'Ada', note: 'hello, "world"' }]))
    await run(wrapper)
    expect(wrapper.get('.tool-output').text()).toBe('name,note\r\nAda,"hello, ""world"""')
  })

  it('switches an encoding operation using the visible select without changing the local text', async () => {
    const wrapper = mountTool('base64')
    await wrapper.get('textarea').setValue('Hello')
    await run(wrapper)
    const encoded = wrapper.get('.tool-output').text()
    await wrapper.get('select').setValue('decode')
    await wrapper.get('textarea').setValue(encoded)
    await run(wrapper)
    expect(wrapper.get('.tool-output').text()).toBe('Hello')
  })

  it.each([
    ['timestamp', '0'],
    ['ip-cidr', '2001:db8::/64'],
  ] as const)('%s presents all structured fields and copies the unchanged complete JSON', async (tool, input) => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    const wrapper = mountTool(tool)
    await wrapper.get('input.tool-input').setValue(input)
    await run(wrapper)
    const raw = wrapper.get('.tool-raw-output .tool-output').text()
    const result = JSON.parse(raw) as Record<string, unknown>
    const fields = wrapper.findAll('.tool-result-fields > div')
    expect(fields).toHaveLength(Object.keys(result).length)
    if (tool === 'timestamp') {
      expect(wrapper.get('.tool-result-fields').text()).toContain('1970-01-01T00:00:00.000Z')
      const seconds = fields.find(field => field.get('dt').text() === translate('tools.workspace.seconds'))
      expect(seconds?.get('dd').text()).toBe('0')
      expect(result).toHaveProperty('milliseconds', 0)
      expect(result).toHaveProperty('local')
      expect(result).toHaveProperty('utc')
    } else {
      const range = fields.find(field => field.get('dt').text() === translate('tools.workspace.addressRange'))
      expect(range?.get('dd').text()).toContain('2001:db8::')
      expect(range?.get('dd').text()).toContain('2001:db8::ffff:ffff:ffff:ffff')
      expect(wrapper.get('.tool-result-fields').text()).toContain('18446744073709551616')
      expect(result).toHaveProperty('addressRange')
    }
    await outputButton(wrapper, 'tools.workspace.copy').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(raw)
  })

  it.each(['api-builder', 'curl-converter'] as const)('%s offers four expandable code languages without truncating copy or download', async (tool) => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    const downloads: string[] = []
    let downloadedBlob: Blob | undefined
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      downloads.push(this.download)
    })
    class DownloadURL extends URL {
      static createObjectURL = vi.fn((object: Blob | MediaSource) => {
        if (object instanceof Blob) downloadedBlob = object
        return 'blob:snippet-download'
      })
      static revokeObjectURL = vi.fn()
    }
    vi.stubGlobal('URL', DownloadURL)
    const fetchRequest = vi.fn()
    vi.stubGlobal('fetch', fetchRequest)
    const wrapper = mountTool(tool)
    if (tool === 'api-builder') {
      await wrapper.get('input[type="url"]').setValue('https://example.test/api')
    } else {
      await wrapper.get('textarea').setValue('curl -X POST https://example.test/api -H "Content-Type: application/json" -d \'{"message":"local input"}\'')
    }
    await run(wrapper)
    const raw = wrapper.get('.tool-raw-output .tool-output').text()
    const result = JSON.parse(raw) as Record<string, string>
    expect(Object.keys(result)).toEqual(['curl', 'fetch', 'python', 'go'])
    const disclosures = wrapper.findAll<HTMLDetailsElement>('.tool-snippets details')
    expect(disclosures).toHaveLength(4)
    expect(disclosures[0].element.open).toBe(true)
    for (const [index, key] of ['curl', 'fetch', 'python', 'go'].entries()) {
      const disclosure = disclosures[index]
      if (index > 0) {
        expect(disclosure.element.open).toBe(false)
        await disclosure.get('summary').trigger('click')
        expect(disclosure.element.open).toBe(true)
      }
      expect(disclosure.get('pre').text()).toBe(result[key])
    }
    await outputButton(wrapper, 'tools.workspace.copy').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(raw)
    await outputButton(wrapper, 'tools.workspace.download').trigger('click')
    expect(downloads).toEqual([tool + '-output.txt'])
    expect(downloadedBlob).toBeInstanceOf(Blob)
    const downloadText = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(String(reader.result))
      reader.onerror = () => reject(reader.error)
      reader.readAsText(downloadedBlob!)
    })
    expect(downloadText).toBe(raw)
    await new Promise(resolve => window.setTimeout(resolve, 0))
    expect(DownloadURL.revokeObjectURL).toHaveBeenCalledWith('blob:snippet-download')
    expect(fetchRequest).not.toHaveBeenCalled()
  })

  it.each(['totp', 'hmac', 'jwt'] as const)('%s sensitive input is hidden initially and after reset', async (tool) => {
    const wrapper = mountTool(tool)
    const sensitive = wrapper.get<HTMLInputElement>('input[type="password"]')
    expect(sensitive.attributes('autocomplete')).toBe('off')
    await sensitive.setValue('sensitive-local-value')
    await wrapper.get('button[aria-label="' + translate('tools.workspace.showValue') + '"]').trigger('click')
    expect(wrapper.find('input[type="password"]').exists()).toBe(false)
    expect(wrapper.get('button[aria-label="' + translate('tools.workspace.hideValue') + '"]').exists()).toBe(true)
    await inputButton(wrapper, 'tools.workspace.reset').trigger('click')
    expect(wrapper.get<HTMLInputElement>('input[type="password"]').element.value).toBe('')
  })

  it('gives the JWT sensitive field a native associated label', () => {
    const wrapper = mountTool('jwt')
    const control = wrapper.get<HTMLInputElement>('input[type="password"]').element
    expect(Array.from(control.labels ?? []).map(label => label.textContent).join(' ')).toContain(translate('tools.workspace.jwt'))
  })

  it('displays TOTP metadata and stops its automatic refresh when switching tools', async () => {
    vi.useFakeTimers()
    const wrapper = mountTool('totp')
    await wrapper.get('input').setValue('otpauth://totp/Example:alice%40example.test?secret=JBSWY3DPEHPK3PXP&issuer=Example')
    await run(wrapper)
    const result = wrapper.get('.tool-totp-result')
    expect(result.text()).toContain('123456')
    expect(result.text()).toContain('Example')
    expect(result.text()).toContain('alice@example.test')
    expect(state.generateTotp).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1000)
    expect(state.generateTotp).toHaveBeenCalledTimes(2)
    await wrapper.setProps({ tool: 'json' })
    expect(wrapper.find('.tool-totp-result').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(2000)
    expect(state.generateTotp).toHaveBeenCalledTimes(2)
  })

  it('does not restart TOTP refresh after an in-flight initial calculation is unmounted', async () => {
    vi.useFakeTimers()
    let complete!: (value: { code: string; remainingSeconds: number; algorithm: string; digits: number; period: number }) => void
    state.generateTotp.mockReturnValueOnce(new Promise(resolve => { complete = resolve }))
    const wrapper = mountTool('totp')
    await wrapper.get('input').setValue('JBSWY3DPEHPK3PXP')
    await wrapper.get('form').trigger('submit')
    wrapper.unmount()
    complete({ code: '654321', remainingSeconds: 20, algorithm: 'SHA-1', digits: 6, period: 30 })
    await flushPromises()
    await vi.advanceTimersByTimeAsync(3000)
    expect(state.generateTotp).toHaveBeenCalledTimes(1)
  })

  it('previews Markdown after a short debounce and keeps unsafe markup out of the rendered DOM', async () => {
    vi.useFakeTimers()
    const wrapper = mountTool('markdown')
    await wrapper.get('textarea').setValue('# Local preview\n\n**Readable text**\n\n<script>alert("unsafe")</script>\n[bad](javascript:alert(1))')
    expect(wrapper.find('.tool-markdown').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(120)
    const preview = wrapper.get('.tool-markdown')
    expect(preview.get('h1').text()).toBe('Local preview')
    expect(preview.get('strong').text()).toBe('Readable text')
    expect(preview.find('script').exists()).toBe(false)
    expect(preview.find('a[href^="javascript:"]').exists()).toBe(false)
    await wrapper.get('textarea').setValue('')
    expect(wrapper.find('.tool-markdown').exists()).toBe(false)
    expect(wrapper.find('.tool-empty').exists()).toBe(true)
  })

  it('generates a local QR result and provides PNG and SVG download actions', async () => {
    vi.useFakeTimers()
    const downloads: { filename: string; href: string }[] = []
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      downloads.push({ filename: this.download, href: this.href })
    })
    const createUrl = vi.fn().mockReturnValue('blob:qr-test')
    const revokeUrl = vi.fn()
    class DownloadURL extends URL {
      static createObjectURL = createUrl
      static revokeObjectURL = revokeUrl
    }
    vi.stubGlobal('URL', DownloadURL)
    const wrapper = mountTool('qrcode')
    await wrapper.get('textarea').setValue('https://example.test/local')
    await run(wrapper)
    expect(state.qrData).toHaveBeenCalledWith('https://example.test/local', { width: 256, errorCorrectionLevel: 'M' })
    expect(wrapper.get('img.tool-qr').attributes('src')).toBe('data:image/png;base64,cXItZml4dHVyZQ==')
    expect(wrapper.get('img.tool-qr').attributes('alt')).toBe(translate('tools.workspace.generatedQr'))
    expect(wrapper.find('.tool-empty').exists()).toBe(false)
    await outputButton(wrapper, 'tools.workspace.downloadPng').trigger('click')
    await outputButton(wrapper, 'tools.workspace.downloadSvg').trigger('click')
    expect(downloads).toEqual([
      { filename: 'qrcode.png', href: 'data:image/png;base64,cXItZml4dHVyZQ==' },
      { filename: 'qrcode.svg', href: 'blob:qr-test' },
    ])
    await vi.advanceTimersByTimeAsync(0)
    expect(revokeUrl).toHaveBeenCalledWith('blob:qr-test')
    await wrapper.setProps({ tool: 'json' })
    expect(wrapper.find('img.tool-qr').exists()).toBe(false)
    expect(wrapper.find('.tool-empty').exists()).toBe(true)
  })

  it('disables repeat QR submissions while generation is pending', async () => {
    let complete!: (value: string) => void
    state.qrData.mockReturnValueOnce(new Promise<string>(resolve => { complete = resolve }))
    const wrapper = mountTool('qrcode')
    await wrapper.get('textarea').setValue('https://example.test/local')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[role="status"]').text()).toContain(translate('tools.workspace.running'))
    await wrapper.get('form').trigger('submit')
    expect(state.qrData).toHaveBeenCalledTimes(1)
    complete('data:image/png;base64,cGVuZGluZw==')
    await flushPromises()
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('img.tool-qr').attributes('src')).toBe('data:image/png;base64,cGVuZGluZw==')
  })

  it('keeps an old asynchronous QR result out of a newly selected tool', async () => {
    let complete!: (value: string) => void
    state.qrData.mockReturnValueOnce(new Promise<string>(resolve => { complete = resolve }))
    const wrapper = mountTool('qrcode')
    await wrapper.get('textarea').setValue('https://example.test/previous')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.setProps({ tool: 'json' })
    complete('data:image/png;base64,cHJldmlvdXM=')
    await flushPromises()
    expect(wrapper.find('img.tool-qr').exists()).toBe(false)
    expect(wrapper.find('.tool-empty').exists()).toBe(true)
  })

  it('ignores an old async failure after a new tool has already produced a result', async () => {
    let fail!: (cause: Error) => void
    state.qrData.mockReturnValueOnce(new Promise<string>((_resolve, reject) => { fail = reject }))
    const wrapper = mountTool('qrcode')
    await wrapper.get('textarea').setValue('https://example.test/previous')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.setProps({ tool: 'json' })
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
    await wrapper.get('textarea').setValue('{"current":true}')
    await run(wrapper)
    fail(new Error('Previous QR failed'))
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.get('.tool-output').text()).toContain('"current": true')
  })

  it('keeps the new pending operation disabled when an older reset operation finishes', async () => {
    let first!: (value: string) => void
    let second!: (value: string) => void
    state.qrData.mockReturnValueOnce(new Promise<string>(resolve => { first = resolve }))
      .mockReturnValueOnce(new Promise<string>(resolve => { second = resolve }))
    const wrapper = mountTool('qrcode')
    await wrapper.get('textarea').setValue('previous value')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await inputButton(wrapper, 'tools.workspace.reset').trigger('click')
    await wrapper.get('textarea').setValue('current value')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    first('data:image/png;base64,cHJldmlvdXM=')
    await flushPromises()
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('img.tool-qr').exists()).toBe(false)
    second('data:image/png;base64,Y3VycmVudA==')
    await flushPromises()
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('img.tool-qr').attributes('src')).toBe('data:image/png;base64,Y3VycmVudA==')
  })

  it('clears results, field values and changed operation when the selected tool changes', async () => {
    const wrapper = mountTool('json')
    await wrapper.get('select').setValue('minify')
    await wrapper.get('textarea').setValue('{"previous":"sensitive value"}')
    await run(wrapper)
    expect(wrapper.find('.tool-output').exists()).toBe(true)
    await wrapper.setProps({ tool: 'url' })
    expect(wrapper.get('h1').text()).toBe(translate('tools.url.title'))
    expect(wrapper.get<HTMLTextAreaElement>('textarea').element.value).toBe('')
    expect(wrapper.get<HTMLSelectElement>('select').element.value).toBe('encode')
    expect(wrapper.find('.tool-output').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('sensitive value')
    expect(wrapper.find('.tool-empty').exists()).toBe(true)
  })

  it('copies a displayed local result and keeps a failed clipboard operation understandable', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    const wrapper = mountTool('json')
    await wrapper.get('textarea').setValue('{"value":1}')
    await run(wrapper)
    await outputButton(wrapper, 'tools.workspace.copy').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(wrapper.get('.tool-output').text())
    expect(state.showSuccess).toHaveBeenCalledWith(translate('tools.workspace.copied'))
    expect(outputButton(wrapper, 'tools.workspace.copied').exists()).toBe(true)
    writeText.mockRejectedValueOnce(new Error('Clipboard blocked'))
    await outputButton(wrapper, 'tools.workspace.copied').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toBe(translate('tools.workspace.copyFailed'))
    expect(wrapper.find('.tool-output').exists()).toBe(true)
  })

  it.each(['resolve', 'reject'] as const)('ignores a clipboard %s after switching to another tool', async (outcome) => {
    let complete!: () => void
    let fail!: (cause: Error) => void
    const writeText = vi.fn().mockReturnValueOnce(new Promise<void>((resolve, reject) => {
      complete = resolve
      fail = reject
    }))
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    const wrapper = mountTool('json')
    await wrapper.get('textarea').setValue('{"previous":true}')
    await run(wrapper)
    await outputButton(wrapper, 'tools.workspace.copy').trigger('click')
    await wrapper.setProps({ tool: 'url' })
    if (outcome === 'resolve') complete()
    else fail(new Error('Previous copy failed'))
    await flushPromises()
    expect(state.showSuccess).not.toHaveBeenCalled()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.find('.tool-empty').exists()).toBe(true)
  })

  it('releases copy feedback timers when resetting and unmounting', async () => {
    vi.useFakeTimers()
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: vi.fn().mockResolvedValue(undefined) } })
    const wrapper = mountTool('json')
    await wrapper.get('textarea').setValue('{"first":1}')
    await run(wrapper)
    await outputButton(wrapper, 'tools.workspace.copy').trigger('click')
    await flushPromises()
    expect(vi.getTimerCount()).toBe(1)
    await inputButton(wrapper, 'tools.workspace.reset').trigger('click')
    expect(vi.getTimerCount()).toBe(0)
    await wrapper.get('textarea').setValue('{"second":2}')
    await run(wrapper)
    await outputButton(wrapper, 'tools.workspace.copy').trigger('click')
    await flushPromises()
    expect(vi.getTimerCount()).toBe(1)
    wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
  })

  it('generates API code with a concealed token and does not send a network request', async () => {
    const fetchRequest = vi.fn()
    vi.stubGlobal('fetch', fetchRequest)
    const wrapper = mountTool('api-builder')
    await wrapper.get('input[type="url"]').setValue('https://example.test/api')
    const auth = wrapper.findAll('label.tool-field').find(field => field.text().startsWith(translate('tools.workspace.authorization')))
    expect(auth).toBeDefined()
    await auth!.get('select').setValue('bearer')
    await wrapper.get('input[type="password"]').setValue('local-test-token')
    await run(wrapper)
    expect(wrapper.get('.tool-output').text()).toContain('Bearer local-test-token')
    expect(wrapper.get('.tool-output').text()).toContain('https://example.test/api')
    expect(wrapper.get('input[type="password"]').exists()).toBe(true)
    expect(fetchRequest).not.toHaveBeenCalled()
  })

  it.each([
    ['jwt', 'tools.notices.jwt'],
    ['api-builder', 'tools.notices.request'],
    ['curl-converter', 'tools.notices.curl'],
    ['regex', 'tools.notices.regex'],
  ] as const)('%s retains its specific safety and capability explanation', (tool, key) => {
    const wrapper = mountTool(tool)
    expect(wrapper.get('[role="note"]').text()).toBe(translate(key))
  })
})
