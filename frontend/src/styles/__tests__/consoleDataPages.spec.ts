import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { describe, expect, it } from 'vitest'

const directory = dirname(fileURLToPath(import.meta.url))
const source = readFileSync(resolve(directory, '../console-data-pages.css'), 'utf8')

describe('console data column menu selection', () => {
  it('keeps selected columns visually quiet while retaining a semantic accent', () => {
    const marker = "html.mr-console-theme .console-data-column-option[aria-pressed='true'] {"
    const start = source.indexOf(marker)
    const end = source.indexOf('}', start)
    const selectedRule = start >= 0 && end > start ? source.slice(start, end) : ''

    expect(selectedRule).toContain('background: transparent;')
    expect(selectedRule).toContain('box-shadow: inset 3px 0 0 var(--color-primary);')
    expect(selectedRule).toContain('font-weight: 600;')
  })
})
