package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const maxRecursionDepth = 8

// Plan is a fully resolved invocation.
type Plan struct {
	ScriptPath  string   // real script file
	ScriptArg   string   // script path as passed to the interpreter
	ScriptArgs  []string // user arguments after the script
	Source      string   // where the interpreter came from
	ShebangLine string   // raw shebang, for diagnostics
	Token       string   // interpreter token from shebang/config
	Interpreter string   // resolved executable
	InterpArgs  []string // interpreter arguments before the script
	ViaEnv      bool
	IgnoreEnv   bool
	EnvSet      []string
	EnvUnset    []string
	PathStyle   string
	ChildEnv    []string
}

// Argv returns the full command line (interpreter first).
func (p *Plan) Argv() []string {
	argv := make([]string, 0, 2+len(p.InterpArgs)+len(p.ScriptArgs))
	argv = append(argv, p.Interpreter)
	argv = append(argv, p.InterpArgs...)
	argv = append(argv, p.ScriptArg)
	argv = append(argv, p.ScriptArgs...)
	return argv
}

type resolvedInterp struct {
	Path      string
	Args      []string
	PathStyle string
}

// resolvePlan turns a script path into everything needed to run it.
func resolvePlan(cfg *Config, selfPath, override, scriptName string, scriptArgs []string) (*Plan, error) {
	if depth := shebangDepth(); depth > maxRecursionDepth {
		return nil, fmt.Errorf("SHEBANG_LEVEL=%d，疑似解释器递归调用，已停止", depth)
	}

	scriptPath, err := locateScript(cfg, scriptName)
	if err != nil {
		return nil, err
	}

	sb, sbErr := readShebangFile(scriptPath)
	hasShebang := sbErr == nil && sb.HasShebang
	if sbErr != nil && !errors.Is(sbErr, errNoShebang) {
		return nil, fmt.Errorf("%s: %w", scriptPath, sbErr)
	}

	// Support `-i "python -u"` while keeping paths that contain spaces intact.
	var overrideArgs []string
	if override != "" {
		override = strings.TrimSpace(override)
		if override != "" {
			if _, ok := checkExecutableFile(expandPath(override)); !ok {
				fields, err := splitFields(override)
				if err != nil {
					return nil, fmt.Errorf("解析 --interpreter 失败: %w", err)
				}
				if len(fields) > 0 {
					override = fields[0]
					overrideArgs = fields[1:]
				}
			}
		}
	}

	var token, source string
	switch {
	case override != "":
		token, source = override, "命令行 --interpreter"
	case hasShebang:
		token, source = sb.Interpreter, "shebang"
	default:
		ext := strings.ToLower(filepath.Ext(scriptPath))
		if name, ok := mapLookupFold(cfg.Extensions, ext); ok && name != "" {
			token, source = name, "扩展名 "+ext+" 映射"
		}
	}
	if token == "" {
		if cfg.DefaultInterpreter != "" {
			token, source = cfg.DefaultInterpreter, "配置项 defaultInterpreter"
		}
	}
	if token == "" {
		return nil, fmt.Errorf(
			"%s: 未找到 shebang，也没有为扩展名 %q 配置解释器\n"+
				"提示: 在脚本首行添加 \"#!/usr/bin/env python3\"，或在配置文件的 extensions 中映射，或使用 -i/--interpreter 指定",
			scriptPath, filepath.Ext(scriptPath))
	}

	resolved, err := cfg.resolveInterpreter(token)
	if err != nil {
		return nil, fmt.Errorf("%s: 解析解释器 %q 失败: %w", scriptPath, token, err)
	}

	if selfPath != "" && samePath(resolved.Path, selfPath) {
		return nil, fmt.Errorf("%s: 解释器 %q 解析为 shebang 自身，会造成无限递归\n提示: 检查配置中的 interpreters/aliases 是否映射到了 shebang.exe", scriptPath, token)
	}

	interpArgs := append([]string{}, resolved.Args...)
	if override != "" {
		interpArgs = append(interpArgs, overrideArgs...)
	} else if hasShebang {
		if sb.ViaEnv {
			interpArgs = append(interpArgs, sb.Args...)
		} else if len(sb.Args) > 0 {
			if cfg.ShebangArgsMode == "split" {
				fields, err := splitFields(sb.Args[0])
				if err != nil {
					return nil, fmt.Errorf("%s: 解析 shebang 参数 %q 失败: %w", scriptPath, sb.Args[0], err)
				}
				interpArgs = append(interpArgs, fields...)
			} else {
				interpArgs = append(interpArgs, sb.Args...)
			}
		}
	}

	scriptArg := scriptPath
	if resolved.PathStyle == "posix" {
		scriptArg = filepath.ToSlash(scriptPath)
	}

	plan := &Plan{
		ScriptPath:  scriptPath,
		ScriptArg:   scriptArg,
		ScriptArgs:  append([]string{}, scriptArgs...),
		Source:      source,
		Token:       token,
		Interpreter: resolved.Path,
		InterpArgs:  interpArgs,
		ViaEnv:      sb.ViaEnv,
		IgnoreEnv:   sb.IgnoreEnv,
		EnvSet:      sb.EnvSet,
		EnvUnset:    sb.EnvUnset,
		PathStyle:   resolved.PathStyle,
		ChildEnv:    buildChildEnv(sb.EnvSet, sb.EnvUnset, sb.IgnoreEnv),
	}
	if hasShebang {
		plan.ShebangLine = sb.Line
	}
	return plan, nil
}

// resolveInterpreter follows aliases and then finds the executable.
// An explicit path in the shebang (`#!C:\Python312\python.exe`) takes
// priority over name-based aliases.
func (c *Config) resolveInterpreter(token string) (*resolvedInterp, error) {
	name := strings.TrimSpace(token)
	if name == "" {
		return nil, errors.New("解释器名称为空")
	}

	var entry Interpreter
	var candidates []string

	if direct, ok := directPathToken(name); ok {
		candidates = []string{direct}
		// Keep configured args/pathStyle for interpreters we know by basename.
		if in, found := c.interpreterEntry(pathBase(direct)); found {
			entry = in
		}
	} else {
		visited := map[string]bool{}
		chain := []string{name}
		for i := 0; i < 10; i++ {
			key := strings.ToLower(name)
			if visited[key] {
				return nil, fmt.Errorf("别名配置存在循环: %s", strings.Join(chain, " -> "))
			}
			visited[key] = true
			target, found := c.aliasFor(name)
			if !found || strings.EqualFold(target, name) {
				break
			}
			name = target
			chain = append(chain, name)
		}

		candidates = []string{name}
		if in, found := c.interpreterEntry(name); found {
			entry = in
			if names := in.names(); len(names) > 0 {
				candidates = names
			}
		}
	}

	exe, err := findExecutable(c, candidates)
	if err != nil {
		return nil, err
	}

	style := entry.PathStyle
	if style == "" {
		style = autoPathStyle(exe)
	}
	return &resolvedInterp{Path: exe, Args: entry.Args, PathStyle: style}, nil
}

// directPathToken reports whether the shebang token should be used as a
// literal path instead of being resolved through aliases.
func directPathToken(name string) (string, bool) {
	if !looksLikePath(name) {
		return "", false
	}
	if _, ok := checkExecutableFile(expandPath(name)); ok {
		return name, true
	}
	// Unknown Windows-style paths should fail loudly rather than silently
	// fall back to a same-named interpreter on PATH.
	if filepath.VolumeName(name) != "" || strings.ContainsRune(name, '\\') {
		return name, true
	}
	return "", false
}

// autoPathStyle treats POSIX shells as needing forward-slash script paths.
func autoPathStyle(exe string) string {
	if runtime.GOOS != "windows" {
		return "native"
	}
	switch strings.ToLower(trimExeSuffix(pathBase(exe))) {
	case "bash", "sh", "zsh", "dash", "ksh", "mksh", "ash", "fish", "busybox", "env":
		return "posix"
	}
	return "native"
}

// locateScript finds the script file, trying the configured extensions and
// the search path when the given name is not directly usable.
func locateScript(cfg *Config, name string) (string, error) {
	expanded := expandPath(strings.TrimSpace(name))
	if expanded == "" {
		return "", errors.New("未指定脚本文件")
	}

	try := func(p string) (string, bool) {
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			return "", false
		}
		if abs, err := filepath.Abs(p); err == nil {
			return abs, true
		}
		return p, true
	}

	tried := []string{expanded}
	if path, ok := try(expanded); ok {
		return path, nil
	}

	extensions := cfg.extensionKeys()
	variants := []string{}
	if filepath.Ext(expanded) == "" {
		for _, ext := range extensions {
			variants = append(variants, expanded+ext)
		}
	}
	for _, variant := range variants {
		tried = append(tried, variant)
		if path, ok := try(variant); ok {
			return path, nil
		}
	}

	if !filepath.IsAbs(expanded) {
		for _, dir := range cfg.searchDirectories() {
			for _, variant := range append([]string{expanded}, variants...) {
				candidate := filepath.Join(dir, variant)
				tried = append(tried, candidate)
				if path, ok := try(candidate); ok {
					return path, nil
				}
			}
		}
	}

	if len(tried) > 12 {
		tried = append(tried[:12], fmt.Sprintf("... 共 %d 个位置", len(tried)))
	}
	return "", fmt.Errorf("找不到脚本 %q（已尝试当前目录及 PATH）\n  尝试过的位置: %s", name, strings.Join(tried, ", "))
}
