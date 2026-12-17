import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import { VitePWA } from 'vite-plugin-pwa'
import { readFileSync, readdirSync, statSync, unlinkSync } from 'node:fs'
import { join } from 'node:path'
import type { Plugin } from 'vite'

// Writes /version.json with the id of this build. The app compares it with
// the id baked into its scripts and reloads itself after an update
// (src/utils/autoUpdate.ts), so nobody has to clear the browser cache.
function versionFile(buildId: string): Plugin {
  return {
    name: 'zev-version-file',
    apply: 'build',
    generateBundle() {
      this.emitFile({
        type: 'asset',
        fileName: 'version.json',
        source: JSON.stringify({ build: buildId }) + '\n',
      })
    },
  }
}

// Files of the current build, filled in while bundling. The service worker
// only stores these, not the older files kept by keepOldAssets().
const currentFiles = new Set<string>()

// Keeps the scripts of earlier builds for a while instead of wiping dist/.
// A browser that still shows the old page after an update (it kept the old
// index.html, or the app was open in another tab) can then still load its
// scripts, starts, sees the new version and reloads itself. Without this the
// old page asks for deleted files and stays black until the cache is cleared.
const KEEP_OLD_ASSETS_DAYS = 14

function keepOldAssets(): Plugin {
  let outDir = 'dist'
  return {
    name: 'zev-keep-old-assets',
    apply: 'build',
    configResolved(config) {
      outDir = config.build.outDir
    },
    generateBundle(_options, bundle) {
      currentFiles.clear()
      for (const name of Object.keys(bundle)) currentFiles.add(name)
    },
    writeBundle() {
      const dir = join(outDir, 'assets')
      const cutoff = Date.now() - KEEP_OLD_ASSETS_DAYS * 24 * 60 * 60 * 1000
      let names: string[] = []
      try { names = readdirSync(dir) } catch { return }
      for (const name of names) {
        if (currentFiles.has(`assets/${name}`)) continue
        const file = join(dir, name)
        try {
          if (statSync(file).mtimeMs < cutoff) unlinkSync(file)
        } catch { /* ignore */ }
      }
    },
  }
}

function appVersion(): string {
  try {
    return readFileSync(new URL('../VERSION', import.meta.url), 'utf8').trim()
  } catch {
    return '0.0.0'
  }
}

export default defineConfig(({ mode, command }) => {
  // Load env file based on `mode` in the current working directory.
  // Set the third parameter to '' to load all env regardless of the `VITE_` prefix.
  const env = loadEnv(mode, process.cwd(), '')
  
  // Get backend port from environment or use default
  const backendPort = env.BACKEND_PORT || env.VITE_BACKEND_PORT || '8080'
  
  const buildId = command === 'build' ? `${appVersion()}-${Date.now()}` : 'dev'

  return {
    define: {
      __APP_BUILD_ID__: JSON.stringify(buildId),
    },
    plugins: [
      react(),
      versionFile(buildId),
      keepOldAssets(),
      VitePWA({
        registerType: 'autoUpdate',
        includeAssets: ['favicon.svg', 'apple-touch-icon-180x180.png'],
        manifest: {
          id: '/',
          name: 'ZEV Billing',
          short_name: 'ZEV Billing',
          description: 'ZEV Building Energy Management and Billing System',
          lang: 'de',
          // Same dark petrol as the mobile header, so the phone's status bar
          // blends into the app when it runs from the home screen.
          theme_color: '#08343e',
          background_color: '#f5f5f5',
          display: 'standalone',
          // Not locked to portrait: charts are easier to read turned sideways.
          orientation: 'any',
          scope: '/',
          start_url: '/',
          icons: [
            {
              src: 'pwa-64x64.png',
              sizes: '64x64',
              type: 'image/png'
            },
            {
              src: 'pwa-192x192.png',
              sizes: '192x192',
              type: 'image/png'
            },
            {
              src: 'pwa-512x512.png',
              sizes: '512x512',
              type: 'image/png',
              purpose: 'any'
            },
            {
              src: 'maskable-icon-512x512.png',
              sizes: '512x512',
              type: 'image/png',
              purpose: 'maskable'
            }
          ]
        },
        workbox: {
          // Only this build's files, not the older ones kept in dist/assets.
          manifestTransforms: [
            async (entries) => ({
              manifest: entries.filter(e => e.url !== 'index.html' && (!e.url.startsWith('assets/') || currentFiles.has(e.url))),
              warnings: [],
            }),
          ],
          // Push notifications from mein-zev.ch (public/push-handler.js).
          importScripts: ['push-handler.js'],
          // The page itself always comes from the Pi when it can be reached,
          // so an update shows up at once without clearing website data.
          // index.html is not precached; the stored copy is only for offline.
          navigateFallback: null,
          // Cache API calls. Tenant portal data is never cached, so nothing of
          // one tenant stays on a shared device after logout.
          runtimeCaching: [
            {
              // The mein-zev.ch gateway handles /__mein-zev/ itself (login/logout).
              urlPattern: ({ request, url }) => request.mode === 'navigate' && !url.pathname.startsWith('/__mein-zev/'),
              handler: 'NetworkFirst',
              options: {
                cacheName: 'pages',
                networkTimeoutSeconds: 5,
                expiration: { maxEntries: 10 },
                cacheableResponse: { statuses: [200] }
              }
            },
            {
              urlPattern: /^https:\/\/.*\/api\/(?!portal\/).*/i,
              handler: 'NetworkFirst',
              options: {
                cacheName: 'api-cache',
                expiration: {
                  maxEntries: 50,
                  maxAgeSeconds: 60 * 60 // 1 hour
                },
                cacheableResponse: {
                  statuses: [0, 200]
                }
              }
            }
          ]
        }
      })
    ],
    build: {
      // Old scripts stay so pages still open on the old version keep working;
      // keepOldAssets() removes them after two weeks.
      emptyOutDir: false,
      rollupOptions: {
        output: {
          // Libraries in their own chunks: they rarely change, so browsers
          // keep them cached across app updates.
          manualChunks: {
            react: ['react', 'react-dom', 'react-router-dom'],
            recharts: ['recharts'],
          },
        },
      },
    },
    server: {
      host: '0.0.0.0',  // Listen on all network interfaces
      port: 5173,
      proxy: {
        '/api': {
          target: `http://localhost:${backendPort}`,
          changeOrigin: true,
        }
      }
    },
    preview: {
      host: '0.0.0.0',  // Also for production preview
      port: 4173
    }
  }
})