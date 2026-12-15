// Stand-in for @wailsio/runtime in the web sandbox build and in unit tests.
//
// The generated Go bindings (frontend/bindings) import the Wails runtime, and
// several modules shared with the web build import those bindings statically.
// The real runtime has import-time side effects (capture-phase mouse listeners
// for window dragging, a "browser environment" console warning), so builds
// without a Go backend alias the package to this file. Desktop-only code paths
// are compiled out with __IS_DESKTOP__, so nothing here should be reached.

const unavailable = (what: string) =>
  Promise.reject(new Error(`${what} is only available in the desktop app`))

export const CancellablePromise = Promise

export const Call = {
  ByID: (_id: number, ..._args: unknown[]) => unavailable('Go binding call'),
  ByName: (_name: string, ..._args: unknown[]) => unavailable('Go binding call'),
}

const identity = <T>(v: T) => v
export const Create = {
  Any: identity,
  Array: () => identity,
  Map: () => identity,
  Nullable: () => identity,
  Struct: () => identity,
}

export const Events = {
  On: (_name: string, _cb: (event: { data: unknown }) => void) => () => {},
  Off: (..._names: string[]) => {},
}

export const Window = {
  ToggleMaximise: () => unavailable('Window.ToggleMaximise'),
}

export const Browser = {
  OpenURL: (_url: string) => unavailable('Browser.OpenURL'),
}
