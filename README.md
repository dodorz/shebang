# shebang for Windows

[English](README.md) | [中文](README.zh-CN.md)

[![CI](https://github.com/dodorz/shebang/actions/workflows/ci.yml/badge.svg)](https://github.com/dodorz/shebang/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/dodorz/shebang?display_name=tag)](https://github.com/dodorz/shebang/releases)
[![License](https://img.shields.io/github/license/dodorz/shebang)](LICENSE)

A single-binary, configurable **shebang launcher for Windows**. It reads the first line of a script, translates `#!` tokens such as `/usr/bin/env python3` into the interpreter installed on this machine, and runs the script with the right arguments and exit code.

Windows has no `#!` support. Scripts with a shebang — `.sh`, `.pl`, extensionless Node/Python/Perl scripts — usually cannot be run directly. `shebang.exe` bridges that gap without rewriting the script.

```
script                      shebang.exe                 interpreter
┌──────────────────┐       ┌───────────────────┐       ┌──────────────────┐
│ #!/usr/bin/env   │──────▶│ parse shebang     │──────▶│ C:\Python312\    │
│   python3 -u     │       │ map via config    │       │ python.exe -u    │
│ ...              │       │ locate on PATH    │       │ script args...   │
└──────────────────┘       └───────────────────┘       └──────────────────┘
```

## Features

- One static executable, no runtime dependencies (Go, CGO disabled)
- POSIX shebang semantics plus `/usr/bin/env`, `env -S`, `env -i`, `env -u`, `NAME=VALUE`
- Windows-style shebangs: `#!C:\Python312\python.exe -u` and quoted paths with spaces
- Handles UTF-8 BOM, CRLF, and single-line files without a trailing newline
- YAML config with interpreter candidates, fixed arguments, aliases (with `*` globs), extension mappings, and search paths
- Candidate paths support `%VAR%`, `$VAR`, `${VAR}`, `~`, and `*` wildcards
- POSIX path rendering for Git Bash / MSYS / Cygwin; `.bat`/`.cmd` interpreters wrapped in `cmd.exe`
- Runs scripts without a shebang via extension mapping or `defaultInterpreter`
- `--which` (resolve only), `--list` (show effective config), `--init`, `--print-defaults`
- Recursion protection (`SHEBANG_LEVEL` and self-path detection)
- Ctrl+C is left to the child process; exit codes are propagated verbatim

## Install

### Release binary (recommended)

Download `shebang-windows-amd64.zip`, `shebang-windows-arm64.zip`, or `shebang-windows-i386.zip` (32-bit Windows) from [Releases](https://github.com/dodorz/shebang/releases), extract it, and add the folder to `PATH`.

### From source

Go 1.21+ is required.

```powershell
.\build.ps1                        # dist\shebang.exe
.\build.ps1 -AllArchitectures      # amd64 + arm64 + i386
```

```bash
./build.sh                         # cross-compile from Linux/macOS
```

### Installer script

```powershell
.\install.ps1 -AddToUserPath
# optionally associate extensions with shebang.exe (existing associations are skipped)
.\install.ps1 -AddToUserPath -AssociateExtensions .sh,.pl,.rb
```

`install.ps1` copies the binary to `%LOCALAPPDATA%\shebang`, writes a portable `shebang.yaml` on first install, optionally adds the directory to the **user** `PATH`, and optionally registers file associations under `HKCU\Software\Classes`.

Manual association example:

```powershell
$exe = "$env:LOCALAPPDATA\shebang\shebang.exe"
New-Item -Path "HKCU:\Software\Classes\ShebangScript\shell\open\command" -Force | Out-Null
Set-Item -Path "HKCU:\Software\Classes\ShebangScript\shell\open\command" -Value "`"$exe`" `"%1`""
New-Item -Path "HKCU:\Software\Classes\.sh" -Force | Out-Null
Set-Item -Path "HKCU:\Software\Classes\.sh" -Value "ShebangScript"
```

After that, `.\build.sh` and double-clicking `.sh` files go through `shebang`. Windows cannot associate **extensionless** files; use `shebang .\script` for those.

## Versioning

The version is recorded in the source tree, not only in tags:

- `VERSION` is the single source of truth; `build.sh`, `build.ps1`, and CI read it.
- `version.go` holds the default used by plain `go build`; `TestVersionMatchesFile` fails if the two diverge.
- Release tags use `x.y.z` (no leading `v`). The release workflow refuses to publish when the tag does not equal `VERSION`, and injects the tag into the binary with `-X main.version=<tag>`.

Bump both files before tagging a release.

## Usage

```text
shebang [options] <script> [script arguments...]
shebang --which <script> [script arguments...]
shebang --list
shebang --init [config path]
```

| Option | Description |
| --- | --- |
| `-c, --config <path>` | Use a specific config file (highest priority) |
| `-i, --interpreter <name>` | Ignore the shebang; accepts `"python -u"` |
| `-n, --which` | Print the resolved command line without running |
| `-l, --list` | Show config sources, interpreters, aliases, extensions |
| `--init [path]` | Write a config template (defaults to the user config path) |
| `--force` | With `--init`, overwrite an existing file |
| `--print-defaults` | Dump the complete built-in config as YAML |
| `-V, --version` | Version |
| `-h, --help` | Help |

Arguments after the script name are passed through untouched; use `--` to terminate option parsing.

```powershell
shebang .\deploy.sh
shebang .\tool.py --verbose "some arg"
shebang -i "python -u" .\main.py
shebang --which .\notify.rb
set SHEBANG_CONFIG=C:\conf\shebang.yaml
```

`--which` output:

```text
Source     : shebang
Shebang    : #!/usr/bin/env -S python3 -u
Interpreter: C:\Python312\python.exe
Interp args: -u
Script     : C:\work\main.py
Command    : C:\Python312\python.exe -u C:\work\main.py
```

## Configuration

### Lookup order

Later entries override earlier ones (maps merge by key, `searchPath` entries are prepended):

1. Built-in defaults
2. `%ProgramData%\shebang\config.yaml` (machine-wide)
3. `shebang.yaml` next to `shebang.exe` (portable)
4. `%AppData%\shebang\config.yaml` (user)
5. `--config <path>` or `SHEBANG_CONFIG` (must exist)

Each role also accepts a `.yml` variant (the `.yaml` file wins when both exist).

`--list` shows whether each source loaded. Keys are case-insensitive; top-level keys starting with `_` or `$` are ignored, so they can be used for comments.

### Fields

```yaml
# "posix" (default): everything after the interpreter is one argument
# "split": split on whitespace/quotes into multiple arguments
shebangArgsMode: posix

# Used when there is no shebang and no extension mapping
defaultInterpreter: ""

# Directories searched before PATH
searchPath:
  - "%USERPROFILE%\\bin"

interpreters:
  # shorthand: a single candidate
  python: python.exe

  # shorthand: a candidate list
  node: [node.exe, "%ProgramFiles%/nodejs/node.exe"]

  # full form
  bash:
    candidates:
      - bash.exe
      - "%ProgramFiles%/Git/bin/bash.exe"
      - C:/msys64/usr/bin/bash.exe
    # inserted between the interpreter and the script path
    args: []
    # native (default) or posix (forward slashes for Git Bash)
    pathStyle: posix

# Map shebang interpreter names to other names; * wildcards supported
aliases:
  "python3*": python
  sh: bash

# Interpreter selection when a script has no shebang
extensions:
  .py: python
  .js: node
  .sh: bash
```

Candidate resolution:

- a bare name is searched in `searchPath` + `PATH` (Windows also tries `PATHEXT`)
- a path is checked directly; extensionless paths get `PATHEXT` suffixes on Windows
- `*` / `?` / `[` patterns are expanded (with a case-insensitive fallback on Windows)
- `%LOCALAPPDATA%`, `$HOME`, `${HOME}`, and `~` are expanded first

`--print-defaults` exports the built-in configuration as YAML; [config.example.yaml](config.example.yaml) is a copy of it.

### Shebang parsing

- Non-`env` shebangs follow POSIX semantics: the remainder of the line is **one** argument. Set `shebangArgsMode` to `split` if you want multiple arguments.
- `#!/usr/bin/env python3` → interpreter `python3` (the `python3*` alias maps to `python`)
- `#!/usr/bin/env -S node --loader ts-node/esm` → `node` with `--loader ts-node/esm`
- `#!/usr/bin/env FOO=bar -u OLDVAR python3 -u` → sets/unsets variables, then runs
- Interpreter tokens are resolved as: exact alias → basename alias → `.exe` variant → glob alias → interpreter table → literal path/command
- Explicit paths win over aliases: `#!C:\Python312\python.exe -u`, `#!"C:\Program Files\Python\python.exe" -u`

## Windows notes

- **PATH**: if `python.exe` is missing, built-in candidates scan `%LOCALAPPDATA%\Programs\Python\Python3*`, `%ProgramFiles%\Python3*`, then fall back to `py.exe`.
- **Git Bash**: script paths are rendered as `C:/work/a.sh` to avoid MSYS backslash issues; `bash` defaults to `pathStyle: posix`.
- **Batch interpreters**: `.bat`/`.cmd` targets are launched through `cmd.exe /d /c`.
- **Exit codes**: propagated from the child; 127 when the script/interpreter is not found, 126 when it cannot start, 2 for CLI errors.
- **Ctrl+C**: the parent ignores its own interrupt and lets the child handle it.

## FAQ

**A shebang script reports "interpreter not found".** Run `shebang --list` to see which candidates matched (or `shebang --which .\x.py`). If Python is installed outside `PATH`, pin it:

```yaml
interpreters:
  python:
    candidates:
      - C:\Python312\python.exe
```

**Can I use `#!/bin/sh` scripts?** Yes; the built-in alias maps `sh` to `bash`. Point it at `C:/msys64/usr/bin/sh.exe` if you prefer.

**Mojibake in `cmd.exe`?** This program does not change the code page. Run `chcp 65001` or use Windows Terminal.

**Can I double-click scripts?** Only for extensions associated with `shebang.exe` (see Install). Extensionless files must be launched with `shebang .\script`.

**UTF-16 scripts?** Shebang parsing requires UTF-8 (with or without BOM); UTF-16 files produce a clear error.

**Infinite recursion?** An interpreter that resolves to `shebang.exe` is rejected, and `SHEBANG_LEVEL` above 8 aborts.

## Development

```bash
go test ./...                          # unit tests
go build -o shebang-dev .              # local build
GOOS=windows go build -o shebang.exe . # cross-compile
GOOS=windows go vet ./...
```

| File | Purpose |
| --- | --- |
| `main.go` | CLI, `--which/--list/--init/--print-defaults` |
| `shebang.go` | First-line reading, shebang/env parsing, tokenization |
| `config.go` | Config types, built-in defaults, merging and lookup |
| `find.go` | Interpreter resolution (PATH/PATHEXT/globs) |
| `resolve.go` | Script lookup, alias chain, execution plan |
| `exec*.go` | Child process, batch wrapping, exit codes |
| `env.go` | `env` directives and recursion counter |
| `util.go` | Env expansion, globs, path helpers |

CI runs on Linux and Windows (vet, tests, optional race detector) and cross-compiles the Windows binaries for `amd64`, `arm64`, and `i386`. Pushing an `x.y.z` tag builds a release with all three ZIPs and `SHA256SUMS.txt`.

## License

[MIT](LICENSE)
