package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Interpreter describes how a shebang interpreter name maps to a real
// executable on this machine.
type Interpreter struct {
	// Candidates are tried in order. They may be bare command names (searched
	// on PATH), absolute/relative paths, include %VAR%/$VAR references, or
	// contain glob wildcards.
	Candidates []string `yaml:"candidates,omitempty"`
	// Command is a convenience alias for a single candidate.
	Command string `yaml:"command,omitempty"`
	// Args are inserted between the interpreter and the script path.
	Args []string `yaml:"args,omitempty"`
	// PathStyle controls how the script path is rendered: "native" (default
	// on Windows) or "posix" (forward slashes, for Git Bash/MSYS/Cygwin).
	// Empty means auto-detect from the interpreter name.
	PathStyle string `yaml:"pathStyle,omitempty"`
}

// UnmarshalYAML accepts a string, an array of strings, or a full mapping.
func (in *Interpreter) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag == "!!null" {
			*in = Interpreter{}
			return nil
		}
		*in = Interpreter{Candidates: []string{node.Value}}
		return nil
	case yaml.SequenceNode:
		list, err := stringList(node, "interpreters")
		if err != nil {
			return err
		}
		*in = Interpreter{Candidates: list}
		return nil
	case yaml.MappingNode:
		var out Interpreter
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i]
			val := node.Content[i+1]
			if key.Kind != yaml.ScalarNode {
				return errors.New("解释器配置的字段名必须是字符串")
			}
			var err error
			switch key.Value {
			case "candidates":
				out.Candidates, err = stringList(val, key.Value)
			case "command":
				out.Command, err = scalarString(val, key.Value)
			case "args":
				out.Args, err = stringList(val, key.Value)
			case "pathStyle":
				out.PathStyle, err = scalarString(val, key.Value)
			default:
				return fmt.Errorf("解释器配置包含未知字段 %q（可用: candidates, command, args, pathStyle）", key.Value)
			}
			if err != nil {
				return err
			}
		}
		if out.Command != "" {
			out.Candidates = append([]string{out.Command}, out.Candidates...)
			out.Command = ""
		}
		*in = out
		return nil
	default:
		return errors.New("解释器配置必须是字符串、字符串数组或映射")
	}
}

func scalarString(node *yaml.Node, field string) (string, error) {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("%s 必须是字符串", field)
	}
	if node.Tag == "!!null" {
		return "", nil
	}
	return node.Value, nil
}

func stringList(node *yaml.Node, field string) ([]string, error) {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		return nil, nil
	}
	if node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s 必须是字符串数组", field)
	}
	out := make([]string, 0, len(node.Content))
	for _, item := range node.Content {
		s, err := scalarString(item, field)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (in Interpreter) names() []string {
	if len(in.Candidates) > 0 {
		return in.Candidates
	}
	if in.Command != "" {
		return []string{in.Command}
	}
	return nil
}

// Config is the merged runtime configuration.
type Config struct {
	// ShebangArgsMode is "posix" (default) or "split".
	ShebangArgsMode    string                 `yaml:"shebangArgsMode,omitempty"`
	DefaultInterpreter string                 `yaml:"defaultInterpreter,omitempty"`
	SearchPath         []string               `yaml:"searchPath,omitempty"`
	Interpreters       map[string]Interpreter `yaml:"interpreters,omitempty"`
	Aliases            map[string]string      `yaml:"aliases,omitempty"`
	Extensions         map[string]string      `yaml:"extensions,omitempty"`
}

// ConfigSource reports where configuration was loaded from.
type ConfigSource struct {
	Kind     string
	Path     string
	Loaded   bool
	Required bool
	Err      error
}

func builtinConfig() *Config {
	return &Config{
		ShebangArgsMode: "posix",
		Interpreters: map[string]Interpreter{
			"python": {Candidates: []string{
				"python.exe",
				"python3.exe",
				"%LOCALAPPDATA%/Programs/Python/Python3*/python.exe",
				"%ProgramFiles%/Python3*/python.exe",
				"%ProgramFiles(x86)%/Python3*/python.exe",
				"C:/Python3*/python.exe",
				"py.exe",
			}},
			"python2": {Candidates: []string{
				"python2.exe",
				"python2.7.exe",
				"%LOCALAPPDATA%/Programs/Python/Python27/python.exe",
				"C:/Python27/python.exe",
			}},
			"node": {Candidates: []string{
				"node.exe",
				"nodejs.exe",
				"%ProgramFiles%/nodejs/node.exe",
				"%ProgramFiles(x86)%/nodejs/node.exe",
				"%APPDATA%/nvm/current/node.exe",
				"%NVM_SYMLINK%/node.exe",
				"%NVM_HOME%/*/node.exe",
			}},
			"deno": {Candidates: []string{
				"deno.exe",
				"%USERPROFILE%/.deno/bin/deno.exe",
				"%LOCALAPPDATA%/deno/bin/deno.exe",
			}},
			"bun": {Candidates: []string{
				"bun.exe",
				"%USERPROFILE%/.bun/bin/bun.exe",
			}},
			"bash": {Candidates: []string{
				"bash.exe",
				"%ProgramFiles%/Git/bin/bash.exe",
				"%ProgramFiles%/Git/usr/bin/bash.exe",
				"%ProgramFiles(x86)%/Git/bin/bash.exe",
				"%LOCALAPPDATA%/Programs/Git/bin/bash.exe",
				"C:/msys64/usr/bin/bash.exe",
				"C:/msys64/bin/bash.exe",
				"C:/cygwin64/bin/bash.exe",
				"%SystemDrive%/msys64/usr/bin/bash.exe",
			}, PathStyle: "posix"},
			"perl": {Candidates: []string{
				"perl.exe",
				"C:/Strawberry/perl/bin/perl.exe",
				"%ProgramFiles%/Strawberry/perl/bin/perl.exe",
				"%SystemDrive%/Strawberry/perl/bin/perl.exe",
				"C:/Perl64/bin/perl.exe",
			}},
			"ruby": {Candidates: []string{
				"ruby.exe",
				"%ProgramFiles%/Ruby*/bin/ruby.exe",
				"%ProgramFiles(x86)%/Ruby*/bin/ruby.exe",
				"C:/Ruby*/bin/ruby.exe",
			}},
			"php": {Candidates: []string{
				"php.exe",
				"C:/php/php.exe",
				"%ProgramFiles%/php/php.exe",
				"C:/xampp/php/php.exe",
				"C:/laragon/bin/php/php*/php.exe",
			}},
			"lua": {Candidates: []string{
				"lua.exe",
				"lua54.exe",
				"lua53.exe",
				"lua5.4.exe",
				"lua5.3.exe",
				"%ProgramFiles%/Lua/bin/lua.exe",
				"C:/Program Files/lua*/lua.exe",
			}},
			"pwsh": {Candidates: []string{
				"pwsh.exe",
				"%ProgramFiles%/PowerShell/7*/pwsh.exe",
				"%ProgramFiles(x86)%/PowerShell/7*/pwsh.exe",
			}},
			"powershell": {Candidates: []string{
				"powershell.exe",
				"%SystemRoot%/System32/WindowsPowerShell/v1.0/powershell.exe",
			}},
			"cmd": {Candidates: []string{
				"%COMSPEC%",
				"cmd.exe",
				"%SystemRoot%/System32/cmd.exe",
			}},
			"tclsh": {Candidates: []string{
				"tclsh.exe",
				"tclsh9*.exe",
				"%ProgramFiles%/Tcl/bin/tclsh.exe",
				"C:/Tcl/bin/tclsh.exe",
			}},
			"gawk": {Candidates: []string{
				"gawk.exe",
				"awk.exe",
				"%ProgramFiles%/Git/usr/bin/awk.exe",
				"C:/msys64/usr/bin/gawk.exe",
			}},
			"Rscript": {Candidates: []string{
				"Rscript.exe",
				"%ProgramFiles%/R/R-*/bin/Rscript.exe",
				"%ProgramFiles(x86)%/R/R-*/bin/Rscript.exe",
			}},
		},
		Aliases: map[string]string{
			"python3":  "python",
			"python3*": "python",
			"python2*": "python2",
			"sh":       "bash",
			"nodejs":   "node",
			"awk":      "gawk",
			"ruby*":    "ruby",
			"perl*":    "perl",
			"php*":     "php",
			"lua*":     "lua",
		},
		Extensions: map[string]string{
			".py":   "python",
			".pyw":  "python",
			".js":   "node",
			".mjs":  "node",
			".cjs":  "node",
			".rb":   "ruby",
			".pl":   "perl",
			".pm":   "perl",
			".php":  "php",
			".lua":  "lua",
			".sh":   "bash",
			".bash": "bash",
			".ps1":  "pwsh",
			".awk":  "gawk",
			".tcl":  "tclsh",
			".r":    "Rscript",
		},
	}
}

// mergeConfig overlays src on top of dst (src has higher priority).
func mergeConfig(dst, src *Config) {
	if dst == nil || src == nil {
		return
	}
	if src.ShebangArgsMode != "" {
		dst.ShebangArgsMode = src.ShebangArgsMode
	}
	if src.DefaultInterpreter != "" {
		dst.DefaultInterpreter = src.DefaultInterpreter
	}
	if len(src.SearchPath) > 0 {
		dst.SearchPath = append(append([]string{}, src.SearchPath...), dst.SearchPath...)
	}
	if len(src.Interpreters) > 0 {
		if dst.Interpreters == nil {
			dst.Interpreters = map[string]Interpreter{}
		}
		for k, v := range src.Interpreters {
			dst.Interpreters[k] = v
		}
	}
	if len(src.Aliases) > 0 {
		if dst.Aliases == nil {
			dst.Aliases = map[string]string{}
		}
		for k, v := range src.Aliases {
			dst.Aliases[k] = v
		}
	}
	if len(src.Extensions) > 0 {
		if dst.Extensions == nil {
			dst.Extensions = map[string]string{}
		}
		for k, v := range src.Extensions {
			dst.Extensions[strings.ToLower(k)] = v
		}
	}
}

// parseConfigData decodes and validates a YAML configuration file.
// Top-level keys starting with "_" or "$" are ignored and may be used as comments.
func parseConfigData(data []byte, path string) (*Config, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("%s: YAML 格式错误: %w", path, err)
	}
	if root.Kind == 0 || len(root.Content) == 0 {
		return &Config{}, nil
	}

	doc := &root
	if doc.Kind == yaml.DocumentNode {
		doc = doc.Content[0]
	}
	if doc.Kind == yaml.ScalarNode && doc.Tag == "!!null" {
		return &Config{}, nil
	}
	if doc.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: 配置根节点必须是映射（key: value）", path)
	}

	// Drop comment-style keys before strict decoding.
	filtered := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for i := 0; i+1 < len(doc.Content); i += 2 {
		key := doc.Content[i]
		if key.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("%s: 顶层键必须是字符串", path)
		}
		name := key.Value
		if name == "" || name[0] == '_' || name[0] == '$' {
			continue
		}
		filtered.Content = append(filtered.Content, key, doc.Content[i+1])
	}

	encoded, err := yaml.Marshal(filtered)
	if err != nil {
		return nil, fmt.Errorf("%s: 无法重新编码配置: %w", path, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(encoded))
	dec.KnownFields(true)
	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("%s: YAML 配置项错误: %w", path, err)
	}

	switch cfg.ShebangArgsMode {
	case "", "posix", "split":
	default:
		return nil, fmt.Errorf("%s: shebangArgsMode 只能是 \"posix\" 或 \"split\"，当前为 %q", path, cfg.ShebangArgsMode)
	}
	for name, in := range cfg.Interpreters {
		switch in.PathStyle {
		case "", "native", "posix":
		default:
			return nil, fmt.Errorf("%s: 解释器 %q 的 pathStyle 只能是 \"native\" 或 \"posix\"", path, name)
		}
	}
	return &cfg, nil
}

func userConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return "", errors.New("无法确定用户配置目录")
	}
	return filepath.Join(dir, "shebang", "config.yaml"), nil
}

// configTemplate is written by --init. It is a YAML document with comments.
const configTemplate = `# shebang 配置模板
# 可删除不需要的条目；本文件仅覆盖/扩展内置默认配置。
# 以 _ 或 $ 开头的键会被忽略，可当作注释。
# 路径支持 %环境变量%、$环境变量%、~ 和 * 通配；Windows 路径建议用单引号。

shebangArgsMode: posix
defaultInterpreter: ""
searchPath:
  - "%USERPROFILE%\\bin"

interpreters:
  python:
    candidates:
      - python.exe
      - python3.exe
      - "%LOCALAPPDATA%/Programs/Python/Python3*/python.exe"
      - "%ProgramFiles%/Python3*/python.exe"
      - py.exe

  node:
    candidates:
      - node.exe
      - "%ProgramFiles%/nodejs/node.exe"
    args: []

  bash:
    candidates:
      - bash.exe
      - "%ProgramFiles%/Git/bin/bash.exe"
    # posix = 把脚本路径转成正斜杠，适合 Git Bash / MSYS / Cygwin
    pathStyle: posix

  # 示例：给自定义解释器加固定参数
  my-tool:
    command: C:/tools/my-tool.exe
    args:
      - "--quiet"

aliases:
  "python3*": python
  sh: bash

extensions:
  .py: python
  .js: node
  .sh: bash
`

// pickConfigFile returns the first existing candidate (or the first candidate
// when none exist) so .yaml/.yml variants can coexist.
func pickConfigFile(paths ...string) string {
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}

// loadConfig builds the effective configuration, merging (lowest to highest):
// built-ins, ProgramData, a portable shebang.yaml next to the executable,
// the user config, and finally an explicitly requested file.
func loadConfig(explicit string) (*Config, []ConfigSource, error) {
	cfg := builtinConfig()
	sources := []ConfigSource{{Kind: "内置默认", Loaded: true}}

	var files []ConfigSource
	if pd := os.Getenv("ProgramData"); pd != "" {
		dir := filepath.Join(pd, "shebang")
		files = append(files, ConfigSource{Kind: "系统级", Path: pickConfigFile(
			filepath.Join(dir, "config.yaml"),
			filepath.Join(dir, "config.yml"),
		)})
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		files = append(files, ConfigSource{Kind: "exe 同目录", Path: pickConfigFile(
			filepath.Join(dir, "shebang.yaml"),
			filepath.Join(dir, "shebang.yml"),
		)})
	}
	if uc, err := os.UserConfigDir(); err == nil && uc != "" {
		dir := filepath.Join(uc, "shebang")
		files = append(files, ConfigSource{Kind: "用户级", Path: pickConfigFile(
			filepath.Join(dir, "config.yaml"),
			filepath.Join(dir, "config.yml"),
		)})
	}
	if explicit == "" {
		explicit = os.Getenv("SHEBANG_CONFIG")
	}
	if explicit != "" {
		files = append(files, ConfigSource{Kind: "显式指定", Path: expandPath(explicit), Required: true})
	}

	seen := map[string]bool{}
	for _, src := range files {
		key := strings.ToLower(filepath.Clean(src.Path))
		if seen[key] {
			continue
		}
		seen[key] = true

		data, err := os.ReadFile(src.Path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && !src.Required {
				sources = append(sources, src)
				continue
			}
			src.Err = err
			sources = append(sources, src)
			if src.Required {
				return nil, sources, fmt.Errorf("无法读取配置文件 %s: %w", src.Path, err)
			}
			continue
		}
		loaded, err := parseConfigData(data, src.Path)
		if err != nil {
			src.Err = err
			sources = append(sources, src)
			return nil, sources, err
		}
		mergeConfig(cfg, loaded)
		src.Loaded = true
		sources = append(sources, src)
	}
	return cfg, sources, nil
}

// interpreterEntry finds an interpreter definition by name (case-insensitive,
// also matching its basename and without ".exe").
func (c *Config) interpreterEntry(name string) (Interpreter, bool) {
	if in, ok := mapLookupFold(c.Interpreters, name); ok {
		return in, true
	}
	base := pathBase(name)
	if base != "" && base != name {
		if in, ok := mapLookupFold(c.Interpreters, base); ok {
			return in, true
		}
	}
	for _, candidate := range []string{trimExeSuffix(name), trimExeSuffix(base)} {
		if candidate == "" || candidate == name || candidate == base {
			continue
		}
		if in, ok := mapLookupFold(c.Interpreters, candidate); ok {
			return in, true
		}
	}
	return Interpreter{}, false
}

// aliasFor resolves a shebang token through the alias table, including glob
// patterns such as "python3*". The longest matching pattern wins.
func (c *Config) aliasFor(name string) (string, bool) {
	var candidates []string
	candidates = append(candidates, name)
	if base := pathBase(name); base != "" && base != name {
		candidates = append(candidates, base)
	}
	for _, base := range []string{name, pathBase(name)} {
		if trimmed := trimExeSuffix(base); trimmed != base && trimmed != "" {
			candidates = append(candidates, trimmed)
		}
	}

	for _, candidate := range candidates {
		if target, ok := mapLookupFold(c.Aliases, candidate); ok {
			return target, true
		}
	}

	bestLen := -1
	bestTarget := ""
	for pattern, target := range c.Aliases {
		if !hasGlobMeta(pattern) {
			continue
		}
		for _, candidate := range candidates {
			if patMatchFold(pattern, candidate) && len(pattern) > bestLen {
				bestLen = len(pattern)
				bestTarget = target
			}
		}
	}
	if bestLen >= 0 {
		return bestTarget, true
	}
	return "", false
}

func (c *Config) extensionKeys() []string {
	keys := make([]string, 0, len(c.Extensions))
	for ext := range c.Extensions {
		keys = append(keys, ext)
	}
	return keys
}

// searchDirectories returns configured search directories followed by PATH.
func (c *Config) searchDirectories() []string {
	var dirs []string
	for _, p := range c.SearchPath {
		if expanded := expandPath(p); expanded != "" {
			dirs = append(dirs, expanded)
		}
	}
	if pathEnv := os.Getenv("PATH"); pathEnv != "" {
		for _, dir := range filepath.SplitList(pathEnv) {
			dir = strings.Trim(strings.TrimSpace(dir), `"`)
			if dir == "" {
				continue
			}
			dirs = append(dirs, expandPath(dir))
		}
	}
	if os.Getenv("SystemRoot") != "" && filepath.Separator == '\\' {
		dirs = append(dirs, filepath.Join(os.Getenv("SystemRoot"), "System32"))
	}

	var out []string
	seen := map[string]bool{}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		key := dir
		if filepath.Separator == '\\' {
			key = strings.ToLower(dir)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, dir)
	}
	return out
}
