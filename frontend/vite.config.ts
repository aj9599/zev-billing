import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import { VitePWA } from 'vite-plugin-pwa'
import { readFileSync } from 'node:fs'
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
          // The mein-zev.ch gateway handles these itself (login/logout).
          navigateFallbackDenylist: [/^\/__mein-zev\//],
          // Cache API calls. Tenant portal data is never cached, so nothing of
          // one tenant stays on a shared device after logout.
          runtimeCaching: [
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