import { readFile, realpath } from 'node:fs/promises'
import { extname, isAbsolute, relative, resolve, sep } from 'node:path'
import type { Plugin } from 'vite'

const prefix = '/infinite-canvas'
const contentTypes: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.webp': 'image/webp',
  '.ico': 'image/x-icon',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
  '.wasm': 'application/wasm',
}

function isStaticPath(path: string): boolean {
  return ['assets/', 'icons/', 'plugins/'].some(namespace => path.startsWith(namespace))
    || path === 'config.js' || path === 'logo.svg'
}

/** Keep the standalone React app out of the main Vue SPA's history fallback. */
export function infiniteCanvasDev(): Plugin {
  return {
    name: 'infinite-canvas-dev',
    apply: 'serve',
    configureServer(server) {
      const dist = resolve(server.config.root, '../third_party/infinite-canvas/web/dist')
      // Register before Vite's HTML fallback. No extra server or API proxy is needed.
      server.middlewares.use(async (req, res, next) => {
        const pathname = (req.url || '/').split('?')[0]
        if (pathname !== prefix && !pathname.startsWith(prefix + '/')) return next()

        res.setHeader('Cache-Control', 'no-store')
        res.setHeader('X-Content-Type-Options', 'nosniff')
        if (req.method !== 'GET' && req.method !== 'HEAD') {
          res.statusCode = 405
          res.setHeader('Allow', 'GET, HEAD')
          res.end()
          return
        }

        let path: string
        try {
          path = decodeURIComponent(pathname.slice(prefix.length)).replace(/^[/]+/, '')
        } catch {
          res.statusCode = 400
          res.end()
          return
        }
        if (path.includes(String.fromCharCode(92)) || path.includes(String.fromCharCode(0)) || path.split('/').some(part => part === '..' || part === '.')) {
          res.statusCode = 400
          res.end()
          return
        }

        const staticRequest = isStaticPath(path)
        const filename = staticRequest ? path : 'index.html'
        try {
          // realpath also prevents an asset symlink from escaping the build directory.
          const root = await realpath(dist)
          const file = await realpath(resolve(root, filename))
          const offset = relative(root, file)
          if (offset === '..' || offset.startsWith('..' + sep) || isAbsolute(offset)) {
            res.statusCode = 404
            res.end()
            return
          }
          const content = await readFile(file)
          res.setHeader('Content-Type', contentTypes[extname(file).toLowerCase()] || 'application/octet-stream')
          res.setHeader('Content-Length', content.byteLength)
          res.end(req.method === 'HEAD' ? undefined : content)
        } catch (error) {
          const code = (error as NodeJS.ErrnoException).code
          if (code !== 'ENOENT' && code !== 'ENOTDIR' && code !== 'EISDIR') return next(error)
          res.statusCode = staticRequest ? 404 : 503
          res.setHeader('Content-Type', 'text/plain; charset=utf-8')
          const message = staticRequest ? 'Canvas asset not found.'
            : 'Infinite Canvas has not been built. In third_party/infinite-canvas/web, run bun install --frozen-lockfile, set VITE_MODURELAY_INTEGRATION=true and run bun run build, then refresh.'
          res.end(req.method === 'HEAD' ? undefined : message)
        }
      })
    },
  }
}
