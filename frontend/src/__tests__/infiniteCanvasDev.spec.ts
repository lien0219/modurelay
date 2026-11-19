// @vitest-environment node
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { mkdtemp, mkdir, rename, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { createServer, type ViteDevServer } from 'vite'

describe('infinite canvas development handoff', () => {
  let workspace: string
  let canvasDist: string
  let server: ViteDevServer
  let origin: string
  const canvasHtml = '<!doctype html><div id="root">canvas fixture</div>'

  beforeAll(async () => {
    workspace = await mkdtemp(join(tmpdir(), 'modurelay-canvas-dev-'))
    const frontendRoot = join(workspace, 'frontend')
    canvasDist = join(workspace, 'third_party/infinite-canvas/web/dist')
    await mkdir(frontendRoot, { recursive: true })
    await mkdir(join(canvasDist, 'assets'), { recursive: true })
    await writeFile(join(frontendRoot, 'index.html'), '<!doctype html><div id="app">main fixture</div>')
    await writeFile(join(canvasDist, 'index.html'), canvasHtml)
    await writeFile(join(canvasDist, 'assets/app.js'), 'globalThis.canvasFixture = true;')
    await writeFile(join(canvasDist, 'assets/app.css'), '.canvas { display: grid; }')
    await writeFile(join(canvasDist, 'config.js'), 'window.CONFIG = {};')
    server = await createServer({
      configFile: resolve('vite.config.ts'),
      root: frontendRoot,
      mode: 'test',
      logLevel: 'silent',
      optimizeDeps: { noDiscovery: true, include: [] },
      server: { host: '127.0.0.1', port: 0, hmr: false, watch: null },
    })
    await server.listen()
    const address = server.httpServer!.address()
    if (!address || typeof address === 'string') throw new Error('Missing test server address')
    origin = 'http://127.0.0.1:' + address.port
  })

  afterAll(async () => {
    await server?.close()
    if (workspace) await rm(workspace, { recursive: true, force: true })
  })

  it.each(['/infinite-canvas', '/infinite-canvas/', '/infinite-canvas/canvas', '/infinite-canvas/canvas/project-1?view=fit', '/infinite-canvas/config'])('serves the separate React shell at %s', async path => {
    const response = await fetch(origin + path)
    expect(response.status).toBe(200)
    expect(response.headers.get('content-type')).toContain('text/html')
    expect(await response.text()).toBe(canvasHtml)
  })

  it.each([['assets/app.js', 'javascript', 'globalThis.canvasFixture = true;'], ['assets/app.css', 'text/css', '.canvas { display: grid; }'], ['config.js', 'javascript', 'window.CONFIG = {};']])('serves %s without falling back to the main app', async (path, type, content) => {
    const response = await fetch(origin + '/infinite-canvas/' + path + '?v=1')
    expect(response.status).toBe(200)
    expect(response.headers.get('content-type')).toContain(type)
    expect(response.headers.get('cache-control')).toBe('no-store')
    expect(await response.text()).toBe(content)
  })

  it.each(['assets/missing.js', 'icons/missing.svg', 'plugins/missing.js'])('returns a real 404 for missing static resource %s', async path => {
    const response = await fetch(origin + '/infinite-canvas/' + path)
    expect(response.status).toBe(404)
    expect(await response.text()).not.toContain('<!doctype html>')
  })

  it('supports HEAD without a body', async () => {
    const response = await fetch(origin + '/infinite-canvas/canvas', { method: 'HEAD' })
    expect(response.status).toBe(200)
    expect(Number(response.headers.get('content-length'))).toBe(Buffer.byteLength(canvasHtml))
    expect(await response.text()).toBe('')
  })

  it('does not intercept similarly named main-app routes', async () => {
    const response = await fetch(origin + '/infinite-canvas-other')
    expect(response.status).toBe(200)
    expect(await response.text()).toContain('id="app"')
  })

  it('rejects non-read requests', async () => {
    const response = await fetch(origin + '/infinite-canvas/canvas', { method: 'POST' })
    expect(response.status).toBe(405)
    expect(response.headers.get('allow')).toBe('GET, HEAD')
  })

  it('blocks encoded Windows path traversal', async () => {
    const response = await fetch(origin + '/infinite-canvas/assets/..%5c..%5csecret.txt')
    expect(response.status).toBe(400)
  })

  it('explains the missing canvas build instead of showing the main-app 404', async () => {
    await rename(join(canvasDist, 'index.html'), join(canvasDist, 'index.saved'))
    try {
      const response = await fetch(origin + '/infinite-canvas/canvas')
      expect(response.status).toBe(503)
      expect(await response.text()).toContain('bun run build')
    } finally {
      await rename(join(canvasDist, 'index.saved'), join(canvasDist, 'index.html'))
    }
  })
})
