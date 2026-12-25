<p align="center">
  <img src="docs/images/icon.png" width="100" height="100" alt="Prompt Switch 应用图标">
</p>

<h1 align="center">Prompt Switch</h1>

<p align="center">
  <strong>在 Mac 菜单栏切换提示词，让多个编程 Agent 共用一份 Markdown。</strong>
</p>

<p align="center">
  <a href="https://github.com/1456745460/prompt-switch/raw/refs/heads/main/downloads/Prompt-Switch-1.0-arm64.zip"><strong>↓ 下载 Prompt Switch 1.0</strong></a>
  &nbsp; · &nbsp; <a href="#快速上手">快速上手</a>
  &nbsp; · &nbsp; <a href="#支持的-agent">支持的 Agent</a>
  &nbsp; · &nbsp; <a href="#从源码构建">从源码构建</a>
</p>

<p align="center"><sub>macOS 14+　·　Apple Silicon　·　ZIP 约 1.3 MB　·　SwiftUI + AppKit</sub></p>

![Prompt Switch 主窗口。左侧管理模板，右侧阅读 Markdown，顶部显示已启用的模板和接入数量。](docs/images/workspace.png)

## 一份规则，多个 Agent

如果你希望 Pi、Codex 和 Grok 都用中文回答、保留英文术语、完成代码修改后报告测试结果，把这些要求写进同一份**追加提示词**即可。下次改动时，按一次 `⌘ S`，各个 Agent 在重新加载时就能读到新版。

想临时切换到代码审查？从菜单栏选中「代码审查」模板。工作结束后可以单独停用系统提示词，继续沿用公共追加规则。

| 你想做什么 | 在 Prompt Switch 中操作 |
| --- | --- |
| 保留 Agent 的内置行为，只统一沟通习惯 | 只接入「追加提示词」 |
| 自定义角色和工作方式 | 在「全局系统提示词」中启用一个模板 |
| 先浏览其他模板 | 单击模板名称即可阅读，点击「编辑」修改内容 |
| 整理常用模板 | 拖动名称或图标排序，右键设为默认或删除 |
| 暂停所有自定义提示词 | 点击「全部停用」，保留接入关系 |
| 恢复接入前的配置 | 在「管理 Agent」中选择对应分类和 Agent，点击「恢复并解除」 |

## 快速上手

1. **安装**　[下载 ZIP](https://github.com/1456745460/prompt-switch/raw/refs/heads/main/downloads/Prompt-Switch-1.0-arm64.zip)，解压后将 `Prompt Switch.app` 拖入「应用程序」，从 Spotlight 打开。
2. **选择模板**　首次启动时，两类提示词都处于停用状态。打开「追加提示词」，试试内置的「中文交流」。也可以按 `⌘ N` 新建模板，或从左下角导入 Markdown 文件。
3. **接入 Agent**　按 `⌘ ,` 打开「管理 Agent」，确认分类和目标文件。想保留现有 Markdown 供继续编辑时，先点「导入原件」，再确认接入。
4. **启用并验证**　回到主窗口点击「启用模板」，新建 Agent 会话或执行它支持的重新加载命令。绿色圆点表示已启用，星标表示默认模板。

> [!IMPORTANT]
> 接入时会先备份原件。若该分类处于停用状态，确认接入会立即撤下对应的提示词覆盖入口。需要恢复原件时请选择「恢复并解除」。项目目录中的规则仍按各 Agent 的优先级加载。

<details>
<summary><strong>首次打开与下载校验</strong></summary>

此版本使用本地临时签名（ad hoc），尚未经过 Apple 公证。若 macOS 提示无法验证开发者，请先核对来源和校验值。确认信任后，可在「系统设置 → 隐私与安全性」中为该应用选择「仍要打开」。也可以按下方步骤从源码构建。

在下载目录中运行以下命令。

```sh
shasum -a 256 Prompt-Switch-1.0-arm64.zip
```

1.0 版 ZIP 的 SHA-256 为 `d5a0327cb223fe0ab5909b4ff14d3adb6ba18dea2268356703225add9253ed19`。

</details>

## 支持的 Agent

两类提示词分别接入，每类可启用一个模板，也可以全部停用。下表列出默认配置位置。

| Agent | 全局系统提示词 | 追加提示词或全局规则 |
| --- | --- | --- |
| Pi | `~/.pi/agent/SYSTEM.md` | `~/.pi/agent/APPEND_SYSTEM.md` |
| OMP | `~/.omp/agent/SYSTEM.md` | `~/.omp/agent/APPEND_SYSTEM.md` |
| Codex | `~/.codex/config.toml` 中的 `model_instructions_file` | `~/.codex/AGENTS.md`，优先使用已有的 `AGENTS.override.md` |
| Grok | `~/.prompt-switch/bin/ps-grok` | `~/.grok/rules/global.md` |
| Claude Code | `~/.prompt-switch/bin/ps-claude` | `~/.claude/CLAUDE.md` |
| Gemini CLI | `~/.prompt-switch/bin/ps-gemini` | `~/.gemini/GEMINI.md` |
| OpenCode | 仅支持追加规则 | `~/.config/opencode/AGENTS.md` |

**Grok、Claude Code 和 Gemini CLI** 的系统提示词通过专用启动命令传入。接入后，在「管理 Agent」里点击「复制启动命令」，粘贴到终端运行。通过原始命令启动时，这项系统提示词覆盖不会生效。

## 本地存储与恢复

Prompt Switch 把模板、历史版本和接入备份保存在 `~/.prompt-switch/`。应用通过符号链接、配置项或启动命令引用当前模板，退出应用后仍可使用。若其他工具修改了托管入口，可在「管理 Agent」中点击「检查连接」查看冲突路径。

需要卸载时，先在两个分类中分别为已接入的 Agent 执行「恢复并解除」，再移除应用。保留数据目录即可保留模板和备份。

## 从源码构建

安装 Xcode Command Line Tools 或 Xcode 后，在终端执行以下命令。构建产物使用当前 Mac 的处理器架构。

```sh
git clone git@github.com:1456745460/prompt-switch.git
cd prompt-switch
make test
make app
open "Prompt Switch.app"
```

如果使用完整 Xcode，且默认 SDK 路径不可用，可用 `make SDK="$(xcrun --sdk macosx --show-sdk-path)" test app` 指定 SDK。测试在临时目录中运行。
