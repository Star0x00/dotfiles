# 简化版原生提示符:路径 + 是否在 toolbox/distrobox 里。

# toolbox 会写 /run/.toolboxenv(旧版是 /run/.toolbxenv);distrobox 没有
# 标记文件,靠 distrobox-enter 注入的 DISTROBOX_ENTER_PATH 环境变量识别。
def prompt-container [] {
  if ("/run/.toolboxenv" | path exists) or ("/run/.toolbxenv" | path exists) {
    "toolbox"
  } else if "DISTROBOX_ENTER_PATH" in $env {
    "distrobox"
  } else {
    ""
  }
}

def prompt-path [] {
  let home = $env.HOME
  let pwd = $env.PWD
  if $pwd == $home {
    "~"
  } else if ($pwd | str starts-with $"($home)/") {
    "~" + ($pwd | str substring ($home | str length)..)
  } else {
    $pwd
  }
}

$env.PROMPT_COMMAND = {||
  let box = (prompt-container)
  let tag = if ($box | is-empty) { "" } else { $"(ansi yellow)[($box)](ansi reset) " }
  $"($tag)(ansi blue)(prompt-path)(ansi reset) "
}

# nushell 0.117 默认在右边显示日期时间,这里不需要。
$env.PROMPT_COMMAND_RIGHT = ""
