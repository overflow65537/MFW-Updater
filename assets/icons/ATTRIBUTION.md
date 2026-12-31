# 更新器图标归属

Windows 发行版使用 **`updater.png`**（蓝色圆角底 + 白色循环箭头），与主程序图标区分。

## Lucide `refresh-cw`（ISC）

Lucide 图标 **`refresh-cw`** 的 SVG 路径数据定义在 **`tools/generate_updater_icons.py`**（内嵌 `UPDATER_SVG` 与 `LUCIDE_PATHS`）。

来源：[lucide-icons/lucide](https://github.com/lucide-icons/lucide) · [refresh-cw](https://lucide.dev/icons/refresh-cw)

仓库包含 SVG 与 PNG。Windows 构建通过 `winres.json` 嵌入 PNG 和版本信息。

## ISC License

本目录中与 Lucide `refresh-cw` 相关的 SVG 路径数据，遵循 Lucide 项目的 ISC 许可证。分发时须保留下列版权声明与许可全文：

```text
ISC License

Copyright (c) Lucide Icons and Contributors

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
```

## 重新生成资源

```bash
python -m pip install -r requirements-build.txt
python tools/generate_updater_icons.py
```

仅修改原图时需要这一步。脚本同时生成可选的本地 `updater.ico`。各平台的构建和运行均无需 Python。
