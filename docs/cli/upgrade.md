# sqlgarden upgrade

Update `sqlgarden` to the latest release.

## Usage

```
sqlgarden upgrade [options]
```

## Description

Downloads the release for your platform from GitHub, checks it against the release's checksums file, and puts it in place of the program you ran. A file whose checksum doesn't match is never installed.

If `sqlgarden` is in a folder only an administrator can write to, such as `/usr/local/bin`, run `sudo sqlgarden upgrade`.

The CLI that comes with the Mac app (installed with **Install Command Line Tool…**) updates with the app instead (see [Updating](/guide/installation#updating)); `upgrade` tells you when a new release is out. A copy Homebrew installed updates with `brew upgrade`.

## Options

| Option | Description |
|---|---|
| `--check` | Only say whether a newer version exists; exit `1` if one does |
| `--version <tag>` | Install this release instead of the latest, such as `v0.3.0` |
| `--force` | Reinstall even if it's the same version, or replace a build made from source |

## Examples

```sh
sqlgarden upgrade
sqlgarden upgrade --check
sqlgarden upgrade --version v0.3.0
```

Update only when there's something new, for example in a setup script:

```sh
sqlgarden upgrade --check || sqlgarden upgrade
```

## Exit status

`0` when updated or already up to date. `1` if a newer version exists (with `--check`), or if the download or checksum fails. `2` for a build made from source without `--force`, or a copy that comes with the app or Homebrew when a newer release exists.

## See also

[`version`](/cli/version) · [Install](/cli/#install)
