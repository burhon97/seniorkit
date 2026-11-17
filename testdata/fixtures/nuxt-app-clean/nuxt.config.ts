export default defineNuxtConfig({
  compatibilityDate: '2026-11-01',
  runtimeConfig: {
    sessionPassword: '',
    public: { siteUrl: '' },
  },
  routeRules: {
    '/**': {
      headers: {
        'Content-Security-Policy': "default-src 'self'; frame-ancestors 'none'",
        'X-Content-Type-Options': 'nosniff',
        'Referrer-Policy': 'strict-origin-when-cross-origin',
      },
    },
  },
})
