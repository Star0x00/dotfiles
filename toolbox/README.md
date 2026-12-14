# Toolbx 开发镜像（Arch + CachyOS）

Arch 基础、直接写 CachyOS 仓库配置、带 Emacs（pgtk）、C/C++/Zig 工具链、
Neovim、jj、nushell 等。目的是一次构建出能直接干活的环境。

## 文件

| 文件 | 作用 |
| --- | --- |
| `Containerfile` | 镜像定义，基础是 `quay.io/toolbx/arch-toolbox:latest` |
| `bin/nvim` | 宿主机上的 nvim 包装脚本，转发到容器里 |
| `desktop/emacs-toolbox.desktop` | Emacs 的桌面入口，从应用菜单启动容器里的 Emacs |

`bin/nvim` 和 `desktop/emacs-toolbox.desktop` 由 mise dotfiles 链接到 `~/.local/bin/nvim`
和 `~/.local/share/applications/emacs-toolbox.desktop`（见 `mise/conf.d/10-dotfiles.toml`）。
宿主机的 mise 不再装 neovim，所以 `EDITOR=nvim`、`jj` 的 `ui.editor` / `ui.diff-editor`、
nushell 的 `buffer_editor` 都不用改，解析到的就是容器里那个。

基础镜像用 Toolbx 官方的 `arch-toolbox`，不是 `docker.io/library/archlinux`：Toolbx 建容器时
会把自己塞进容器里跑 `init-container`（建同 UID 的用户、写 sudoers、挂载等），官方那个
镜像就是为这个准备的，纯 Arch 镜像大概率起不来。

## 构建和创建容器

```sh
mise run build-devbox                                          # 构建镜像
toolbox create -i localhost/arch-devbox:latest devbox          # 第一次创建容器
```

`build-devbox` 就是 `podman build --layers --pull=newer -t localhost/arch-devbox:latest .`，
定义在 `mise/conf.d/20-tasks.toml`。镜像在本机构建而不是 CI：CachyOS 的 znver4 包需要 Zen 4 的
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

CachyOS 的仓库直接写在 `pacman.conf` 里（放在 `[core]` 之前，pacman 按出现顺序取包），
镜像地址都指向中科大。这台 Ryzen 7500F 支持 v4，用的是 znver4 这一套：

```
[cachyos-znver4]        [cachyos-core-znver4]   [cachyos-extra-znver4]   [cachyos]
.../repo/x86_64_v4/$repo                         .../repo/x86_64/$repo
```

配合 `Architecture = x86_64 x86_64_v4`，镜像里的 nushell、zig、jujutsu 这些都是 znver4
重编译过的包（版本号后面多一个 `.1`，架构字段是 `x86_64_v4`）。

签名 key 用 `curl` 从 keyserver.ubuntu.com 取，再 `pacman-key --add` + `--lsign-key`
（`pacman-key --recv-keys` 走 gpg 的 dirmngr，在这边的网络下会卡死），然后从 `[cachyos]`
仓库装 `cachyos-keyring`。

之前用的是官方脚本 [CachyOS/cachyos-repo-add-script](https://github.com/CachyOS/cachyos-repo-add-script)，
已经去掉了。它做的事就是上面这几步，但多出两处麻烦：脚本里 `pacman -U` 的包名和版本是写死的
（`cachyos-mirrorlist-27-1`、`pacman-7.1.0.r9.g54d9411-6`），仓库只留当前版本，文件一被删构建就挂；
另外脚本会顺手把 pacman 换成 CachyOS 的补丁版，其实用不到——补丁版只是多了按 CPU 自动挑 ISA
级别的 `Architecture = auto`，这里写死 `x86_64 x86_64_v4` 就行，原版 pacman 7.1 认这个架构。

同步仓库用 `pacman -Sy`；中科大在容器里偶尔会卡到超时（`Operation too slow`），
所以 `Containerfile` 里涉及下载的 pacman 命令都套了一层重试。构建日志里出现的
`could not isolate the network` 是 pacman 跑脚本时的沙箱提示，不影响结果。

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

Arch 是滚动发行版，容器里的包会很快变旧。`/` 里 `pacman -Syu` 的东西重建容器就没了，
`$HOME` 里的（Emacs 的 elpa、mise 的安装）不受影响。

## 需要注意的地方

- **镜像绑定了 znver4**：仓库段和 `Architecture` 里写的是 `x86_64_v4`。在只支持 v3 的机器上跑，
  指令会非法。要在那种机器上用，把 `Containerfile` 里的 `x86_64_v4` 改成 `x86_64_v3`、仓库名里的
  `znver4` 改成 `v3` 重新构建。
- **字体**：不用装进镜像。Toolbx 直接挂宿主 home，`~/.local/share/fonts` 里的
  Ioskeley Mono 和 Sarasa 在容器的 GTK 应用里能看到。
- **中文输入法**：镜像里没有 GTK 输入法模块，GUI Emacs 打字走不了宿主正在跑的 fcitx5。
  需要的话加 `fcitx5-gtk`（GTK4 应用还要 `fcitx5-gtk4`）。
- **zls**：Arch 官方仓库没有，容器里没装 mise。要用就把 Emacs 的 `exec-path` 指到宿主
  `~/.local/share/mise/installs/zls/latest`，或者从 AUR 装。
- **multilib**：只启用了 core/extra，需要 32 位包的话自己在 `pacman.conf` 里加。
- **Emacs 首次启动**会从 ELPA/MELPA 下载包（见 `../emacs/README.md`），容器换了也一样要下载。
