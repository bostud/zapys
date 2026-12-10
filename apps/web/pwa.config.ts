import type { VitePWAOptions } from 'vite-plugin-pwa'

// PWA behaviour (web-pwa-shell spec). Kept separate from vite.config.ts so it
// can be unit-tested.
export const pwaOptions: Partial<VitePWAOptions> = {
  // A new version waits until the user confirms (UpdatePrompt).
  registerType: 'prompt',
  manifest: {
    name: 'Zapys',
    short_name: 'Zapys',
    description: 'Ведення робочої діяльності',
    lang: 'uk',
    start_url: '/',
    scope: '/',
    display: 'standalone',
    background_color: '#f5f1e8',
    theme_color: '#1f3a5f',
    icons: [
      { src: 'icons/icon-192.png', sizes: '192x192', type: 'image/png' },
      { src: 'icons/icon-512.png', sizes: '512x512', type: 'image/png' },
      { src: 'icons/maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
    ],
  },
  workbox: {
    // Precache the static shell only. config.js differs per environment, so it
    // is never precached; it is fetched network-first below.
    globPatterns: ['**/*.{js,css,html,svg,png,webmanifest}'],
    globIgnores: ['config.js'],
    navigateFallback: '/index.html',
    navigateFallbackDenylist: [/^\/api\//],
    runtimeCaching: [
      {
        // API responses are never cached or served from cache.
        urlPattern: ({ url }) => url.pathname.startsWith('/api/'),
        handler: 'NetworkOnly',
      },
      {
        // Fresh when online; last known value keeps the shell working offline.
        urlPattern: ({ url }) => url.pathname === '/config.js',
        handler: 'NetworkFirst',
        options: { cacheName: 'runtime-config', networkTimeoutSeconds: 3 },
      },
    ],
  },
  devOptions: { enabled: false },
}
