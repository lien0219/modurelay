import { afterEach, describe, expect, it } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import ResourceRichContent from '../ResourceRichContent.vue'

enableAutoUnmount(afterEach)

describe('ResourceRichContent', () => {
  it('preserves readable formatting and safe links while removing executable content and attributes', () => {
    const wrapper = mount(ResourceRichContent, { props: {
      content: '<p class="custom" id="payload" style="position:fixed" data-state="bad" onclick="alert(1)"><strong>Useful guidance</strong></p><script>alert(1)</script><iframe src="https://example.com"></iframe><img src=x onerror="alert(1)"><a href="javascript:alert(1)">Unsafe link</a><a href="https://docs.example.com/guide" target="_blank" rel="noopener noreferrer">Documentation</a>',
    } })
    expect(wrapper.get('p strong').text()).toBe('Useful guidance')
    expect(wrapper.findAll('script, iframe, img, [onclick], [onerror], [style], [data-state], #payload, .custom')).toHaveLength(0)
    const links = wrapper.findAll('a')
    expect(links[0].attributes('href')).toBeUndefined()
    expect(links[1].attributes('href')).toBe('https://docs.example.com/guide')
    expect(links[1].attributes('target')).toBe('_blank')
    expect(links[1].attributes('rel')).toBe('noopener noreferrer')
  })

  it('renders plain-text comparisons and line breaks without interpreting them as HTML', () => {
    const wrapper = mount(ResourceRichContent, { props: { content: '2 < 3 & 5 > 4\n"quoted" and \'literal\'' } })
    expect(wrapper.element.textContent).toBe('2 < 3 & 5 > 4"quoted" and \'literal\'')
    expect(wrapper.findAll('br')).toHaveLength(1)
    expect(wrapper.html()).toContain('&lt;')
    expect(wrapper.html()).toContain('&amp;')
  })

  it('sanitizes updated content and clears previous content when the next value is empty', async () => {
    const wrapper = mount(ResourceRichContent, { props: { content: '<p>Initial post</p>' } })
    await wrapper.setProps({ content: '<blockquote onmouseover="alert(1)"><em>Updated comment</em></blockquote><a href="data:text/html,script">Blocked URL</a>' })
    expect(wrapper.get('blockquote em').text()).toBe('Updated comment')
    expect(wrapper.text()).not.toContain('Initial post')
    expect(wrapper.find('[onmouseover]').exists()).toBe(false)
    expect(wrapper.get('a').attributes('href')).toBeUndefined()
    await wrapper.setProps({ content: '   ' })
    expect(wrapper.text()).toBe('')
    expect(wrapper.element.children).toHaveLength(0)
  })

  it('renders a safe plain-text preview without nested links or formatting elements', async () => {
    const wrapper = mount(ResourceRichContent, { props: {
      content: '<p>First paragraph</p><p>Use <code>relay()</code> and <a href="https://docs.example.com">documentation</a></p><script>hiddenScript()</script><p onclick="alert(1)">Last line<br>Next line</p>',
      preview: true,
    } })
    expect(wrapper.text()).toBe('First paragraph Use relay() and documentation Last line Next line')
    expect(wrapper.findAll('a, code, p, script, [onclick]')).toHaveLength(0)
    expect(wrapper.text()).not.toContain('hiddenScript')
    await wrapper.setProps({ preview: false })
    expect(wrapper.get('code').text()).toBe('relay()')
    expect(wrapper.get('a').attributes('href')).toBe('https://docs.example.com')
    expect(wrapper.find('script').exists()).toBe(false)
  })
})
