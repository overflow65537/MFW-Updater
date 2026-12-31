# MFW-ChainFlow Updater

**[简体中文](./README.md) | [English](./README-en.md)**

A single-file Go updater for [MFW-ChainFlow Assistant](https://github.com/overflow65537/MFW-PyQt6) on Windows, Linux and macOS (x86_64 and aarch64).

CFA checks for updates, downloads packages and confirms the restart. The updater waits for CFA to exit, acquires its instance lock, validates and installs the local package, then restarts CFA. It rolls back file changes on installation errors.

See the [behavior specification in Chinese](docs/behavior.md) for CLI options, supported packages, protected files and recovery limits.

## Development

Use the Go toolchain specified by `go.mod`. Building and running the updater requires no Python installation.

```sh
go test ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o build/MFWUpdater .
```

On Windows use `-o build/MFWUpdater.exe`. The [build workflow](.github/workflows/install.yml) shows how to embed the Windows icon and version information.

CFA packaging downloads the appropriate archive from GitHub Releases into `MFWUpdater/`. Run with `--version` for the build version or `-generate-metadata <directory>` for example metadata. Interactive recovery reapplies the latest archived package. It does not guarantee a downgrade.

## CI and releases

Branch pushes and pull requests targeting main trigger [tests](.github/workflows/test.yml) and [install](.github/workflows/install.yml). Both can also run manually. Tests cover Windows, Linux and macOS. Install builds x86_64 and aarch64 packages for all three systems, extracts each archive, runs a fixture update and restart, and checks the six assets. Download development builds from the install run's Artifacts section.

The [release workflow](.github/workflows/release.yml) runs tests and install for the same commit, generates a changelog and verifies the archives against their SHA-256 checksums. Pushing a valid version tag starts publication. A manual run defaults to a dry run. To publish manually, select main, enter a version and clear `dry_run`. This creates the tag on the selected commit if needed. Existing releases and tags are never overwritten.

Use `v2.0.0` for a stable release or `v2.0.0-rc.1` for a prerelease. Each numeric component must fit in a Windows version field (0–65535). Prereleases do not replace Latest.

## License

This repository is licensed under **[MIT](./LICENSE)**, separate from the main app [MFW-PyQt6](https://github.com/overflow65537/MFW-PyQt6) (**AGPL-3.0**).

- Full license text: [LICENSE](./LICENSE)
- Contributors: [AUTHORS.md](./AUTHORS.md)
- Updater icon derived from Lucide (ISC): [assets/icons/ATTRIBUTION.md](./assets/icons/ATTRIBUTION.md)
