// __IS_DESKTOP__ is replaced at build time by Vite `define`.
//
// The runtime check guards against running the desktop Vite config
// (`npm run dev`) in a plain browser: it falls back to the WASM path instead of
// failing on Go binding calls. It looks for the native message bridge that
// Wails v3 talks through, which the webview provides before any page script
// runs: WKWebView's `external` message handler on macOS, WebView2's
// `chrome.webview` on Windows. (@wailsio/runtime detects its transport the
// same way.) Ordinary browser pages have neither.
function hasWailsBridge(): boolean {
  const w = window as any
  return Boolean(
    w.webkit?.messageHandlers?.external?.postMessage ||
      w.chrome?.webview?.postMessage,
  )
}

export const IS_DESKTOP: boolean = __IS_DESKTOP__ && hasWailsBridge()

// Only macOS has a system menu bar. Everywhere else, the desktop app and the
// web sandbox draw the menus in the window.
export const IN_WINDOW_MENU: boolean = !IS_DESKTOP || !/Mac/.test(navigator.platform || navigator.userAgent)
