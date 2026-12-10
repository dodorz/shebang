package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type cliOptions struct {
	configPath    string
	interpreter   string
	which         bool
	list          bool
	initConfig    bool
	printDefaults bool
	initPath      string
	force         bool
	help          bool
	version       bool
	script        string
	scriptArgs    []string
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "shebang: %v\n\n使用 --help 查看用法\n", err)
		return 2
	}

	switch {
	case opts.help:
		printUsage(os.Stdout)
		return 0
	case opts.version:
		fmt.Printf("shebang %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return 0
	case opts.printDefaults:
		data, err := json.MarshalIndent(builtinConfig(), "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "shebang: %v\n", err)
			return 1
		}
		fmt.Fprintf(os.Stdout, "%s\n", data)
		return 0
	case opts.initConfig:
		path := opts.initPath
		if path == "" {
			p, err := userConfigPath()
			if err != nil {
				fmt.Fprintf(os.Stderr, "shebang: %v\n", err)
				return 1
			}
			path = p
		}
		path = expandPath(path)
		if err := writeConfigTemplate(path, opts.force); err != nil {
			fmt.Fprintf(os.Stderr, "shebang: %v\n", err)
			return 1
		}
		fmt.Printf("已生成配置模板: %s\n", path)
		return 0
	}

	if opts.script == "" && !opts.list {
		printUsage(os.Stderr)
		return 2
	}

	cfg, sources, err := loadConfig(opts.configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "shebang: 配置错误: %v\n", err)
		return 2
	}

	if opts.list {
		printConfig(os.Stdout, cfg, sources)
		return 0
	}

	selfPath, _ := os.Executable()
	plan, err := resolvePlan(cfg, selfPath, opts.interpreter, opts.script, opts.scriptArgs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "shebang: %v\n", err)
		return 127
	}

	if opts.which {
		printPlan(os.Stdout, plan)
		return 0
	}

	code, err := runPlan(plan)
	if err != nil {
		fmt.Fprintf(os.Stderr, "shebang: %v\n", err)
		if code == 0 {
			code = 126
		}
	}
	return code
}

func parseArgs(args []string) (cliOptions, error) {
	var opts cliOptions
	i := 0
	for i < len(args) {
		arg := args[i]
		if arg == "--" {
			i++
			break
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			break
		}

		name, value, hasValue := strings.Cut(arg, "=")
		nextValue := func(opt string) (string, error) {
			if hasValue {
				return value, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("选项 %s 需要一个参数", opt)
			}
			i++
			return args[i], nil
		}

		var err error
		switch name {
		case "-h", "--help":
			opts.help = true
		case "-V", "--version":
			opts.version = true
		case "-n", "--which", "--print":
			opts.which = true
		case "-l", "--list":
			opts.list = true
		case "--print-defaults":
			opts.printDefaults = true
		case "--force":
			opts.force = true
		case "-c", "--config":
			opts.configPath, err = nextValue(name)
		case "-i", "--interpreter":
			opts.interpreter, err = nextValue(name)
		case "--init":
			opts.initConfig = true
			if hasValue && value != "" {
				opts.initPath = value
			} else if !hasValue && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				opts.initPath = args[i]
			}
		default:
			return opts, fmt.Errorf("未知选项 %q（脚本自身的参数请写在脚本名之后，或用 -- 分隔）", arg)
		}
		if err != nil {
			return opts, err
		}
		i++
	}

	if i < len(args) {
		opts.script = args[i]
		opts.scriptArgs = args[i+1:]
	}
	return opts, nil
}

func writeConfigTemplate(path string, force bool) error {
	if !force {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("文件已存在: %s（使用 --force 覆盖）", path)
		}
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, []byte(configTemplate), 0o644)
}

func printConfig(out io.Writer, cfg *Config, sources []ConfigSource) {
	fmt.Fprintln(out, "配置来源（越靠后优先级越高）:")
	for _, src := range sources {
		path := src.Path
		if path == "" {
			path = "(代码内置)"
		}
		status := "未找到"
		switch {
		case src.Err != nil:
			status = "错误: " + src.Err.Error()
		case src.Loaded:
			status = "已加载"
		}
		fmt.Fprintf(out, "  [%s] %s  (%s)\n", src.Kind, path, status)
	}

	fmt.Fprintf(out, "\n解释器（生效配置）:\n")
	for _, name := range sortedKeys(cfg.Interpreters) {
		entry := cfg.Interpreters[name]
		candidates := entry.names()
		if len(candidates) == 0 {
			candidates = []string{name}
		}
		exe, err := findExecutable(cfg, candidates)
		mark := "×"
		if err == nil {
			mark = "√"
		}
		fmt.Fprintf(out, "  %s %-12s args=%v\n", mark, name, entry.Args)
		for _, candidate := range candidates {
			fmt.Fprintf(out, "      %s\n", expandPath(candidate))
		}
		if err == nil {
			fmt.Fprintf(out, "      => %s\n", exe)
		}
	}

	fmt.Fprintf(out, "\n别名:\n")
	for _, name := range sortedKeys(cfg.Aliases) {
		fmt.Fprintf(out, "  %s -> %s\n", name, cfg.Aliases[name])
	}

	fmt.Fprintf(out, "\n扩展名映射:\n")
	for _, ext := range sortedKeys(cfg.Extensions) {
		fmt.Fprintf(out, "  %s -> %s\n", ext, cfg.Extensions[ext])
	}

	fmt.Fprintf(out, "\n其他: shebangArgsMode=%s defaultInterpreter=%q\n", cfg.ShebangArgsMode, cfg.DefaultInterpreter)
}

func printPlan(out io.Writer, plan *Plan) {
	fmt.Fprintf(out, "来源      : %s\n", plan.Source)
	if plan.ShebangLine != "" {
		fmt.Fprintf(out, "Shebang   : %s\n", plan.ShebangLine)
	}
	fmt.Fprintf(out, "解释器    : %s\n", plan.Interpreter)
	if len(plan.InterpArgs) > 0 {
		fmt.Fprintf(out, "解释器参数: %s\n", strings.Join(plan.InterpArgs, " "))
	}
	fmt.Fprintf(out, "脚本      : %s\n", plan.ScriptArg)
	if len(plan.ScriptArgs) > 0 {
		fmt.Fprintf(out, "脚本参数  : %s\n", strings.Join(plan.ScriptArgs, " "))
	}
	if len(plan.EnvSet) > 0 {
		fmt.Fprintf(out, "环境设置  : %s\n", strings.Join(plan.EnvSet, " "))
	}
	if len(plan.EnvUnset) > 0 {
		fmt.Fprintf(out, "环境删除  : %s\n", strings.Join(plan.EnvUnset, " "))
	}
	fmt.Fprintf(out, "命令行    : %s\n", formatArgv(plan.Argv()))
}

func formatArgv(argv []string) string {
	parts := make([]string, len(argv))
	for i, arg := range argv {
		parts[i] = quoteArg(arg)
	}
	return strings.Join(parts, " ")
}

func quoteArg(arg string) string {
	if arg == "" {
		return `""`
	}
	if !strings.ContainsAny(arg, " \t\"") {
		return arg
	}
	return `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
}

const usageText = `shebang — Windows 通用 shebang 启动器

用法:
  shebang [选项] <脚本> [脚本参数...]
  shebang --which <脚本> [脚本参数...]
  shebang --list
  shebang --init [配置文件路径]

选项:
  -c, --config <路径>        使用指定的配置文件（优先级最高）
  -i, --interpreter <名称>   忽略脚本 shebang，强制使用指定解释器（可用 "名称 参数" 形式）
  -n, --which                只显示解析结果，不执行脚本
  -l, --list                 列出配置来源、解释器和别名
      --print-defaults       输出完整的内置默认配置（JSON）
      --init [路径]          生成示例配置文件（默认写入用户配置目录）
      --force                配合 --init 使用，允许覆盖已存在的文件
  -V, --version              显示版本
  -h, --help                 显示本帮助

示例:
  shebang .\build.sh
  shebang .\tool.py --verbose
  shebang -i node .\entry
  shebang --which .\deploy.rb
  set SHEBANG_CONFIG=C:\conf\shebang.json

说明:
  * 本程序读取脚本首行 shebang（支持 /usr/bin/env、env -S、Windows 风格路径），
    按配置文件把解释器名称翻译成 Windows 下的真实路径后启动。
  * 脚本自身参数请放在脚本名之后；以 "-" 开头的脚本参数不会被本程序解析。
  * 退出码原样返回；解释器或脚本找不到时返回 127。
`

func printUsage(out io.Writer) {
	fmt.Fprint(out, usageText)
}
