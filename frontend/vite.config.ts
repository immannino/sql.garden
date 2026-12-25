import path from 'node:path'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: {
    // `wails3 dev` proxies the app window to 127.0.0.1:<port> over IPv4.
    // Vite's default "localhost" can bind only ::1 on macOS, which leaves the
    // window blank (proxy: connection refused), so bind IPv4 explicitly.
    host: '127.0.0.1',
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  define: {
    // IS_DESKTOP=true marks all WASM branches as dead code.
    __IS_DESKTOP__: 'true',
  },
  resolve: {
    alias: [
      // Redirect web-only modules to empty stubs so @duckdb/duckdb-wasm
      // (and its ~75MB WASM assets) are never included in the desktop bundle.
      {
        find: /.*\/useDuckDB\.web$/,
        replacement: path.resolve(import.meta.dirname, 'src/composables/useDuckDB.web.stub.ts'),
      },
      {
        find: /.*\/webSampleData$/,
        replacement: path.resolve(import.meta.dirname, 'src/lib/webSampleData.stub.ts'),
      },
    ],
  },
})
