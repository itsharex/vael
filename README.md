# Vael

**基于 Go + [MyGo](https://github.com/egoist/mygo) 原生 UI 的代码编辑器。** 布局参考 Lapce、Zed，配色参考 [GoShell](https://github.com/tk103331/goshell)。UI 与核心分两层：核心可以在本地，也可以经 SSH、WSL 或 Docker 跑在远端，两边用同一套协议。

[![CI](https://github.com/tk103331/vael/actions/workflows/ci.yml/badge.svg)](https://github.com/tk103331/vael/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

![Vael](screenshot/vael.png)

| Git 日志 | 项目与分支切换器 |
| --- | --- |
| ![Git 日志](screenshot/vael-log.png) | ![项目](screenshot/vael-projects.png) |
| **ACP Registry** | **缩略图** |
| ![ACP Registry](screenshot/vael-registry.png) | ![缩略图](screenshot/vael-minimap.png) |

![Agent 对话](screenshot/vael-agent.png)

![对话与文件共用标签栏](screenshot/vael-conversation.png)

## 下载

在 [Releases](https://github.com/tk103331/vael/releases) 下载对应系统的安装包（`<版本>` 如 `0.7.0`）：

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel） | `vael-<版本>.dmg`，打开后把 Vael 拖到「应用程序」 |
| Windows | `vael-<版本>-amd64.msi`，或安装向导 `vael-setup-<版本>-amd64.exe` |
| Linux | Debian／Ubuntu：`vael_<版本>_amd64.deb`、`vael_<版本>_arm64.deb`；Fedora／RHEL：`vael-<版本>-1.x86_64.rpm`、`vael-<版本>-1.aarch64.rpm`；也可用带 `install.sh` 的 `vael-<版本>-linux-<架构>.tar.gz` |

每个包都带编辑器与无界面核心 `vael-core`（Windows 为 `vael-core.exe`），校验值见 `SHA256SUMS`。安装包目前未做代码签名：macOS 首次打开需在「隐私与安全性」里放行，Windows 可能提示 SmartScreen。

## 更新

Vael 使用 MyGo 的签名更新：启动时检查最新 Release 上对应平台的 `update-<平台>.json`，发现新版本后弹出提示，也可以在「命令 → 检查更新…」里查看更新说明、下载并重启。更新包经过 Ed25519 签名校验，并带增量版本，只下载变化的部分。

自动更新会写入应用所在的目录，所以 **dmg 拖进「应用程序」**、**Windows 安装向导**（装在用户目录）以及 **Linux 的 `install.sh`／tar.gz**（装在 `~/.local`）可以直接在应用内更新；MSI 与 deb／rpm 装在系统目录，由部署方或包管理器负责升级。

发布时 CI 用 `MYGO_UPDATER_PRIVATE_KEY` 私钥签名更新包，公钥在 `mygo.json` 的 `updates.publicKey`。

## 启动

需要 Go 1.27+、Git 与 MyGo 支持的桌面环境（Go 会自动下载项目声明的工具链）。

```sh
go run . /path/to/project   # 注意是 go run .，不是 go run main.go
```

不传路径时恢复上次的项目与布局。应用内可以切换本地文件夹、连接 SSH／WSL／Docker，或把文件夹直接拖到窗口上。

```sh
go tool mygo dev     # 开发
go tool mygo build   # 打包
```

终端使用 Ghostty 的 `libghostty-vt`，首次运行会下载运行库。

## 功能

- **编辑**：多标签（GoShell 风格）、标签栏右侧的 `+` 直接新建文件、语法高亮、折叠、查找替换、转到行／定义、自动换行、Git 变更行标；命令面板、快速打开、大纲、项目符号、项目全文搜索与全部替换；项目搜索支持大小写、**全词**、**正则**与**路径过滤**（`internal/`、`*.go`，用 `!test` 排除），搜索与全部替换都只作用于过滤后的文件；**保存的搜索**菜单可以收藏当前查询（连同路径过滤、大小写、全词与正则选项）、一键重跑，或删除当前查询，保存在会话里。
- **文件**：按需加载的树、类型徽标、Git 状态着色、名字过长可横向滚动、右键新建／重命名／复制／删除；**预览标签页**——在文件树里单击以斜体预览打开，下一次单击替换它，双击或修改后固定，标签页右键也能「固定标签页」「关闭右侧标签页」「关闭已保存的标签页」；保存前检查磁盘冲突，磁盘变更自动重载。
- **预览**：Markdown 可以渲染阅读（`⌘/Ctrl+Shift+V`，读的是编辑器里的缓冲区，未保存的修改也会立即出现在预览里），随时切回文本；PNG／JPEG／GIF／BMP／ICO 等图片按比例适配窗口，工具栏显示像素尺寸；MP4／M4V／MOV／WebM／MKV／AVI／WMV 视频用系统媒体引擎播放，有播放／暂停、前后 10 秒、静音、循环，切到别的标签页会暂停，回到视频也不会自动播放（编码支持取决于系统，Linux 需要 GStreamer 与相应插件）；不是 UTF-8 的二进制文件、超过编辑上限的文件与常见二进制格式（PDF、压缩包、可执行文件、字体、音频等）按十六进制打开——偏移、十六进制字节与可打印文本，可以复制十六进制或重新加载。预览不改动文件。
- **Git**：分支切换器（搜索、最近／本地／远程、上游与领先落后）、暂存与提交、文件差异、提交历史。Commit 面板上半区为提交与变更列表，下半区为紧凑历史列表，中间可拖动，两区独立滚动；文件靠左排列，变更标记按暂存区／工作区分别显示。历史列表有悬停高亮，与底部 Git 日志均可**双击提交，在中央新标签页查看该提交的多文件 Diff**，各文件可折叠、统一滚动，重复打开会切回已有标签。单文件与提交 Diff 均支持**行内／分栏对比**，布局选择与 Commit 分区比例随会话保存。**Git 日志**为三栏——分支面板、提交图与列表、更改的文件与详情，提交图按 GoShell 的车道算法绘制、用 IDEA 式斜线连接相邻提交，筛选支持正则与大小写；支持按文件查看**Git Blame**，逐行显示提交、作者、日期与源码，点击行可打开对应提交 Diff。**与分支比较**（Git 菜单或命令面板）选择一个本地或远程分支，就能按「自共同祖先以来」查看当前分支的已提交更改与工作区未提交更改，每个文件一个可折叠的差异，支持行内／分栏对比。Commit 面板把**冲突文件**单独列出；打开后编辑器上方出现冲突工具栏，逐个冲突保留「当前」「传入」或两者（顺序可换），全部解决后「保存并暂存」把文件写盘并加入暂存区（不会自动提交）。二进制与删除的冲突仍交给 Git 处理。
- **语言服务器（LSP）**：Vael 不附带语言服务器插件；可从插件商店安装 Go（gopls）、TypeScript、Rust、Python、C/C++、Lua 等插件。服务器**在项目所在的机器上运行**——远端项目就在远端启动。提供诊断（编辑器内下划线 + 状态栏计数）、补全、悬停、转到定义（优先于内置符号索引）与格式化（`⌘/Ctrl+Shift+I`）；设置里可逐个启用、安装对应工具并改启动命令，保存在 `lsp.json`。左侧图标栏底部有一个状态按钮（问题数为徽标），点击在浮窗里看每个服务器在运行／启动中／出错／已关闭的状态与问题数，点一行即可进入设置。

- **调试（DAP）**：Vael 实现 **Debug Adapter Protocol** 客户端；Vael 不附带调试器插件，可从插件商店安装 Go/Delve、Python/debugpy、C++/LLDB、.NET 等插件。适配器由 core 在**项目所在的机器**上启动（远端项目就在远端），安装命令与下载也针对该环境。项目里的 `.vscode/launch.json`（可带注释与尾逗号）里的 `launch`／`attach` 配置会出现在面板的配置菜单里；没有时可生成已安装插件提供的默认配置。**行号上单击加断点**（F9 切换，红点在行号栏）；调试面板可查看、启用／禁用、编辑断点条件、命中次数与日志消息，断点与监视表达式会随会话保存。F5 启动或继续，F6 暂停，F10／F11／Shift+F11 单步跳过／进入／跳出，Shift+F5 停止。面板列出调用栈（点一帧即跳到源码）、作用域与变量，可添加监视表达式、求值表达式，也可从命令面板计算编辑器中选中的表达式；暂停时会在当前行显示变量值，并可切换异常断点。面板底部显示适配器输出；状态栏显示「调试 · 已暂停／运行中」。macOS 上 Delve 需要开启开发者模式（`sudo DevToolsSecurity -enable`）。
- **问题面板**（底部）：语言服务器报的诊断按文件分组列出（严重度标记、消息、来源与行列），左侧竖条的图标带问题数徽标，点一条即跳到文件里对应的位置。
- **TODO 面板**（底部）：按项目忽略规则扫描 `TODO`、`FIXME` 与 `XXX` 注释，显示文件和行号；点击结果跳到代码位置，支持本地和远程工作区，也可手动重新扫描。
- **HTTP Client**（底部）：在 `.http`／`.rest` 文件中用 `###` 分隔请求区块，可声明 `@变量 = 值` 并在 URL、请求头与正文中用 `{{变量}}` 引用；从命令面板或编辑器上下文菜单运行光标所在请求，查看状态码、响应头与正文。
- **Git 暂存**（底部）：保存包含未跟踪文件的工作区更改；可查看暂存记录、保留暂存区状态应用、弹出并删除记录。Git 菜单和命令面板均可打开管理面板。
- **终端与任务**：多会话真实 PTY；任务输出实时流式显示，可停止、可发送到终端；输出里的 `文件:行:列` 会变成链接，点一下就在编辑器里打开那个位置；菜单与命令面板里有「Go：构建项目」「Go：测试项目」，在项目所在机器上运行 `go build ./...` 与 `go test ./...`。任务面板可以保存按项目区分的命名运行配置，配置通过 Vael Core 在项目环境执行。
- **MCP 工具服务**：`vael --mcp-stdio [--project DIR]` 启动只读标准输入／输出 MCP 服务，向外部 Agent 暴露项目内文本读取、全文搜索、Git 状态与差异查询；文件读取限制在项目目录内，不提供写入或命令执行工具。
- **Agent**：通过 **ACP（Agent Client Protocol）** 接入，可从官方 **ACP Registry**（`cdn.agentclientprotocol.com/registry/v1/latest/registry.json`）添加：索引按需拉取、缓存 6 小时、可搜索，**Registry 的 SVG 图标**会缓存下来并显示在对话与设置里；有 **npx／uvx** 包的直接以包启动，只有二进制的按平台下载、校验 SHA-256、解压到配置目录再启动，分发的环境变量一并带上；也可手动命令添加。新会话菜单可启用**隔离 Worktree**：每个 Agent 会话使用独立分支和工作目录；Git 菜单与底部 Worktree 面板可创建、打开和移除 worktree，移除遵循 Git 对未提交更改的保护，分支保留。对话里，**思考过程**折叠成一行（进行中时展开）、**工具调用**是带图标/状态/详情的卡片、回答按 Markdown 渲染（行内代码与代码块）——三类内容同属一个 Agent，只在它们上方显示一次 **Agent** 标记，用户的提问在另一侧；跟随滚动；工具栏有**会话历史**按钮（`session/list` 列出该项目的会话，点一条用 `session/load` 载入并回放；Agent 不支持时给出提示）与一个「停止 Agent」按钮；输入框默认两行（Enter 发送、Shift+Enter 换行，最长六行），**发送与停止是输入框右下角的同一个按钮**（空闲是 ↑、运行中是 ■，无内容时变灰），消息再长也固定在面板底部，离开末尾时右下角浮出**回到底部**；上方一排**会话选择器**来自 agent 的 `configOptions`（**模型排在最前**，与选项重名的值不重复显示，有 configOptions 时不再重复显示旧 `modes`；`session/set_config_option` 改、`config_option_update` 跟随），老协议用 `session/set_mode`；**工具审批**显示要运行的命令，可选允许一次／总是允许／拒绝（「总是」会记住）；Agent 的计划显示为任务清单、`input_required` 提示追问。Agent 通过 `available_commands_update` 公布**斜杠命令**，输入 `/` 即可搜索并插入；输入 `@` 可搜索**项目文件与目录**，选中后作为 ACP `resource_link` 随消息发送。编辑器里选中代码后右键「添加到对话」、文件树右键文件「添加到对话」，会把代码片段或文件作为引用显示在输入框上方，可单独移除。**Agent 工作时仍可继续输入**：Enter 把消息放进**队列**（带当时的引用），队列在输入框上方按顺序排列，可点一条取回编辑、用 ↑ 插队（取消当前一轮后立刻发送）或移除；本轮结束后队列自动依次发送。输入框里**粘贴图片**或把图片文件**拖到输入框上**即可附加，显示为缩略图，随消息作为 ACP `image` 内容块发送，也可以只发图片。Agent 报告的**上下文用量**（ACP `usage_update`）显示为输入框上方的圆环：百分比、上下文字数与累计费用；75% 起变色，90% 起提醒新建会话或压缩。Agent 用 `session_info_update` 改的**会话标题**会跟着更新；右键对话标签或历史会话可以**重命名**或**置顶**（保存在 `chats.json`，置顶的会话排在历史最前），Agent 支持时还能**分叉对话**（ACP `session/fork`：从原会话复制出新会话，原对话不变，新会话开在自己的标签页里）。窗口不在前面时，Agent 完成一轮会发**系统通知**，点通知回到窗口；可在设置里关闭。Agent 打开的**子会话**（ACP `subagent_update`）在面板里得到自己的标签页，只显示它的进展（由主 Agent 驱动，不能直接发消息）；两个会话之间的消息（`session_message`）以「→ / ←」显示在对话里。Agent 的**通知**（`notice`）以 toast 出现，**上下文压缩**（`compaction_update`）在对话里记一笔，新的**计划**（`plan_update`）照旧显示为任务清单。Vael 在握手时声明会话能力（布尔选项、通知、上下文压缩、子 Agent、计划），严格的 Agent 才知道可以发什么。
- **插件**：Vael 不附带任何插件，语言服务器、调试器、主题、图标主题与命令都由安装的插件贡献。插件可在 `contributes.languageServers`／`contributes.debuggers` 中注册工具；同语言或同 DAP 类型时后加载的插件覆盖先加载的贡献。也可把插件目录放进 `~/.config/vael/plugins/`，里面放 `plugin.json` 与代码（**JavaScript** 或 **wasm**，同一套 ABI）；插件命令会出现在命令面板里。插件包支持 zip 或 tar.gz 文件／网址安装，可校验 SHA-256；插件可卸载。清单可声明 `editor`／`notify`／`storage` 能力，未声明的能力调用会报错；每次调用限时 2 秒、限内存 64 MiB。LSP 与 DAP 插件可以声明工具安装命令或带 SHA-256 的下载包；Vael 会在所选项目环境安装工具。插件还能提供**声明式面板**，由编辑器用自己的部件与主题渲染；设置里可启用／停用并查看清单和错误；插件商店支持索引、安装与更新（索引缓存 6 小时，包按 SHA-256 校验）。仓库的插件来源位于 `plugins/`，按语言服务器、调试器、主题、图标主题、语法和命令分目录；每个插件有全局唯一 ID。仅 `plugins/` 变更时 GitHub Actions 才打包并发布；索引地址为 `https://github.com/OWNER/REPOSITORY/releases/download/plugins-index/plugins.json`，将 OWNER/REPOSITORY 换成仓库路径即可。Go 调试器插件见 `plugins/debuggers/delve`，命令插件示例见 `plugins/commands/wordcount`。
- **提示**：操作结果用 toast 显示（成功／错误／提示三类），样式跟随界面明暗主题，不再弹确认窗口打断工作。
- **命令行**：设置 → 关于里点「安装」把 `vael` 启动器写进 `~/.local/bin`（Windows 为 `%USERPROFILE%\.local\bin\vael.cmd`），之后 `vael` 或 `vael /path/to/project` 打开一个窗口；「卸载」只删除 Vael 自己写的启动器，不会覆盖同名的其他命令。
- **多窗口**：文件菜单可以「新建窗口」（`⌘⇧N`）把当前项目开到另一个窗口，或「在新窗口打开文件夹…」；每个窗口是一个独立进程，有自己的项目、终端与调试会话，关闭新窗口不会改写原窗口的会话布局。
- **窗口**：自绘标题栏（macOS 交通灯／Windows 与 Linux 窗口按钮）；标题栏依次是**环境**、**项目**、**分支**三个切换器；四区布局——左侧「文件」「Commit」，右侧「大纲」「Agent」，底部「终端」「Git 日志」「Worktree」「端口」「问题」「TODO」「HTTP」「Git 暂存」「Git Blame」（只在两侧面板之间）；面包屑、状态栏、专注模式、会话恢复。**Agent 面板内部支持多个会话标签**：**会话标签条默认显示**（即使只有 1 个会话），可切换、关闭。面板标题栏集中了连接状态、历史按钮与加号：加号打开**浮窗选择 Agent 类型**，选一个就在面板内新开该 Agent 的会话；历史浮窗列出最近会话（按**今天／昨天／最近 7 天／最近 30 天／更早**分组），点一条即新开标签并回放。标题栏没有单独的关闭按钮，用右侧图标栏开关面板；原来标题下的 Agent 选择工具栏已移除。打开 Agent 面板会自动初始化**上次选择的 Agent**，无需再点启动；每个标签保留自己的会话、消息、草稿与引用。
- **连接**：SSH（自动探测平台并上传核心）、WSL、Docker；命名保存配置、最近 20 个项目、断线自动重连（保留缓冲区与终端）。环境菜单的「打开 Dev Container…」会读取项目中的 `.devcontainer/devcontainer.json`（支持注释与尾逗号），按 `image`、`build` 或 `dockerComposeFile` 构建并启动或复用容器，按 `workspaceFolder` 打开项目，并自动转发 `forwardPorts`／`appPort`；镜像自带命令立即退出时会用一个保活 shell 重新启动容器。
- **端口转发**：底部「端口」面板把 Docker 容器或远程主机的端口带到本机 `127.0.0.1`。转发由目标环境中的核心拨号，因此容器内监听 `127.0.0.1` 的服务也能访问，不依赖容器里安装 `socat`／`nc`；每一条转发显示本地与远端端口，可随时停止，切换环境时自动关闭。
- **设置**：固定高度的窗口，左侧纵向分区、右侧内容（参考 IDEA 的 Preferences），顶部**搜索设置**（过滤分区与设置项，没有匹配时明确提示）、右侧页头显示分区名与说明，外观/编辑器可**恢复默认**；分区带数量徽标（插件、Agent、语言服务器），底部可**打开配置目录**；新增「关于」分区写明版本与「无账号、无遥测」。内容超过窗口高度时自己滚动——外观（**界面主题** 8 套、**图标主题** 2 套、**字体**（系统等宽字体，可搜索）、字号、行高（紧凑 120%／标准 150%／宽松 180%））、编辑器（换行、Tab 宽度、缩进、空白、缩进参考线与**页宽参考线**（80／100／120 列）、自动闭合、行号、**缩略图**；**自动保存**时机、保存时去行尾空格／补末尾换行／格式化）、环境（远程环境管理）、语言服务器（逐个启用、改启动命令）、ACP Agent（Agent 完成时的系统通知）。
- **保存**：自动保存（关闭／切换文件时／停顿一秒后）、保存时去掉行尾空格、保存时补上末尾换行、保存时格式化（先让语言服务器格式化再写盘），四项在「编辑器」分栏里。
- **导航**：在阅读历史中后退与前进（macOS 为 `Ctrl+-`／`Ctrl+Shift+-`，Windows／Linux 为 `Alt+←`／`Alt+→`），连同每个位置的光标一起恢复，新的跳转会清空前进历史；`F8`／`⇧F8` 在当前文件的诊断之间循环，到两端会绕回；`Ctrl+Option+↓/↑`（Windows／Linux 为 `Alt+↓/↑`）走到下一个／上一个函数、方法或类；菜单与命令面板可以在同一目录的相关文件间移动（`server.go` ↔ `server_test.go`、`Widget.h` ↔ `Widget.mm`、`store.test.ts` ↔ `store.ts`）。
- **代码**：`⌘.` 快速修复（语言服务器在那里的代码操作，含整理 import 等），`⇧F12` 查找引用（列出每一处，点一行即跳到那里），`F2` 重命名符号（改掉它写到的每一处；没有服务器时退回重命名文件）；快速打开支持 `文件名:行号`、`文件名:行号:列` 与 `文件名@符号`（只打 `@` 则在本文件里找符号），`⌘R` 直接列出当前文件的符号，`⌘⇧R` 在工作区符号里搜索（函数、类型、类）。标签页右键或命令面板里的「复制链接」会把所选行（或光标所在行）在 GitHub／GitLab 等仓库里的地址放进剪贴板，`origin` 的 ssh 与 https 写法都能识别。
- **缩略图**：编辑器右侧的窄栏画出整份文件的每一行（缩进与长度），当前视口用一条半透明带标出；点击或拖动它即跳到那里。可在设置的「编辑器」分栏关闭（默认开）。
- **拆分**：`⌘\` 把编辑区分成左右两栏（分隔线可拖动），每栏有自己的标签条、面包屑、查找与保存，点进哪一栏，状态栏与 `⌘S` 就跟着哪一栏；右栏的文件关掉后右栏留空，可再从快速打开里开一个；右键标签或命令面板的「移动到另一栏」把当前标签移到对面的栏。
- **字体**：编辑器、差异视图与终端的字体可选系统里的等宽字体（列表可搜索，「默认等宽」是 `monospace`），与字号一起随会话保留。
- **主题**：界面主题 Vael 深色／浅色、One Dark、Nord、Solarized 深浅、GitHub 深浅，各自带配色小样；图标主题有「文字徽标」（GO／TS／PY…）与「图形徽标」（代码、数据、文档、脚本、样式、标记、图片的图标），作用于文件树与标签页；**插件也能贡献主题与图标主题**（清单里写 `contributes.themes`／`iconThemes`，不需要代码），装好即出现在设置里；`⌘/Ctrl+Shift+L` 在同一套主题的深浅之间切换（插件的深浅主题同理）；主题与图标主题随会话保留。

## 架构

```mermaid
flowchart LR
  UI[MyGo 桌面 UI] --> Client[统一核心客户端]
  Client --> Local[本地管道]
  Client --> Stream[JSON 行协议 v2]
  Stream --> SSH[SSH]
  Stream --> WSL[WSL]
  Stream --> Docker[Docker exec]
  Local --> Core[核心服务]
  SSH --> Daemon[vael-core]
  WSL --> Daemon
  Docker --> Daemon
  Daemon --> Core
  Core --> Services[文件 / 搜索 / Git / 任务]
  Daemon -- 推送 --> Client
```

每条消息是一行 JSON，类型为 `request`／`response`／`error`／`notification`／`cancel`；握手核对协议版本与能力特性，错误带结构化错误码。语言服务器也由核心启动：编辑器经同一连接把 LSP 帧写给服务器，核心只做它的门，因此远端项目的服务器与文件在同一个地方。文件监听与任务输出是订阅推送（`watch`、`run`），核心在收到 `cancel` 或断开时结束订阅。核心只依赖标准库，可在没有图形环境的服务器、WSL 或容器中运行。

## 连接远端

| 方式 | 目标示例 | 前提 |
| --- | --- | --- |
| SSH | `devbox` 或 `user@server` | 本机 OpenSSH 与密钥代理可用；核心由编辑器自动上传到 `$HOME/.local/share/vael/core/` |
| WSL | `Ubuntu`，或留空用默认发行版 | UI 运行在 Windows；核心需装进发行版 |
| Docker | `dev-container` 或容器 ID | Docker CLI 可用、容器在运行；核心需装进容器 |

SSH 通道用 `ControlMaster` 复用连接，核心通道与终端通道只握手一次。核心可交叉编译后手动放进 WSL／Docker：

```sh
GOOS=linux GOARCH=amd64 go build -o dist/vael-core-linux-amd64 ./cmd/vael-core
GOOS=linux GOARCH=arm64 go build -o dist/vael-core-linux-arm64 ./cmd/vael-core
```

实机验收（门控，只在设了环境变量时运行）：

```sh
VAEL_SSH_HOST=ubuntu@host go test -count=1 -v -run TestSSHCloudMode ./internal/core/
VAEL_DOCKER=1 go test -count=1 -v -run TestDockerCloudMode ./internal/core/
```

## 快捷键

| 功能 | macOS | Windows / Linux |
| --- | --- | --- |
| 打开项目 | ⌘O | Ctrl+O |
| 新建窗口 | ⌘⇧N | Ctrl+Shift+N |
| 连接工作环境 | ⌘Shift+O | Ctrl+Shift+O |
| 命令面板 | ⌘Shift+P | Ctrl+Shift+P |
| 快速打开文件 | ⌘P | Ctrl+P |
| 项目全文搜索 | ⌘Shift+F | Ctrl+Shift+F |
| 转到行 / 定义 | ⌘G / ⌘点击 | Ctrl+G / Ctrl+点击 |
| 新建 / 保存 / 关闭 | ⌘N / ⌘S / ⌘W | Ctrl+N / Ctrl+S / Ctrl+W |
| 查找替换 | ⌘F | Ctrl+F |
| 格式化文件 | ⌘Shift+I | Ctrl+Shift+I |
| 转到文件中的符号 | ⌘R | Ctrl+R |
| 转到工作区符号 | ⌘⇧R | Ctrl+Shift+R |
| 拆分编辑器 | ⌘\ | Ctrl+\ |
| 快速修复（代码操作） | ⌘. | Ctrl+. |
| 查找引用 | ⇧F12 | Shift+F12 |
| 重命名符号 | F2 | F2 |
| 切换侧栏 / 终端 | ⌘B / Ctrl+` | Ctrl+B / Ctrl+` |
| 自动换行 | Alt+Z | Alt+Z |
| 放大 / 缩小 / 重置 | ⌘= / ⌘- / ⌘0 | Ctrl+= / Ctrl+- / Ctrl+0 |
| 标签页前后 | ⌘Shift+] / ⌘Shift+[ | Ctrl+Shift+] / Ctrl+Shift+[ |
| 第 1–8 个 / 最后一个标签页 | ⌘1–8 / ⌘9 | Ctrl+1–8 / Ctrl+9 |
| Git 日志 | ⌘Shift+G | Ctrl+Shift+G |
| 调试：开始 / 继续 | F5 | F5 |
| 调试：暂停 / 停止 | F6 / ⇧F5 | F6 / Shift+F5 |
| 调试：单步跳过 / 进入 / 跳出 | F10 / F11 / ⇧F11 | F10 / F11 / Shift+F11 |
| 调试：切换断点 | F9 | F9 |
| 后退 / 前进 | Ctrl+- / Ctrl+Shift+- | Alt+← / Alt+→ |
| 预览 Markdown | ⌘⇧V | Ctrl+Shift+V |
| 下一个 / 上一个问题 | F8 / ⇧F8 | F8 / Shift+F8 |
| 下一个 / 上一个函数／方法 | Ctrl+Option+↓ / ↑ | Alt+↓ / ↑ |

## 开发

```sh
go vet ./...
go build ./...
go test -race ./...
```

代码分三块：桌面 UI（根目录，`panel.go` 是面板抽象、`acp.go`／`agent.go` 是 Agent、`lsp.go` 是语言服务器、`log.go` 是 Git 日志）、无界面核心与协议（`internal/core`）、文件与 Git 实现（`internal/workspace`）；核心入口在 `cmd/vael-core`。

插件方案的设计与两种运行时的原型见 [docs/PLUGINS.md](docs/PLUGINS.md) 与 [experiments/plugins](experiments/plugins)：JavaScript（moejs）为主要插件语言，wasm（wazero）为需要编译语言或强隔离的插件，共用一套请求/响应的宿主 API。

## 许可

MIT。UI、编辑器、差异视图与终端组件来自 [MyGo](https://github.com/egoist/mygo)；GoShell 的配色与界面组织作为参考，其 MIT 声明保留在 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
