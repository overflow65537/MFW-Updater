# CFA 外置更新器行为约定

本文先记录 Python v1.0.2（`7ebd242`）和 CFA（`dd32226e`）之间的实际交接，再定义 Go 版的安装规则与验收条件。文中所有相对路径均以发行根目录为基准。

## 1. 谁负责什么

CFA 检查版本、选择下载源、下载或接收拖入的文件、检查压缩包并弹出重启确认。独立资源包和 GitHub 项目资源热更新通常由 CFA 在进程内完成。外置更新器只处理本地文件，不联网，不读取下载凭据，不结束其他进程。

同一个安装目录可能包含多个独立资源包、用户配置和其他工具。更新 CFA 后，这些内容必须仍在原处。更新器需要能够替换自身的发行文件。

### 交接顺序

1. CFA 在 `update/staging/<操作 ID>/` 准备包和元数据，将配对的文件发布到 `update/new_version/`。
2. 用户同意重启后，CFA 复查待安装的包，将 `MFWUpdater/` 改名为 `MFWUpdater1/`。若正式目录不存在，沿用已有副本。
3. CFA 从副本启动更新器并退出。更新器等待父进程退出，取得同一把单实例锁后才处理文件。
4. 更新器校验并安装，完成后释放锁，从发行根重启 CFA。下一次更新仍由 CFA 准备运行副本。

```text
发行根/
  MFW.exe | MFW | 自定义名称.app/Contents/MacOS/<入口>
  MFWUpdater/                   随发行包交付
  MFWUpdater1/                  当前运行副本
  file_list.txt                 CFA 发行文件清单
  config/   bundle/   debug/    用户数据、独立资源、日志
  update/
    new_version/                本次待安装包与 update_metadata.json
    update_back/                已安装过的包
    failed/                     已拒绝或已回滚的更新包
    .install/                   本次解包目录 ready 与原文件备份 previous
    update_error.json           CFA 启动时读取并删除的一次性错误
```

## 2. 对外接口

### 命令行

```text
MFWUpdater.exe -update --parent-pid 1234 --parent-create-time 1800000000.125 --shutdown-timeout 180 --mfw-exe-path "D:\CFA\MFW.exe" --startup-executable-name MFW.exe --direct-run
```

| 参数 | 行为 |
| --- | --- |
| `-update` | 无人值守安装，不等待键盘输入 |
| `--parent-pid`、`--parent-create-time` | 父进程 PID 与 Unix 秒，用创建时间区分复用的 PID |
| `--shutdown-timeout`、`--wait-poll` | 等待上限与轮询间隔，单位秒，默认 180 和 0.25 |
| `--mfw-exe-path` | 原始入口绝对路径，优先用于定位发行根、计算锁名和重启 |
| `--startup-executable-name` | 未传路径时使用的原启动文件名。更新后保留用户改名 |
| `--direct-run` | 重启时原样传递一次。更新器参数不传给 CFA |
| 无参数 | 交互选择标准更新或恢复，恢复前再次确认 |
| `-generate-metadata [目录]` | 输出示例元数据，默认位于待安装目录，不触发安装 |
| `--version` | 输出构建版本，不触发安装 |

无入口参数时，从更新器自身所在位置识别 `MFWUpdater/` 或 `MFWUpdater1/` 的父目录。macOS 的发行根为 `.app` 的父目录。启动时的工作目录不得影响包、日志和重启路径。

单实例锁和 CFA 使用相同的临时目录与命名规则。对原始可执行文件绝对路径的 UTF-8 字节取 SHA-256，取前 16 位小写十六进制，文件名为 `mfw_single_instance_<摘要>.lock`。Windows 锁首字节，Unix 使用排他 flock。文件存在不代表进程仍在运行。

### 元数据

```json
{
  "source": "github",
  "mode": "full",
  "version": "v1.2.3",
  "package_name": "update.zip",
  "download_time": "2026-12-31T00:00:00Z",
  "attempts": 0
}
```

`version` 和 `download_time` 可为空。CFA 按内容将包规范化为 `update.zip`、`update.tar.gz` 或 `update.7z`。兼容手动放入的 `.tgz`、ZIP 和 7z 自解压包，只读归档内容，绝不启动自解压程序。

| 来源和模式 | Python v1.0.2 实际行为 | Go 版约定 |
| --- | --- | --- |
| github / full、mirror / full | 非 app 布局先备份并清空大部分根目录，再复制 | 校验完整应用入口，按文件清单清理旧版本，保留未接管的文件 |
| mirror / hotfix | 读取 change.json 或 changes.json，删除 deleted 和 modified 后覆盖 | 按变更清单删除并覆盖，备份保留到整个安装完成 |
| local / full | 拖入包按覆盖方式安装 | 保留覆盖语义，允许不含主程序的补丁 |
| github / hotfix | 旧协议按 interface 定位资源，清理旧 pipeline，覆盖并同步版本 | 兼容旧交接，限定在能明确识别的目标资源目录内 |
| 无元数据 | 选择最近修改的包并覆盖 | 手动安装可选最近的包。元数据存在但损坏或指定包缺失时，禁止换用其他包 |
| 恢复模式 | 覆盖最近备份的压缩包 | 重放最近的成功包，保留原包。恢复模式不保证降级到上一版本 |

CFA 的 `check_ui_update` 在 Mirror 下载分支可能遗漏 `update_type`。若交接标记为全量但包内带有增量变更清单，更新器不能将其作为全量包清理安装目录。上游应保留原始更新类型。

## 3. Go 版的安装规则

### 写入前

- 在同一安装目录下的独立工作区完整解包，检查每个成员的读取、写入和关闭结果。任何成员失败都中止。空包、无法识别的格式、损坏的清单和歧义入口都不能触发清理。
- 包名必须是待安装目录下的单个文件名。归档成员、清单和安装目标均限制在各自目录内。拒绝绝对路径、上级跳转和通过链接写出目录的操作。保留 Unix 权限和应用包内合法的相对符号链接。
- 保护 `config/`、`debug/`、`update/`、`bundle/`、运行中的更新器副本。常规安装不得用包内同名条目覆盖或删除它们。旧版 GitHub 资源更新只可操作指定资源包。
- 全量包必须具备可识别的主程序。若新包提供 `file_list.txt`，校验其列出的发行文件。MPA 等下游项目会在生成清单后改名，允许清单中的 `MFW.exe` 对应包内的原启动名（例如 `FOS.exe`）。
- 新旧清单都存在时，仅清理旧清单中明确列出、此次不再提供的程序文件。缺少任一清单时只覆盖，清单损坏则中止。独立资源目录和受保护文件始终排除在清理范围外。
- Mirror 的 `deleted` 表示明确删除，`modified` 中的文件必须有替换内容。变更清单本身不作为程序文件写入。
- macOS 优先匹配原应用名称，否则使用唯一可识别的应用。校验 `Contents/Info.plist` 与 `Contents/MacOS/` 下的入口。整包替换并保留本地应用名称，其余同级文件按需合并。

### 安装与回滚

1. 在修改第一项之前完成计划检查。先将待替换的旧条目移动到同卷备份，再将准备好的新条目移入。记录新建项和备份项。
2. 安装后复查入口，修复 Unix 启动权限。新增文件、删除项、应用包及同级运行库属于同一次安装。
3. 任一安装步骤失败时逆序恢复原文件并移除本次新增内容。恢复不完整时保留备份和日志，不启动不完整的程序。
4. 安装成功才清理临时备份。已成功安装的包和对应元数据归档至 `update/update_back/`，同名文件不能互相覆盖。安装失败和归档清理失败要分别记录。

回滚覆盖进程仍能处理的文件操作错误。断电、进程被强制结束或回滚失败后，若 `update/.install/` 仍在，下一次更新会停止。先保留整个目录，检查 `debug/updater.log`，对照 `previous/` 下按原相对路径保存的文件人工恢复。不要直接删除备份或反复启动更新器。

安装结束后才重启应用。若系统创建进程失败，已安装的版本会保留，错误单独报告。重启成功只表示系统创建了进程，不能证明 CFA 已完成界面初始化。

### 错误与重启

| 情形 | 可观察结果 |
| --- | --- |
| 无待安装包 | 不改动程序，正常重启 CFA |
| 父进程未退出或锁超时 | 不安装，不并发启动第二个 CFA，报告失败 |
| 元数据无效、包损坏或安装已回滚 | 写明错误，允许启动原 CFA，避免不停重复安装失败包 |
| 安装完成 | 释放锁后启动实际入口，工作目录为发行根 |
| 回滚失败或重启失败 | 返回非零退出码，写明恢复位置或启动错误 |

日志追加到 `debug/updater.log`。错误写入 `update/update_error.json`，包含字符串 `error` 和 Unix 秒 `timestamp`。自动模式无论成功或失败都不得卡在回车提示。元数据中的 `attempts` 在开始安装前递增，最多尝试两次。

元数据与包完成配对后，解包或安装失败且原文件仍然完好时，把失败包和元数据移入 `update/failed/`，避免 CFA 重复提示安装同一失败包。元数据无法解析时保留原文件，不猜测包名。成功包和失败包均不自动定期清理。

## 4. 发布和验收

沿用 CFA 的资产名和压缩包根目录结构。Windows 交付 `MFWUpdater-win-<arch>.zip`，内含 `MFWUpdater.exe`。Linux 和 macOS 交付 `MFWUpdater-<platform>-<arch>.tar.gz`，内含可执行的 `MFWUpdater`。平台名为 `linux`、`macos`，架构名为 `x86_64`、`aarch64`。运行时无需另装 Python、Go 或解压软件。

| 验收场景 | 必须验证 |
| --- | --- |
| 从运行副本启动，目录含空格和中文 | 找对包、日志、启动入口和工作目录，直运行参数只传一次 |
| 多资源模式全量更新 | 清单中的废弃程序文件消失，用户添加的文件、配置和所有独立资源包仍在 |
| 成员损坏、清单缺项、无主入口 | 拒绝安装，旧版保持可用 |
| 增量覆盖中途失败 | 删除项、已替换文件均恢复，新增文件消失 |
| macOS 改名应用、同级文件安装失败 | 保留名称和权限，应用与同级文件一起恢复 |
| 路径越界、链接越界、父进程或单实例锁仍占用 | 不修改程序文件，不启动重复实例 |
| 恢复、尝试超限、异常退出 | 归档可重放，错误可被 CFA 读取，不无限重试 |

### 对照源码

- [Python 版入口和安装逻辑](https://github.com/overflow65537/MFW-Updater/blob/7ebd242/updater.py)
- [CFA 待安装包交接](https://github.com/overflow65537/MFW-PyQt6/blob/dd32226e/app/utils/local_update.py)、[启动参数](https://github.com/overflow65537/MFW-PyQt6/blob/dd32226e/app/desktop/installer.py)、[单实例锁](https://github.com/overflow65537/MFW-PyQt6/blob/dd32226e/app/utils/single_instance.py)
- [CFA 下载与热更新](https://github.com/overflow65537/MFW-PyQt6/blob/dd32226e/app/utils/update.py)、[发行清单](https://github.com/overflow65537/MFW-PyQt6/blob/dd32226e/tools/packaging/build_nuitka.py)、[更新器资产下载](https://github.com/overflow65537/MFW-PyQt6/blob/dd32226e/tools/packaging/fetch_mfw_updater.py)
