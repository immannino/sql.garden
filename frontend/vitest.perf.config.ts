import path from 'node:path'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

// Canvas performance harness. Not part of `npm test` — run with `npm run perf`.
export default defineConfig({
  plugins: [vue()],
  define: { __IS_DESKTOP__: 'true' },
  resolve: {
    alias: [
      { find: /^@wailsio\/runtime$/, replacement: path.resolve(__dirname, 'src/lib/wailsRuntime.stub.ts') },
    ],
  },
  test: {
    environment: 'happy-dom',
    globals: true,
    include: ['perf/**/*.perf.ts'],
    testTimeout: 120_000,
  },
})
