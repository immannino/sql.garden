import { IS_DESKTOP } from './env'

/** Opens a link in the browser, not in the app's window. */
export function openExternal(href: string) {
  if (IS_DESKTOP) import('@wailsio/runtime').then(({ Browser }) => Browser.OpenURL(href))
  else window.open(href, '_blank', 'noopener')
}
