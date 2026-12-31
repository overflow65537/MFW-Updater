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

Windows 请使用 `-o build/MFWUpdater.exe`。要嵌入 Windows 图标和版本信息，请参考[构建工作流](.github/workflows/install.yml)。

可选的发行包测试使用环境变量 `CFA_TEST_ARCHIVE` 指向本地发行包 ZIP，并设置 `CFA_TEST_ENTRY` 为主程序名称，例如 `FOS.exe`。执行 `go test -count=1 -run TestReleaseFixture ./internal/updater`，测试只安装到临时目录，不启动包内程序。

## 使用

CFA 的打包流程从 GitHub Release 下载对应平台的预编译资产，解压到 `MFWUpdater/`。自动更新由 CFA 发起。手动启动可选择更新或重放最近的备份包。重放备份不保证回到上个版本。

`--version` 显示构建版本。`-generate-metadata <目录>` 生成交接示例。这两种模式都不会安装更新。

## 自动测试、构建与发版

| 工作流 | 触发条件 | 结果 |
| --- | --- | --- |
| [tests](.github/workflows/test.yml) | 分支推送、目标为 main 的 PR、手动运行 | 在 Windows、Linux 和 macOS 上运行 Go 测试和命令行更新测试，检查格式、依赖、工作流和数据竞争 |
| [install](.github/workflows/install.yml) | 分支推送、目标为 main 的 PR、手动运行 | 为三个系统的 x86_64 和 aarch64 构建六个包。分别解包、执行模拟更新和重启，再检查归档结构并输出 SHA-256 |
| [release](.github/workflows/release.yml) | 推送 `v*` 标签或手动运行 | 校验版本，依次调用 tests 和 install，生成更新日志，核对六个包的校验值后发布 |

普通构建的版本为 `v0.0.0-ci.<提交前12位>`，压缩包可从该次 install 的 Artifacts 下载。CFA 使用的文件名与[行为文档](docs/behavior.md#4-发布和验收)一致。

手动运行 release 时填写版本号，例如 `v2.0.0` 或 `v2.0.0-rc.1`。默认勾选 `dry_run`，只演练，保留构建产物和更新日志预览。要正式发布，在 `main` 上取消勾选，缺少标签时会为本次运行对应的提交创建标签。

推送有效版本标签会直接启动发版流程。版本号三段各为 0 至 65535。带连字符后缀的版本会标为预发布，不替换 Latest。已有标签指向其他提交时会停止，已有 Release 不会被覆盖。

## 协议

本仓库采用 **[MIT](./LICENSE)** 许可证，与主程序 [MFW-PyQt6](https://github.com/overflow65537/MFW-PyQt6)（**AGPL-3.0**）相互独立授权。

- 完整许可文本见 [LICENSE](./LICENSE)
- 贡献者列表见 [AUTHORS.md](./AUTHORS.md)
- 更新器图标基于 Lucide（ISC），详见 [assets/icons/ATTRIBUTION.md](./assets/icons/ATTRIBUTION.md)
