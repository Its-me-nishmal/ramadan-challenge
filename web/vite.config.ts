import { defineConfig, type Plugin } from 'vite'
import react from '@vitejs/plugin-react'
import tailwind from '@tailwindcss/vite'
import { VitePWA } from 'vite-plugin-pwa'
import { fileURLToPath } from 'node:url'

const apiTarget = process.env.VITE_API_TARGET ?? 'http://localhost:8080'

/** Preload the above-the-fold font files (hashed names are only known at build time). */
const preloadFonts = (): Plugin => ({
  name: 'rc-preload-fonts',
  apply: 'build',
  transformIndexHtml: {
    order: 'post',
    handler(_html, ctx) {
      const names = Object.keys(ctx.bundle ?? {}).filter((n) => /(inter-latin-wght-normal|noto-sans-malayalam-malayalam-wght-normal)-.*\.woff2$/.test(n))
      return names.map((n) => ({ tag: 'link', attrs: { rel: 'preload', as: 'font', type: 'font/woff2', crossorigin: '', href: `/${n}` }, injectTo: 'head' as const }))
    },
  },
})

export default defineConfig({
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: {
    proxy: {
      '/v1': { target: apiTarget, changeOrigin: false },
      '/mock': { target: apiTarget, changeOrigin: false },
      '/healthz': { target: apiTarget, changeOrigin: false },
    },
  },
  build: {
    target: 'es2022',
    chunkSizeWarningLimit: 400,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('node_modules/react-dom') || id.includes('node_modules/react/') || id.includes('node_modules/scheduler')) return 'react'
          if (id.includes('@tanstack')) return 'tanstack'
        },
      },
    },
  },
  plugins: [
    react(),
    preloadFonts(),
    tailwind(),
    VitePWA({
      registerType: 'prompt',
      injectRegister: false,
      includeAssets: ['favicon.svg', 'offline.html', 'icons/*.png'],
      manifest: {
        name: 'Ramadan Challenge',
        short_name: 'Ramadan',
        description: 'Buy a dates pack through your mahal and watch the community total grow live.',
        lang: 'ml',
        dir: 'ltr',
        id: '/',
        start_url: '/',
        scope: '/',
        display: 'standalone',
        display_override: ['standalone'],
        orientation: 'portrait',
        background_color: '#ffffff',
        theme_color: '#ffffff',
        shortcuts: [
          { name: 'Buy dates / വാങ്ങൂ', short_name: 'Buy', url: '/', icons: [{ src: '/icons/icon-192.png', sizes: '192x192', type: 'image/png' }] },
          { name: 'Poster / പോസ്റ്റർ', short_name: 'Poster', url: '/poster', icons: [{ src: '/icons/icon-192.png', sizes: '192x192', type: 'image/png' }] },
          { name: 'Volunteer / വോളന്റിയർ', short_name: 'Volunteer', url: '/volunteer', icons: [{ src: '/icons/icon-192.png', sizes: '192x192', type: 'image/png' }] },
        ],
        categories: ['shopping', 'lifestyle'],
        icons: [
          { src: '/icons/icon-192.png', sizes: '192x192', type: 'image/png', purpose: 'any' },
          { src: '/icons/icon-512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
          { src: '/icons/maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
          { src: '/favicon.svg', sizes: 'any', type: 'image/svg+xml', purpose: 'any' },
        ],
        share_target: { action: '/poster', method: 'GET', params: { title: 'title', text: 'text', url: 'url' } },
      },
      workbox: {
        globPatterns: ['**/*.{js,css,html,svg,png,woff2}'],
        globIgnores: ['**/*-(cyrillic|greek|vietnamese)*', '**/*latin-ext*', '**/*standard*', '**/*wdth*'],
        importScripts: ['/sw-cash-sync.js'],
        navigateFallback: '/index.html',
        navigateFallbackDenylist: [/^\/v1\//, /^\/mock\//, /^\/healthz/],
        cleanupOutdatedCaches: true,
        runtimeCaching: [
          {
            // campaign snapshot only (not streams, not orders)
            urlPattern: ({ url, request }) => request.method === 'GET' && /^\/v1\/campaigns\/[^/]+$/.test(url.pathname),
            handler: 'StaleWhileRevalidate',
            options: { cacheName: 'rc-campaign-snapshot', expiration: { maxEntries: 20, maxAgeSeconds: 86400 }, cacheableResponse: { statuses: [200] } },
          },
          {
            urlPattern: ({ url }) => /^\/v1\/refs\/[^/]+$/.test(url.pathname),
            handler: 'StaleWhileRevalidate',
            options: { cacheName: 'rc-refs', expiration: { maxEntries: 30, maxAgeSeconds: 86400 * 7 } },
          },
        ],
      },
    }),
  ],
})
