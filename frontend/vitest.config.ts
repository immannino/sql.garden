import path from 'node:path'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  define: {
    __IS_DESKTOP__: 'true',
  },
  resolve: {
    alias: [
      {
        // No Go backend in the web build: replace the Wails runtime (which the
        // generated bindings import) with a side-effect-free stub.
        find: /^@wailsio\/runtime$/,
        replacement: path.resolve(__dirname, 'src/lib/wailsRuntime.stub.ts'),
      },
    ],
  },
  test: {
    environment: 'happy-dom',
    globals: true,
  },
})
