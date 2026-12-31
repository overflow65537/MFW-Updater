# MFW-ChainFlow Updater

**[简体中文](./README.md) | [English](./README-en.md)**

[MFW-ChainFlow Assistant](https://github.com/overflow65537/MFW-PyQt6) 的 Go 单文件外置更新器，支持 Windows、Linux 和 macOS 的 x86_64 与 aarch64。

CFA 负责检查、下载和确认更新。主程序退出后，更新器取得单实例锁，解包并校验本地文件，安装成功后重启 CFA。安装中途失败时回滚本次文件改动。

[行为文档](docs/behavior.md) 说明了调用参数、包格式、文件保护、回滚边界和与 Python v1.0.2 的差异。

## 开发

使用 `go.mod` 指定的 Go 工具链。运行和打包均无需 Python。

```sh
go test ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o build/MFWUpdater .
```

Windows 请使用 `-o build/MFWUpdater.exe`。要嵌入 Windows 图标和版本信息，请参考[发布工作流](.github/workflows/release.yml)。

可选的发行包测试使用环境变量 `CFA_TEST_ARCHIVE` 指向本地发行包 ZIP，并设置 `CFA_TEST_ENTRY` 为主程序名称，例如 `FOS.exe`。执行 `go test -count=1 -run TestReleaseFixture ./internal/updater`，测试只安装到临时目录，不启动包内程序。

## 使用

CFA 的打包流程从 GitHub Release 下载对应平台的预编译资产，解压到 `MFWUpdater/`。自动更新由 CFA 发起。手动启动可选择更新或重放最近的备份包。重放备份不保证回到上个版本。

`--version` 显示构建版本。`-generate-metadata <目录>` 生成交接示例。这两种模式都不会安装更新。

## 协议

本仓库采用 **[MIT](./LICENSE)** 许可证，与主程序 [MFW-PyQt6](https://github.com/overflow65537/MFW-PyQt6)（**AGPL-3.0**）相互独立授权。

- 完整许可文本见 [LICENSE](./LICENSE)
- 贡献者列表见 [AUTHORS.md](./AUTHORS.md)
- 更新器图标基于 Lucide（ISC），详见 [assets/icons/ATTRIBUTION.md](./assets/icons/ATTRIBUTION.md)
