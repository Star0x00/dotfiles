# Emacs 最小配置

从零开始的精简配置：键位保持 Emacs 原生的，只装能让原生体验更顺手的几个包。
`~/.config/emacs` 由 mise 软链到这里（见 `../mise/conf.d/10-dotfiles.toml`）。

## 文件

| 文件 | 作用 |
| --- | --- |
| `early-init.el` | 钉住 XDG 配置目录、关启动画面、eln 缓存位置、GUI 字体、启动期优化（GC 和 file-name-handler 启动后恢复） |
| `init.el` | 入口：把 `lisp/` 加进 `load-path`，按顺序 `require` 下面四个模块 |
| `lisp/my-packages.el` | XDG 目录、`package.el`（三个仓库、安装优先级）、`use-package` 默认值 |
| `lisp/my-ui.el` | 主题（doom-themes、doom-modeline、跟随系统明暗）、字体（CJK 回退与 `my/font-grid-check`）、行号、bidi、滚动、光标/括号/响铃 |
| `lisp/my-prog.el` | 编辑习惯（y/n、撤销限额、自动重载、savehist 等）、minibuffer 自身设置、补全（which-key、vertico/orderless/marginalia/consult、corfu/cape）、tree-sitter 语法与安装命令、C/Zig 主模式、flymake（指示点、`trusted-content`）、eglot（clangd/zls）、dired/编译/diff 修补 |
| `lisp/my-org.el` | Org：`~/Documents/org` 目录、capture 模板、agenda、refile 目标。全是内置功能，不装包 |

仓库里只有这些文件（加这份 README）。Emacs 运行时会自己写的东西（`custom.el`、
`projects.eld`、`eln-cache`、`elpa/gnupg`、锁文件）都在 `~/.config/emacs` 的
**真实目录**里或 state 目录里，不会进仓库。所以 mise 把两个入口文件逐个软链，
`lisp/` 整个目录软链（Emacs 只读它，不往里写）：

```toml
"~/.config/emacs/early-init.el" = { source = "~/dotfiles/emacs/early-init.el", mode = "symlink" }
"~/.config/emacs/init.el" = { source = "~/dotfiles/emacs/init.el", mode = "symlink" }
"~/.config/emacs/lisp" = { source = "~/dotfiles/emacs/lisp", mode = "symlink" }
```

## 目录（全部按 XDG 分开，仓库里只留配置）

| 内容 | 位置 |
| --- | --- |
| 配置（就是上面三个软链） | `~/.config/emacs` |
| 下载的包 | `~/.local/share/emacs/elpa` |
| `custom.el`、备份、自动保存、recentf、history、places、projects.eld | `~/.local/state/emacs` |
| 原生编译缓存 | `~/.cache/emacs/eln-cache` |
| Org 文件（待办、笔记） | `~/Documents/org`（自己的数据，用 git 管，不在仓库里） |

## 首次启动

在 toolbox 里：

```sh
toolbox run -c emacs emacs -nw      # 终端里用
toolbox run -c emacs emacs          # 图形界面（pgtk，wayland 原生）
```

第一次启动会从 GNU ELPA / NonGNU ELPA / MELPA 下载 vertico、orderless、
marginalia、consult、corfu、cape、doom-themes、zig-mode，需要联网，之后启动不再联网。

容器里的 `PATH` 不含 mise 的工具（`rg`/`fd`/`fzf`/`clangd`/`zls` 这些）。`rg` 系统里有，
`consult-ripgrep` 正常；`clangd`/`zls` 没有，eglot 会找不到 server。要么在容器里装：

```sh
toolbox run -c emacs sudo dnf install clang-tools-extra
```

（`zls` 没有现成包，需要的话把 `~/.local/share/mise/installs/zls/latest` 这类目录加进
`exec-path`，一行 `(add-to-list 'exec-path ... t)` 就够。）

## 明暗主题

主题是 ayu 的明暗两套，都由 `doom-themes` 提供：`doom-ayu-dark` / `doom-ayu-light`
（还有 `doom-ayu-mirage`）。明暗不按时间表自己算，而是读系统外观：

- `daynight.service`（见 `../systemd/user/wallpaper/`）在 07:00 / 18:00 用
  `gsettings` 写 `org.gnome.desktop.interface color-scheme`。
- Emacs 通过 xdg-desktop-portal 读同一个值（`org.freedesktop.appearance` 的
  `color-scheme`），所以和 GTK、flatpak 应用同步；终端里的 `emacs -nw` 也一样。
- Emacs 每 30 秒查一次（容器里 dbus 信号不一定送达），切换最多晚半分钟；
  启动时也会先读一次，不用为换主题重启。

手动固定：`M-x my/set-appearance` 选 light / dark，之后停止跟随；
`M-x my/sync-appearance` 按系统外观重读一次。跟随开关是
`my/follow-desktop-appearance`。

## 字体和字号

字号**不在同一个地方管**：

- **GUI（`toolbox run -c emacs emacs`）**：字号在 `early-init.el` 的
  `(push '(font . "Ioskeley Mono Term-13.5") default-frame-alist)`，字体名后面
  直接跟磅数（可以带小数）。放 early-init 是为了在第一个 frame 创建前就定好，
  不会先用默认字体画一遍再改、启动时闪一下。
  **13.5 不是随手写的**：这个 DPI 下它正好是 18 px，Latin 宽 11 px、中文 22 px，
  恰好 2:1；改成 14 pt 是 19 px，Latin 11 px 而中文 23 px，不在列网格上，
  含中文的 buffer 滚起来会卡。改完字号用 `M-x my/font-grid-check` 验一下，
  它会把两个宽度和比值打出来，要求 2.000。
- **终端（`emacs -nw`）**：Emacs 改不了字号，字符格子由终端决定，去改 ghostty 的
  `font-size`；`font` 帧参数在 tty 下会被忽略。
- 中文回退字体在 `my-ui.el`（需要 frame 存在才能设）：`set-fontset-font` →
  `Maple Mono NF CN`。
- 临时局部缩放：`C-x C-+` 放大、`C-x C--` 缩小、`C-x C-0` 复位（GUI 有效）。
- 看当前字体：`M-x describe-font`；列出可用字体：`M-x list-families`。

## 诊断（flymake）

报错下划线、跳转、诊断列表都归 flymake 管；eglot（clangd/zls）、Emacs Lisp 的字节编译和
checkdoc 都是它的后端。

- 打开代码文件就开 flymake（`prog-mode-hook`）；eglot 接管的 buffer 它自己也会打开。
- 跳转：`M-g n` / `M-g p`（`next-error`）。列当前 buffer 的诊断：
  `M-x flymake-show-buffer-diagnostics`；整个项目：`M-x flymake-show-project-diagnostics`。
- 默认值基本就是“安静”那套，故意不改：不在行尾追加文字
  （`flymake-show-diagnostics-at-end-of-line` 为 nil）、停止输入 0.5 秒后才检查。
- 边栏指示用的是自定义的圆点（`my/flymake-dot`），错误红、警告黄、提示蓝；
  默认的 `!` / `!!` 太像打错字。不想看边栏就把 `flymake-fringe-indicator-position`
  （或整体 `flymake-indicator-type`）设为 `nil`。
- **必须设 `trusted-content`**：Emacs 30+ 只在它认为可信的文件上跑 flymake 后端，默认一个
  都不信。结果是 eglot 能补全、能跳转，但永远没有诊断。现在设成 `'("~/")`；代价是 home
  下的文件可以让 flymake 执行它要求跑的东西（比如 dir-locals 里的命令）。`/tmp` 这类不在
  列表里的文件仍然不跑。
- 嫌 Emacs Lisp 的 checkdoc 啰嗦：把配置里注释的那行
  `(remove-hook 'flymake-diagnostic-functions #'elisp-flymake-checkdoc t)` 取消注释。

## Org（待办与日程）

现在只开了内置的 Org，没有 org-modern、org-roam 之类的包。文件在 `~/Documents/org`：

| 文件 | 作用 |
| --- | --- |
| `inbox.org` | capture 的落点，只进不整理 |
| `gtd.org` | 真正的待办，从 inbox refile 过来 |
| `notes.org` | 笔记（按需建，同样在 `org-agenda-files` 里） |

`org-agenda-files` 指向整个 `~/Documents/org` 目录，所以目录里新增 `.org` 文件会自动进 agenda；
子目录不会，要单独加进列表。

| 键 | 作用 |
| --- | --- |
| `C-c n` | capture：`t` 待办、`n` 笔记，都写进 `inbox.org` |
| `C-c a a` | 本周 agenda（今天起那一列） |
| `C-c a t` | 所有未完成的 TODO |
| `C-c l` | 存一个链接（`org-store-link`），之后用 `C-c C-l` 插进去 |
| `C-c C-w` | refile 光标处的条目到别的文件 |
| `C-c C-t` / `C-c C-s` / `C-c C-d` | 改状态 / 排期 / 设截止日 |

- **capture 键是 `C-c n`，不是 Org 默认的 `C-c c`**：`C-c c` 在 `my-prog.el` 里给了
  `ghostel-compile`。
- Org 在第一次 `C-c a` / `C-c n` / `C-c l` 时才加载（`use-package` 的 `:bind` 会建
  autoload），启动不变慢。
- **不要**用 `use-package org :ensure t` 从 ELPA 装 Org 本体：会覆盖 Emacs 自带的
  9.8，和其它内置模块打架。
- 笔记要搬过来时：`.org` 文件直接放 `~/Documents/org`（或加子目录到 `org-agenda-files`）。
  Obsidian 的 markdown 不会自动转换；可以两边并存，先搬「会和待办发生关系」的那部分。
- 后续按需再加，一次一个：`org-modern`（好看）、`denote`（纯文件双链笔记，比 org-roam
  轻）、`org-super-agenda`（agenda 分组）。

## C 和 Zig（tree-sitter + eglot）

| 语言 | 主模式 | LSP | tree-sitter 语法 |
| --- | --- | --- | --- |
| C | `c-ts-mode`（`.h` 走 `c-or-c++-ts-mode`；`c-mode` 和 `c-or-c++-mode` 已重映射） | `clangd` | Fedora 自带（`libtree-sitter-c.so`） |
| Zig | `zig-mode`（MELPA；Emacs 31 没有 `zig-ts-mode`） | `zls` | 自己编译的，在 `~/.local/share/emacs/tree-sitter` |

- 打开 `.c` / `.h` / `.zig` 时 `eglot-ensure` 自动连上；最后一个 buffer 关掉后服务自动退出
  （`eglot-autoshutdown`）。进度不刷 echo area（`eglot-report-progress nil`）。
- clangd 找项目里的 `compile_commands.json`（CMake 加 `-DCMAKE_EXPORT_COMPILE_COMMANDS=ON`）
  或项目根的 `compile_flags.txt`（每行一个 flag，如 `-std=c11`、`-Iinclude`）。两个都没有时
  clangd 用兜底参数，自定义头文件会报找不到。
- zls 需要 `enable_build_on_save`，否则它不跑 `zig build`，编译错误就不会变成诊断。配置在
  `~/.config/zls.json`（仓库里的 `zls.json`，由 dotfiles 软链；注意 zls 的路径就是
  `~/.config/zls.json`，不是 `~/.config/zls/zls.json`）。保存 `.zig` 会跑一次 `zig build`。
- 语法安装：`M-x my/treesit-install-missing-grammars`，按 `treesit-language-source-alist` 把缺的
  编译安装（需要 `git` 和 C 编译器，容器里都有）。要加语言就在那个 alist 里加一条，然后跑一次命令。
- `trusted-content`：诊断能不能显示靠它，在「诊断（flymake）」里讲，`my-prog.el` 里设。
- 排错：`M-x eglot-events-buffer` 看和 server 的 JSON-RPC；zls 自己的日志在 `~/.cache/zls/zls.log`。

## 想不起来按键时的办法

- **按前缀键等一秒**：`which-key` 会列出后面能接的命令，例如 `C-x`、`C-c`、`M-g`。
- `C-h k` 后按任意键 → 这个键绑定到什么命令，带完整文档。
- `C-h f` / `C-h v` 查函数 / 变量；`C-h b` 看当前 buffer 的所有按键。
- `M-x` 直接按名字执行命令，相当于 vim 的 `:`。

## 常用原生按键

| 键 | 作用 |
| --- | --- |
| `C-x C-f` / `C-x C-s` / `C-x C-c` | 打开 / 保存 / 退出 |
| `C-x b` | 切换 buffer（已接上 consult，纵向列表 + 预览） |
| `C-x k` | 关闭当前 buffer |
| `C-x C-w` | 另存为 |
| `M-x` | 按名字执行命令 |
| `C-s` / `C-r` | 向前 / 向后搜索 |
| `M-%` | 搜索替换 |
| `M-g g` | 跳到指定行 |
| `M-<` / `M->` | 文件开头 / 结尾 |
| `C-<SPC>` 或 `C-g` | 取消当前命令 / 关闭 minibuffer |
| `C-/` 或 `C-x u` | 撤销（`C-x u` 可重复 `u`） |
| `M-y` | 粘贴更早的 kill（已接上 consult-yank-pop） |
| `C-x 2` / `C-x 3` / `C-x o` | 横向分屏 / 纵向分屏 / 切窗口 |
| `C-M-%` | 正则搜索替换 |

## 怎么加功能

按主题往 `lisp/` 里对应的模块追加一段就行，例如 magit（Git 界面）适合放
`lisp/my-prog.el`（原生功能的增强都在这儿）：

```elisp
(use-package magit
  :bind (("C-x g" . magit-status)))
```

`:ensure t` 已经是默认值，写不写都会自动从 MELPA 装。

新的领域就新建一个文件，比如 `lisp/my-org.el`（首行写
`;;; my-org.el --- ... -*- lexical-binding: t; -*-`，末尾 `(provide 'my-org)`），
再在 `init.el` 里加一行 `(require 'my-org)`，顺序放 `(require 'my-packages)` 之后即可。

从 git 仓库直接装（Emacs 30+ 内置的 `package-vc`）：

```elisp
(use-package ef-themes
  :vc (:url "https://github.com/protesilaos/ef-themes")
  :config (load-theme 'ef-melissa-light t))
```

`:rev :last-release`（默认）跟最新发版，`:rev :newest` 跟最新 commit，
`:rev "76e0943"` 钉住某个 commit，`:branch "dev"` 指定分支。
用了 `:vc` 的包会自动跳过 `:ensure`，两者不冲突；升级用 `M-x package-vc-upgrade`。

## 备注

- 滚动：GUI 下 `my-ui.el` 打开了 `pixel-scroll-precision-mode`，滚轮/触控板逐像素、
  PageUp/PageDown 带插值动画（`C-v`/`M-v` 仍是整页跳）。触控板想要惯性滚动，
  把 `pixel-scroll-precision-use-momentum` 改成 `t`；用滚轮鼠标一般保持 `nil`。
  终端没有像素，字符格子只能整行滚，靠已经设好的 `scroll-conservatively 101`
  避免半屏跳。
- 想换主题：改 `my-ui.el` 里 `my/themes` 那个 alist 的两个主题名即可，明暗记录
  和手动切换都跟着走。
- 相对行号是给 vim 动作数学用的，这里用绝对行号；想换回相对行号改
  `display-line-numbers-type`。
- 终端里颜色不足时，把 `TERM` 设成 `xterm-256color` 或 `xterm-direct`。
- 中文滚动：除了上面说的 2:1 字宽，`my-ui.el` 还关了 bidi 扫描
  （`bidi-inhibit-bpa`、`bidi-display-reordering`），代价是 RTL 文本（阿拉伯语、
  希伯来语）会显示反。不用这些语言就一直关着。终端里（`emacs -nw`）字宽由终端
  自己算，这三条不影响。
- 配置里有一部分默认值（undo 限额、minibuffer 光标、ansi 编译输出、滚动
  细节、cape 的挂载方式）参考了
  [minimal-emacs.d](https://github.com/jamescherti/minimal-emacs.d)，但没有整套
  换过去，结构还是自己的。

## 卸载

先从 `../mise/conf.d/10-dotfiles.toml` 删掉 `~/.config/emacs` 那条，再跑
`mise bootstrap dotfiles apply`，最后手动删掉残留的软链和
`~/.local/{share,state}/emacs`、`~/.cache/emacs` 即可。
