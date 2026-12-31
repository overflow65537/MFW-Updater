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

On Windows use `-o build/MFWUpdater.exe`. The [release workflow](.github/workflows/release.yml) shows how to embed the Windows icon and version information.

CFA packaging downloads the appropriate archive from GitHub Releases into `MFWUpdater/`. Run with `--version` for the build version or `-generate-metadata <directory>` for example metadata. Interactive recovery reapplies the latest archived package. It does not guarantee a downgrade.

## License

This repository is licensed under **[MIT](./LICENSE)**, separate from the main app [MFW-PyQt6](https://github.com/overflow65537/MFW-PyQt6) (**AGPL-3.0**).

- Full license text: [LICENSE](./LICENSE)
- Contributors: [AUTHORS.md](./AUTHORS.md)
- Updater icon derived from Lucide (ISC): [assets/icons/ATTRIBUTION.md](./assets/icons/ATTRIBUTION.md)
