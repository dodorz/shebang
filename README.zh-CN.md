# shebang for Windows

[English](README.md) | [中文](README.zh-CN.md)

[![CI](https://github.com/dodorz/shebang/actions/workflows/ci.yml/badge.svg)](https://github.com/dodorz/shebang/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/dodorz/shebang?display_name=tag)](https://github.com/dodorz/shebang/releases)
[![License](https://img.shields.io/github/license/dodorz/shebang)](LICENSE)

把脚本首行的 shebang（如 `#!/usr/bin/env python3`）翻译成 Windows 下的真实解释器路径并启动脚本的通用启动器。

Windows 没有 `#!` 机制，`.sh`、`.pl`、无扩展名的 Node/Python 脚本常常无法直接运行。`shebang.exe` 读取脚本第一行，按可配置的映射表找到解释器，再以正确的参数执行脚本；退出码、标准输入输出、环境变量都会原样传递。

```
脚本                         shebang.exe                 解释器
┌──────────────────┐       ┌───────────────────┐       ┌──────────────────┐
│ #!/usr/bin/env   │──────▶│ 解析 shebang      │──────▶│ C:\Python312\    │
│   python3 -u     │       │ 按配置映射        │       │ python.exe -u    │
│ ...              │       │ 在 PATH 中定位    │       │ 脚本参数...      │
└──────────────────┘       └───────────────────┘       └──────────────────┘
```

## 特性

- 单文件可执行程序，无运行时依赖（Go 静态编译，CGO 关闭）
- 支持 POSIX shebang 语义，也支持 `/usr/bin/env`、`env -S`、`env -i`、`env -u`、`NAME=VALUE`
- 支持 Windows 风格 shebang（`#!C:\Python312\python.exe -u`）以及带空格的引号路径
- 支持 UTF-8 BOM、CRLF、单行无换行符的脚本
- YAML 配置：解释器候选路径、附加参数、别名（含 `*` 通配符）、扩展名映射、搜索路径
- 候选路径支持 `%VAR%`、`$VAR`、`${VAR}`、`~` 环境变量展开和 `*` 通配
- 自动处理 Git Bash / MSYS / Cygwin 的路径风格（脚本路径转成正斜杠）
- `.bat` / `.cmd` 解释器自动通过 `cmd.exe /c` 启动
- 不存在 shebang 时可按扩展名映射或 `defaultInterpreter` 运行
- `--which` 只解析不执行，`--list` 查看当前生效配置，`--init` 生成配置模板
- 递归调用保护（`SHEBANG_LEVEL` + 自身路径检测）
- Ctrl+C 交给子进程处理，退出码原样返回

## 安装

### 直接下载发布版（推荐）

从 [Releases](https://github.com/dodorz/shebang/releases) 下载 `shebang-windows-amd64.zip`、`shebang-windows-arm64.zip` 或 `shebang-windows-i386.zip`（32 位 Windows），解压后把目录加入 `PATH`。

### 从源码构建

需要 Go 1.21+。

Windows：

```powershell
.\build.ps1                     # 生成 dist\shebang.exe
.\build.ps1 -AllArchitectures   # 同时生成 amd64 / arm64 / i386
```

Linux/macOS 交叉编译：

```bash
./build.sh                      # 生成 dist/shebang-windows-amd64.exe 等
```

也可以直接：

```bash
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=$(cat VERSION)" -o shebang.exe .
```

### 安装脚本

```powershell
.\install.ps1 -AddToUserPath
# 可选：把 .sh/.pl 等扩展名关联到 shebang（会提示已有关联的扩展名）
.\install.ps1 -AddToUserPath -AssociateExtensions .sh,.pl,.rb
```

脚本会：

1. 复制 `shebang.exe` 到 `%LOCALAPPDATA%\shebang`
2. 首次安装时写入便携配置 `%LOCALAPPDATA%\shebang\shebang.yaml`
3. 可选地把安装目录加入**用户** PATH（新开终端生效）
4. 可选地在 `HKCU\Software\Classes` 中注册文件关联

手动注册文件关联（示例，替换路径）：

```powershell
$exe = "$env:LOCALAPPDATA\shebang\shebang.exe"
New-Item -Path "HKCU:\Software\Classes\ShebangScript\shell\open\command" -Force | Out-Null
Set-Item -Path "HKCU:\Software\Classes\ShebangScript\shell\open\command" -Value "`"$exe`" `"%1`""
New-Item -Path "HKCU:\Software\Classes\.sh" -Force | Out-Null
Set-Item -Path "HKCU:\Software\Classes\.sh" -Value "ShebangScript"
```

之后 `.\build.sh`、双击 `.sh` 文件都会走 shebang。注意：Windows 无法给**没有扩展名**的文件建立关联，这类脚本请用 `shebang .\script` 运行。

## 版本号

版本号不只记录在标签里，也记录在源码中：

- `VERSION` 是唯一真相来源；`build.sh`、`build.ps1` 和 CI 都读取它。
- `version.go` 保存普通 `go build` 使用的默认值；`TestVersionMatchesFile` 会在两者不一致时失败。
- Release 标签使用 `x.y.z`（不带 `v` 前缀）。标签与 `VERSION` 不一致时 Release 工作流会拒绝发布，并通过 `-X main.version=<tag>` 注入二进制。

发布前先更新这两个文件，再打标签。

## 用法

```text
shebang [选项] <脚本> [脚本参数...]
shebang --which <脚本> [脚本参数...]
shebang --list
shebang --init [配置文件路径]
```

| 选项 | 说明 |
| --- | --- |
| `-c, --config <路径>` | 指定配置文件（优先级最高） |
| `-i, --interpreter <名称>` | 忽略 shebang，强制指定解释器；支持 `"python -u"` 形式 |
| `-n, --which` | 只打印解析结果，不执行 |
| `-l, --list` | 列出配置来源、解释器、别名和扩展名映射 |
| `--init [路径]` | 生成配置模板（默认写入用户配置目录） |
| `--force` | 配合 `--init`，覆盖已存在文件 |
| `--print-defaults` | 输出完整的内置默认配置（YAML） |
| `-V, --version` | 版本 |
| `-h, --help` | 帮助 |

脚本名之后的参数原样传给脚本，不会被本程序当选项解析；也可以用 `--` 终止选项。

示例：

```powershell
shebang .\deploy.sh
shebang .\tool.py --verbose "some arg"
shebang -i "python -u" .\main.py
shebang --which .\notify.rb
set SHEBANG_CONFIG=C:\conf\shebang.yaml
```

`--which` 输出：

```text
来源      : shebang
Shebang   : #!/usr/bin/env -S python3 -u
解释器    : C:\Python312\python.exe
解释器参数: -u
脚本      : C:\work\main.py
命令行    : C:\Python312\python.exe -u C:\work\main.py
```

## 配置

### 文件查找顺序

从低到高依次合并（后者覆盖前者，`aliases`/`extensions` 按 key 覆盖，`searchPath` 前者优先）：

1. 程序内置默认值
2. `%ProgramData%\shebang\config.yaml`（系统级）
3. 与 `shebang.exe` 同目录的 `shebang.yaml`（便携配置）
4. `%AppData%\shebang\config.yaml`（用户级）
5. `--config <路径>` 或环境变量 `SHEBANG_CONFIG`（显式指定，必须存在）

每个位置也接受 `.yml` 后缀（两者同时存在时优先 `.yaml`）。

`--list` 会显示每个来源是否加载成功。配置中的键名大小写不敏感；以 `_` 或 `$` 开头的顶层键会被忽略，可用来写注释。

### 字段

```yaml
# "posix"（默认）：解释器之后的整行作为单个参数（符合内核 shebang 语义）
# "split"：按空白/引号拆分成多个参数
shebangArgsMode: posix

# 既无 shebang、扩展名也没有映射时使用的解释器
defaultInterpreter: ""

# 在 PATH 之前搜索的目录
searchPath:
  - "%USERPROFILE%\\bin"

interpreters:
  # 简写：字符串 = 单个候选
  python: python.exe

  # 简写：数组 = 候选列表
  node: [node.exe, "%ProgramFiles%/nodejs/node.exe"]

  # 完整写法
  bash:
    candidates:
      - bash.exe
      - "%ProgramFiles%/Git/bin/bash.exe"
      - C:/msys64/usr/bin/bash.exe
    # 插入到解释器与脚本路径之间的固定参数
    args: []
    # native（默认）或 posix（脚本路径转成正斜杠，Git Bash 等需要）
    pathStyle: posix

# 把 shebang 中的解释器名称映射到另一个名称，支持 * 通配
aliases:
  "python3*": python
  sh: bash

# 无 shebang 时按扩展名选解释器（键不区分大小写）
extensions:
  .py: python
  .js: node
  .sh: bash
```

候选值（`candidates`）按顺序尝试：

- 不含路径分隔符时当作命令名在 `searchPath` + `PATH` 中查找（Windows 自动尝试 `PATHEXT`，如 `.exe`）
- 绝对/相对路径直接检查；没有扩展名时在 Windows 上追加 `PATHEXT`
- 含 `*` / `?` / `[` 时按通配展开（Windows 下自动做一次不区分大小写的兜底匹配）
- `%LOCALAPPDATA%`、`$HOME`、`${HOME}`、`~` 会先展开

`--print-defaults` 可导出内置默认配置（YAML），[config.example.yaml](config.example.yaml) 就是它的副本。

### shebang 解析规则

- 非 `env` 的 shebang 遵循 POSIX 语义：解释器后整行作为**一个**参数。
  `#!/bin/bash -e` → `bash` 参数 `-e`；若想拆成多个参数，把 `shebangArgsMode` 设为 `split`。
- `#!/usr/bin/env python3` → 解释器 `python3`（`python3*` 别名会匹配到 `python`）
- `#!/usr/bin/env -S node --loader ts-node/esm` → 解释器 `node`，参数 `--loader ts-node/esm`
- `#!/usr/bin/env FOO=bar -u OLDVAR python3 -u` → 设置 `FOO=bar`、删除 `OLDVAR`，再运行
- 解释器 token 会依次尝试：精确别名 → 去掉目录后的文件名别名 → `*.exe` 变体 → 通配别名 → 解释器表 → 直接路径/命令名
- 显式路径优先于别名：`#!C:\Python312\python.exe -u`、`#!"C:\Program Files\Python\python.exe" -u`（也推荐配置别名，例如 `"py312": "C:\\Program Files\\Python312\\python.exe"`，shebang 写 `#!py312`）

## Windows 集成细节

- **PATH**：若 `python.exe` 不在 PATH，内置候选会扫描 `%LOCALAPPDATA%\Programs\Python\Python3*`、`%ProgramFiles%\Python3*`，最后回退到 `py.exe`。
- **Git Bash**：脚本路径自动转成 `C:/work/a.sh` 形式，避免 MSYS 对反斜杠的误解；`bash` 解释器的 `pathStyle` 默认为 `posix`。
- **批处理**：解释器解析结果是 `.bat`/`.cmd` 时，通过 `cmd.exe /d /c` 启动。
- **退出码**：子进程退出码原样返回；解释器/脚本找不到返回 `127`，无法启动返回 `126`，参数错误返回 `2`。
- **Ctrl+C**：父进程忽略自身收到的中断，让子进程按自己的方式处理。

## 常见问题

**Q：脚本首行是 `#!/usr/bin/env python3`，但提示找不到解释器？**

用 `shebang --list` 查看 `python` 的候选是否命中；也可以 `shebang --which .\x.py` 看解析结果。安装 Python 后若仍未在 PATH，可在配置文件写死：

```yaml
interpreters:
  python:
    candidates:
      - C:\Python312\python.exe
```

**Q：`#!/bin/sh` 的脚本能用吗？**

内置别名把 `sh` 映射到 `bash`。也可以改成映射到 `C:/msys64/usr/bin/sh.exe` 等。

**Q：中文输出乱码？**

本程序不改变代码页，输出字节原样传递。若在旧版 `cmd.exe` 中看到乱码，可先执行 `chcp 65001`，或改用 Windows Terminal。

**Q：能直接双击运行吗？**

有扩展名的脚本需要先把该扩展名关联到 `shebang.exe`（见上文）；无扩展名文件 Windows 无法关联，请用命令行 `shebang .\script`。

**Q：脚本有 UTF-16 BOM？**

shebang 解析需要 UTF-8（可带 BOM）。请另存为 UTF-8；程序会对 UTF-16 给出明确错误。

**Q：解释器自身又调用 shebang，会不会死循环？**

不会。解释器解析为 `shebang.exe` 自身时会直接报错，并且 `SHEBANG_LEVEL` 超过 8 层会中止。

## 开发

```bash
go test ./...                          # 单元测试
go build -o shebang-dev .              # 本机调试
GOOS=windows go build -o shebang.exe . # 交叉编译
GOOS=windows go vet ./...
```

目录：

| 文件 | 作用 |
| --- | --- |
| `main.go` | CLI、`--which/--list/--init/--print-defaults` |
| `shebang.go` | 首行读取、shebang/env 解析、分词 |
| `config.go` | 配置结构、内置默认值、合并与查找 |
| `find.go` | 解释器路径解析（PATH/PATHEXT/通配） |
| `resolve.go` | 脚本定位、别名链、构建执行计划 |
| `exec*.go` | 启动子进程、批处理包装、退出码 |
| `env.go` | `env` 指令与递归计数 |
| `util.go` | 环境变量展开、通配、路径工具 |

CI 在 Linux 与 Windows 上运行 vet、测试（Linux 额外跑 race）并交叉编译 `amd64`/`arm64`/`i386` Windows 二进制；推送 `x.y.z` 标签会构建三个 ZIP 包和 `SHA256SUMS.txt` 并发布 Release。

## 许可证

[MIT](LICENSE)
