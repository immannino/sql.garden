// The app's update state, shared by the update banner and Settings → Updates.
// Desktop only: the web sandbox is always the latest.
import { computed, ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { CheckForUpdate, InstallUpdate } from '../../bindings/sql.garden/app'
import type * as main from '../../bindings/sql.garden/models'

const info = ref<main.UpdateInfo | null>(null)
const checking = ref(false)
const checkFailed = ref(false)
const installing = ref(false)
const installError = ref('')
// How much of the update has downloaded, 0–100; null until the first report
// (or if the server doesn't give the size).
const progress = ref<number | null>(null)

// App.vue saves the canvas before the app quits to install, and resumes
// autosave if the install fails.
let beforeInstall: () => Promise<void> = async () => {}
let afterFailedInstall: () => void = () => {}

export function useUpdater() {
  async function check(): Promise<main.UpdateInfo | null> {
    if (checking.value) return info.value
    checking.value = true
    checkFailed.value = false
    try {
      info.value = await CheckForUpdate()
    } catch {
      checkFailed.value = true
    } finally {
      checking.value = false
    }
    return info.value
  }

  /** Downloads, checks and installs the update, then the app restarts. */
  async function install(): Promise<void> {
    if (installing.value) return
    installing.value = true
    installError.value = ''
    progress.value = null
    let stopListening = () => {}
    try {
      stopListening = Events.On('update:progress', (e) => { progress.value = e.data as number })
      await beforeInstall()
      await InstallUpdate() // on success the app quits and reopens
    } catch (e) {
      installError.value = e instanceof Error ? e.message : String(e)
      afterFailedInstall()
    } finally {
      stopListening()
      installing.value = false
    }
  }

  function onInstall(before: () => Promise<void>, failed: () => void) {
    beforeInstall = before
    afterFailedInstall = failed
  }

  /** What the update is doing, for the banner and Settings. */
  const status = computed(() => {
    const version = info.value?.latestVersion ?? ''
    if (progress.value === null) return `Downloading ${version}…`
    if (progress.value < 100) return `Downloading ${version}… ${progress.value}%`
    return `Installing ${version}…`
  })

  return { info, checking, checkFailed, installing, installError, progress, status, check, install, onInstall }
}
