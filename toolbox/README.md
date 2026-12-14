# Toolbx 开发镜像（CachyOS v4）

官方 CachyOS v4 容器镜像基础、带 Emacs（pgtk）、C/C++/Zig 工具链、
Neovim、jj、nushell 等。目的是一次构建出能直接干活的环境。

## 文件

| 文件 | 作用 |
| --- | --- |
| `Containerfile` | 镜像定义，基础是 `docker.io/cachyos/cachyos-v4:latest` |
| `bin/nvim` | 宿主机上的 nvim 包装脚本，转发到容器里 |
| `desktop/emacs-toolbox.desktop` | Emacs 的桌面入口，从应用菜单启动容器里的 Emacs |
| `desktop/gram-toolbox.desktop` | Gram 的桌面入口 |
| `desktop/obsidian-toolbox.desktop` | Obsidian 的桌面入口 |

`bin/nvim` 和 `desktop/*-toolbox.desktop` 由 mise dotfiles 链接到 `~/.local/bin/nvim`
和 `~/.local/share/applications/`（见 `mise/conf.d/10-dotfiles.toml`）。
宿主机的 mise 不再装 neovim，所以 `EDITOR=nvim`、`jj` 的 `ui.editor` / `ui.diff-editor`、
nushell 的 `buffer_editor` 都不用改，解析到的就是容器里那个。

基础镜像用 CachyOS 官方发布的 `cachyos/cachyos-v4` 容器镜像，不再用 Toolbx 官方的
`arch-toolbox`。官方 CachyOS 镜像本身就是完整的 CachyOS 根文件系统（pacman 配置、keyring、
用户和 sudo 工具都齐），实测 `toolbox create` / `toolbox enter` 可以正常工作，
这样就不用在构建里手写仓库段、收签名 key、插 pacman.conf 了。官方镜像缺少 Toolbx 的
`com.github.containers.toolbox=true` 标签，`Containerfile` 里补上了，否则 `toolbox list`
和 `toolbox rmi` 看不到这个镜像（`toolbox create -i` 本身不受影响）。

## 构建和创建容器

```sh
mise run build-devbox                                          # 构建镜像
toolbox create -i localhost/arch-devbox:latest devbox          # 第一次创建容器
```

`build-devbox` 就是 `podman build --layers --pull=newer -t localhost/arch-devbox:latest .`，
定义在 `mise/conf.d/20-tasks.toml`。镜像在本机构建而不是 CI：CachyOS 的 v4 包需要 Zen 4 的
CPU，GitHub runner 不保证有。

镜像更新后，已经建好的容器不会变，要重建才能用上新镜像（容器里后装的包会丢）：

```sh
toolbox rm devbox
toolbox create -i localhost/arch-devbox:latest devbox
```

进去用：

```sh
toolbox enter devbox
toolbox run -c devbox emacs        # 图形界面，pgtk，Wayland 原生
toolbox run -c devbox emacs -nw    # 终端里
```

宿主机上直接敲 `nvim` 就行（走 `bin/nvim`），应用菜单里多一个 "Emacs (toolbox)"。
`toolbox run` 在容器停着的时候会先把它拉起来，不用手动 `toolbox enter`。

两个坑：

- 容器里的 PATH 也带着 `~/.local/bin`，所以包装脚本要先看 `/run/.toolboxenv`：
  在容器里就直接跑 `/usr/bin/nvim`，否则会绕回自己，无限递归。
- 容器里的 nvim 看不到宿主机 mise 装的 LSP（lua-language-server、zls、clangd 这些）。
  需要的话把它们加进 `Containerfile` 重新构建。

## 仓库

CachyOS 的仓库配置和 keyring 由官方基础镜像自带，顺序是 CachyOS 仓库在前、`[core]` /
`[extra]` / `[multilib]` 在后。这台 Ryzen 7500F 支持 v4，用的仓库是：

```
[cachyos-v4]            [cachyos-core-v4]       [cachyos-extra-v4]       [cachyos]
.../repo/x86_64_v4/$repo                         .../repo/x86_64/$repo
```

配合 `Architecture = x86_64 x86_64_v3 x86_64_v4`，镜像里的 nushell、zig、jujutsu 这些都是 v4
重编译过的包（版本号后面多一个 `.1`，架构字段是 `x86_64_v4`）。

**不能只用 CachyOS 仓库。** CachyOS 的仓库是覆盖在 Arch 官方仓库上的子集：以当前数据库为例，
`cachyos-core-v4` 只有 182 个包（Arch `core` 有 300 个），`cachyos-extra-v4` 有 7499 个
（Arch `extra` 有 15321 个），其余包只在 Arch 仓库里。CachyOS 自己也保留 `[core]` / `[extra]`
作为回退，去掉它们会缺一半以上的包。

所谓“版本不一致”是这套叠加模型的正常现象：CachyOS 重编译的包版本号多一个 `.1`，而 Arch
仓库独立更新，两个镜像源的同步时间也未必一致。用官方镜像可以省掉手写仓库配置，仓库顺序和
keyring 都与 CachyOS 发行版一致；`pacman -Syu` 会一起解析两边版本。

`Containerfile` 只把 Arch 和 CachyOS 的镜像列表换到中科大（`/etc/pacman.d/mirrorlist`、
`cachyos-v4-mirrorlist`、`cachyos-mirrorlist`），不再需要手动收 key 和插仓库段。

中科大在容器里偶尔会卡到超时（`Operation too slow`），所以 `Containerfile` 里涉及下载的
pacman 命令套了一层重试。

## 装了哪些

- Emacs：`emacs-wayland`（pgtk）、`libgccjit`（原生编译，已验证可用）
- 工具链：base-devel 自带 gcc/make，另加 `clang`（含 clangd）、`gdb`、`cmake`、`ninja`、`pkgconf`、`zig`
- 编辑器与日常：`neovim`、`git`、`jujutsu`、`ripgrep`、`fd`、`fzf`、`jq`、`tree-sitter-cli`、`nushell`、`unzip`、`xz`、`wget`、`curl`、`aspell` + `aspell-en`

`nushell` 版本和宿主 mise 装的一样（0.117.0），`~/.config/nushell` 里的配置能直接用。

## 更新镜像

Toolbx 容器在创建时就把镜像固定了，改了 `Containerfile` 之后要重建容器：

```sh
mise run build-devbox
toolbox rm devbox
toolbox create -i localhost/arch-devbox:latest devbox
```

镜像可以随时重建（`--layers` 会跳过没变的层），但容器只在建的时候绑定镜像，所以上面后两步
不能省。

CachyOS 是滚动发行版，容器里的包会很快变旧。`/` 里 `pacman -Syu` 的东西重建容器就没了，
`$HOME` 里的（Emacs 的 elpa、mise 的安装）不受影响。

## 需要注意的地方

- **镜像绑定了 v4**：基础镜像和仓库用的是 `x86_64_v4`。在只支持 v3 的机器上跑，
  指令会非法。要在那种机器上用，把 `Containerfile` 的 `FROM` 换成
  `docker.io/cachyos/cachyos-v3:latest`，镜像列表里的 `x86_64_v4` 和
  `cachyos-v4-mirrorlist` 改成 `x86_64_v3` 和 `cachyos-v3-mirrorlist` 重新构建。
- **字体**：不用装进镜像。Toolbx 直接挂宿主 home，`~/.local/share/fonts` 里的
  Ioskeley Mono 和 Sarasa 在容器的 GTK 应用里能看到。
- **中文输入法**：镜像里没有 GTK 输入法模块，GUI Emacs 打字走不了宿主正在跑的 fcitx5。
  需要的话加 `fcitx5-gtk`（GTK4 应用还要 `fcitx5-gtk4`）。
- **zls**：Arch 官方仓库没有，容器里没装 mise。要用就把 Emacs 的 `exec-path` 指到宿主
  `~/.local/share/mise/installs/zls/latest`，或者从 AUR 装。
- **multilib**：官方 `pacman.conf` 里已经启用，不需要 32 位包也不用动。
- **Emacs 首次启动**会从 ELPA/MELPA 下载包（见 `../emacs/README.md`），容器换了也一样要下载。
