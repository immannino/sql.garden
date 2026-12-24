# sqlgarden upgrade

Update `sqlgarden` to the latest release.

## Usage

```
sqlgarden upgrade [options]
```

## Description

Downloads the latest release for your platform from GitHub, verifies its checksum against the release checksums file, and replaces the current binary in place. Downloads that fail checksum verification are rejected.

If `sqlgarden` lives in a root-owned directory such as `/usr/local/bin`, run `sudo sqlgarden upgrade`.

If you installed the CLI via the macOS app (**Install Command Line Tool…**), it updates alongside the app instead (see [Updating](/guide/installation#updating)); `upgrade` will report when a newer release is out. Homebrew installs should update with `brew upgrade`.

## Options

| Option | Description |
|---|---|
| `--check` | Check whether a newer version exists without installing; exits `1` if an update is available |
| `--version <tag>` | Install a specific release tag (for example, `v0.3.0`) |
| `--force` | Reinstall the same version, or overwrite a binary built from source |

## Examples

```sh
sqlgarden upgrade
sqlgarden upgrade --check
sqlgarden upgrade --version v0.3.0
```

Upgrade only when a newer release is available (useful in setup scripts):

```sh
sqlgarden upgrade --check || sqlgarden upgrade
```

## Exit status

`0` when upgraded or already up to date. `1` if an update is available (with `--check`), or if the download or checksum verification fails. `2` for a source build without `--force`, or for app-bundled / Homebrew installs when a newer release exists.

## See also

[`version`](/cli/version) · [Install](/cli/#install)
