<p align="center">
  <img src="docs/images/icon.png" width="96" height="96" alt="Prompt Switch 图标">
</p>

<h1 align="center">Prompt Switch 2.0</h1>

<p align="center"><strong>在 macOS 菜单栏和 Windows 托盘切换提示词，按需为七个编程 Agent 分配 Skill。</strong></p>

<p align="center">
  <a href="https://github.com/1456745460/prompt-switch/raw/refs/heads/main/downloads/Prompt-Switch-2.0-macOS-arm64.zip"><strong>下载 macOS · Apple Silicon（4.9 MB）</strong></a>
  · <a href="https://github.com/1456745460/prompt-switch/raw/refs/heads/main/downloads/Prompt-Switch-2.0-Windows-x64.zip"><strong>下载 Windows · x64（4.6 MB）</strong></a>
</p>

![Skill 管理示例，选择保留版本并勾选使用它的 Agent](docs/images/skills.png)

## 安装与升级

| 平台 | 安装方法 |
| --- | --- |
| macOS 14+ · Apple Silicon | 解压后将 `Prompt Switch.app` 拖入「应用程序」。当前版本使用本地签名，尚未经过 Apple 公证。 |
| Windows 10 / 11 · x64 | 解压后运行 `PromptSwitch.exe`。界面依赖 [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)。 |

**从 1.x 升级**时先退出旧版。2.0 会读取原有模板、接入记录、历史和备份。首次修改旧版 Mac 配置时，应用会将原配置保存到 `~/.prompt-switch/config-before-2.json`。

<details>
<summary>下载校验 · SHA-256</summary>

```text
613b721aa202a2521d49e15b8c6c7a186079ac8e95cd80b27a6b9ecaa888e4c5  Prompt-Switch-2.0-macOS-arm64.zip
4879c699589720dc6dbbfaa4b52ba3b2774b07e44dab843dfa1f3518ffccefcf  Prompt-Switch-2.0-Windows-x64.zip
```

</details>

## 让多个 Agent 共用一份提示词

1. 在「追加提示词」中选择内置的「中文交流」，也可以新建模板或导入 UTF-8 Markdown 文件。
2. 打开「管理 Agent」，选择分类和 Agent，核对目标路径。需要继续编辑已有规则时，先点「导入原件」。
3. 确认接入后点击「启用模板」，再新建 Agent 会话或重新加载。以后可直接从菜单栏或托盘切换模板。

> [!IMPORTANT]
> 首次使用时两类提示词均停用。接入时应用会备份原件，停用状态下会立即撤下对应的规则入口。要找回原件，请在「管理 Agent」中选择「恢复并解除」。

**追加提示词**适合统一语言、编码习惯和测试要求。**覆盖系统提示词**会替换 Agent 的基础提示词，可能改变工具使用和编码行为，启用前需要确认。两个分类可以同时生效，各自启用一份模板。

## 管理共享 Skill

1. **扫描**　打开「Skill 管理」或点击「扫描本机」。应用按目录名归组，检查七个 Agent 的 Skill 目录和 `~/.agents/skills/`，跳过隐藏目录及 Codex 的 `.system`。
2. **比较**　选择同名 Skill，查看「保留版本」和「差异文件」。版本号相同表示目录结构、文件内容、执行位和内部链接目标一致。
3. **分配**　选择保留版本，勾选需要的 Agent，点击「接管并应用」。应用备份原有目录和链接，将完整版本放入 `~/.prompt-switch/skills/`，通过 macOS 符号链接或 Windows 本地 NTFS 目录联接分配给选中的 Agent。
4. **维护**　点击「＋」新建，或导入包含 `SKILL.md` 和附属资源的文件夹。编辑后点击「保存并应用」。全部取消勾选可停用所有直接入口并保留共享版本。

> [!NOTE]
> 「含公共目录」表示其他工具也可能通过 `~/.agents/skills/` 读取该 Skill。接管时会移出公共目录中的同名入口，依赖这个入口的工具也会受到影响。左侧数量只统计直接入口。

## 支持的 Agent

`~` 表示当前用户的主目录。两类提示词和每个 Skill 都可以独立选择接入范围。

| Agent | 追加提示词 | 覆盖系统提示词 | Skill 目录 |
| --- | --- | --- | --- |
| Pi | `~/.pi/agent/APPEND_SYSTEM.md` | `~/.pi/agent/SYSTEM.md` | `~/.pi/agent/skills/` |
| OMP | `~/.omp/agent/APPEND_SYSTEM.md` | `~/.omp/agent/SYSTEM.md` | `~/.omp/agent/skills/` |
| Codex | `~/.codex/AGENTS.md`，优先使用已有的 `AGENTS.override.md` | `~/.codex/config.toml` 中的 `model_instructions_file` | `~/.codex/skills/` |
| Grok | `~/.grok/rules/global.md` | `~/.prompt-switch/bin/ps-grok` | `~/.grok/skills/` |
| Claude Code | `~/.claude/CLAUDE.md` | `~/.prompt-switch/bin/ps-claude` | `~/.claude/skills/` |
| Gemini CLI | `~/.gemini/GEMINI.md` | `~/.prompt-switch/bin/ps-gemini` | `~/.gemini/skills/` |
| OpenCode | `~/.config/opencode/AGENTS.md` | 仅支持追加规则 | `~/.config/opencode/skills/` |

Grok、Claude Code 和 Gemini CLI 通过专用命令加载系统覆盖。接入后在「管理 Agent」点击「复制启动命令」，粘贴到终端运行。Windows 命令带有 `.cmd` 后缀，可直接在 PowerShell 中使用。

## 常用操作

| 操作 | macOS | Windows |
| --- | --- | --- |
| 新建 | `⌘ N` | `Ctrl+N` |
| 保存 | `⌘ S` | `Ctrl+S` |
| 管理 Agent | `⌘ ,` | `Ctrl+,` |
| 关闭窗口，保留菜单栏或托盘 | `⌘ W` | `Ctrl+W` |
| 退出 | `⌘ Q` | `Ctrl+Q` |

拖动模板或按 `Alt + ↑ / ↓` 排序。右键可重命名、创建副本、设为默认、查看历史或重新载入。绿色圆点表示已启用，星标表示默认模板。

## 备份与恢复

数据保存在 `~/.prompt-switch/`。Windows 首次创建模板库时会检测文件符号链接权限，权限不足时改用文件同步。关闭窗口会释放编辑进程，已应用的配置在退出后仍可使用。

- **提示词**　在「管理 Agent」中点击「检查连接」定位冲突。选择「停用全部提示词」可保留接入关系，选择「恢复并解除」可还原原文件或配置。
- **Skill**　在「•••」中查看备份。接管的 Skill 可通过「恢复并解除」还原原入口，新建或导入的 Skill 可通过「删除 Skill」归档。备份和归档位于 `skill-backups/`。
- **卸载**　先分别恢复两类提示词和已接管的 Skill，再退出并移除应用。保留数据目录即可保留模板和备份。

## 从源码构建

macOS 和 Windows 共用 `Sources/` 中的 Go 代码、Wails 3 桌面入口及 `Sources/web/` 界面。需要 Go 1.26 或更新版本，macOS 打包还需要 Xcode Command Line Tools。

```sh
git clone https://github.com/1456745460/prompt-switch.git
cd prompt-switch
make test       # 运行测试
make app        # 构建 macOS 应用
make windows    # 交叉编译 Windows x64
make dist       # 构建两端并输出 ZIP 到 downloads/
```

Windows PowerShell 可直接运行以下命令构建。

```powershell
go test ./Sources
go run github.com/tc-hib/go-winres@v0.3.3 simply --manifest gui --icon Tools/App.ico --arch amd64 --out Sources/rsrc --product-name "Prompt Switch" --product-version 2.0.0.0
go build -trimpath -tags production,purego -ldflags="-s -w -H windowsgui" -o PromptSwitch.exe ./Sources
```
