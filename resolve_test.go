package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeExecutable(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeScript(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func toolConfig(interp string) *Config {
	return &Config{
		ShebangArgsMode: "posix",
		Interpreters: map[string]Interpreter{
			"faketool": {Candidates: []string{interp}, Args: []string{"-q"}},
		},
		Aliases:    map[string]string{"fake*": "faketool"},
		Extensions: map[string]string{".pyz": "faketool"},
	}
}

func TestResolvePlanShebangViaEnv(t *testing.T) {
	dir := t.TempDir()
	interp := makeExecutable(t, dir, "faketool")
	script := writeScript(t, dir, "hello", "#!/usr/bin/env faketool\nprint('hi')\n")
	cfg := toolConfig(interp)

	plan, err := resolvePlan(cfg, "", "", script, []string{"arg1", "a b"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Interpreter != interp {
		t.Errorf("Interpreter = %q, want %q", plan.Interpreter, interp)
	}
	if !equalStrings(plan.InterpArgs, []string{"-q"}) {
		t.Errorf("InterpArgs = %q", plan.InterpArgs)
	}
	if !equalStrings(plan.ScriptArgs, []string{"arg1", "a b"}) {
		t.Errorf("ScriptArgs = %q", plan.ScriptArgs)
	}
	if plan.Source != "shebang" {
		t.Errorf("Source = %q", plan.Source)
	}
	if !equalStrings(plan.Argv(), []string{interp, "-q", script, "arg1", "a b"}) {
		t.Errorf("Argv = %q", plan.Argv())
	}
}

func TestResolvePlanEnvSplitAndAssignments(t *testing.T) {
	dir := t.TempDir()
	interp := makeExecutable(t, dir, "faketool")
	cfg := toolConfig(interp)

	script := writeScript(t, dir, "split", "#!/usr/bin/env -S FOO=1 faketool --flag\n")
	plan, err := resolvePlan(cfg, "", "", script, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !equalStrings(plan.InterpArgs, []string{"-q", "--flag"}) {
		t.Errorf("InterpArgs = %q", plan.InterpArgs)
	}
	if !equalStrings(plan.EnvSet, []string{"FOO=1"}) {
		t.Errorf("EnvSet = %q", plan.EnvSet)
	}
	if !plan.ViaEnv {
		t.Error("ViaEnv should be true")
	}
	if got := envValue(plan.ChildEnv, "FOO"); got != "1" {
		t.Errorf("child FOO = %q", got)
	}
}

func TestResolvePlanPosixAndSplitArguments(t *testing.T) {
	dir := t.TempDir()
	interp := makeExecutable(t, dir, "faketool")
	script := writeScript(t, dir, "posix", "#!/usr/bin/faketool -x -y\n")

	cfg := toolConfig(interp)
	plan, err := resolvePlan(cfg, "", "", script, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !equalStrings(plan.InterpArgs, []string{"-q", "-x -y"}) {
		t.Errorf("posix args = %q", plan.InterpArgs)
	}

	cfg.ShebangArgsMode = "split"
	plan, err = resolvePlan(cfg, "", "", script, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !equalStrings(plan.InterpArgs, []string{"-q", "-x", "-y"}) {
		t.Errorf("split args = %q", plan.InterpArgs)
	}
}

func TestResolvePlanAliasAndExtension(t *testing.T) {
	dir := t.TempDir()
	interp := makeExecutable(t, dir, "faketool")
	cfg := toolConfig(interp)

	script := writeScript(t, dir, "aliased", "#!/usr/bin/env fake-tool\n")
	plan, err := resolvePlan(cfg, "", "", script, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Interpreter != interp {
		t.Errorf("Interpreter = %q", plan.Interpreter)
	}

	script = writeScript(t, dir, "tool.pyz", "print('no shebang')\n")
	plan, err = resolvePlan(cfg, "", "", script, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Source != "扩展名 .pyz 映射" {
		t.Errorf("Source = %q", plan.Source)
	}
}

func TestResolveExplicitPathShebang(t *testing.T) {
	dir := t.TempDir()
	direct := makeExecutable(t, dir, "explicit-tool")
	other := makeExecutable(t, dir, "other-tool")
	script := writeScript(t, dir, "explicit", "#!"+filepath.ToSlash(direct)+" -u\n")
	cfg := &Config{
		ShebangArgsMode: "posix",
		Interpreters: map[string]Interpreter{
			"explicit-tool": {Candidates: []string{other}, Args: []string{"-q"}},
		},
	}

	plan, err := resolvePlan(cfg, "", "", script, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !samePath(plan.Interpreter, direct) {
		t.Errorf("explicit path should win, got %q, want %q", plan.Interpreter, direct)
	}
	if !equalStrings(plan.InterpArgs, []string{"-q", "-u"}) {
		t.Errorf("InterpArgs = %q", plan.InterpArgs)
	}
}

func TestResolvePlanOverride(t *testing.T) {
	dir := t.TempDir()
	interp := makeExecutable(t, dir, "faketool")
	script := writeScript(t, dir, "script", "#!/usr/bin/env other --ignored\n")
	cfg := toolConfig(interp)

	plan, err := resolvePlan(cfg, "", "faketool --override", script, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !equalStrings(plan.InterpArgs, []string{"-q", "--override"}) {
		t.Errorf("InterpArgs = %q", plan.InterpArgs)
	}
	if plan.Source != "命令行 --interpreter" {
		t.Errorf("Source = %q", plan.Source)
	}
}

func TestResolvePlanRecursionGuard(t *testing.T) {
	dir := t.TempDir()
	interp := makeExecutable(t, dir, "faketool")
	script := writeScript(t, dir, "loop", "#!/usr/bin/env faketool\n")
	cfg := toolConfig(interp)

	if _, err := resolvePlan(cfg, interp, "", script, nil); err == nil || !strings.Contains(err.Error(), "无限递归") {
		t.Fatalf("self recursion err = %v", err)
	}

	t.Setenv("SHEBANG_LEVEL", "9")
	if _, err := resolvePlan(cfg, "", "", script, nil); err == nil || !strings.Contains(err.Error(), "递归调用") {
		t.Fatalf("depth guard err = %v", err)
	}
}

func TestLocateScript(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "build.sh", "#!/bin/sh\n")

	t.Run("by extension", func(t *testing.T) {
		cfg := &Config{Extensions: map[string]string{".sh": "bash"}}
		got, err := locateScript(cfg, filepath.Join(dir, "build"))
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Join(dir, "build.sh") {
			t.Errorf("got = %q", got)
		}
	})

	t.Run("on PATH", func(t *testing.T) {
		writeScript(t, dir, "pathonly-xyz.sh", "#!/bin/sh\n")
		t.Setenv("PATH", dir)
		cfg := &Config{}
		got, err := locateScript(cfg, "pathonly-xyz.sh")
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Join(dir, "pathonly-xyz.sh") {
			t.Errorf("got = %q", got)
		}
	})

	t.Run("not found", func(t *testing.T) {
		cfg := &Config{}
		_, err := locateScript(cfg, filepath.Join(dir, "missing.sh"))
		if err == nil || !strings.Contains(err.Error(), "找不到脚本") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestFindExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := makeExecutable(t, dir, "faketool")

	cfg := &Config{}
	got, err := findExecutable(cfg, []string{exe})
	if err != nil {
		t.Fatal(err)
	}
	if got != exe {
		t.Errorf("got = %q", got)
	}

	t.Setenv("PATH", dir)
	got, err = findExecutable(cfg, []string{"faketool"})
	if err != nil {
		t.Fatal(err)
	}
	if got != exe {
		t.Errorf("PATH search got = %q", got)
	}

	_, err = findExecutable(cfg, []string{"no-such-tool-xyz"})
	var notFound *interpNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %v, want interpNotFoundError", err)
	}

	// Glob candidates with an absolute pattern.
	got, err = findExecutable(cfg, []string{filepath.Join(dir, "fake*")})
	if err != nil || got != exe {
		t.Errorf("glob got = %q, err = %v", got, err)
	}

	// Glob candidates are also expanded inside PATH directories.
	got, err = findExecutable(cfg, []string{"fake*"})
	if err != nil || got != exe {
		t.Errorf("PATH glob got = %q, err = %v", got, err)
	}
}

func TestBuildChildEnv(t *testing.T) {
	t.Setenv("SHEBANG_TEST_KEEP", "old")
	t.Setenv("SHEBANG_TEST_REMOVE", "x")
	t.Setenv("SHEBANG_LEVEL", "3")

	env := buildChildEnv([]string{"SHEBANG_TEST_KEEP=new", "NEW_VAR=1"}, []string{"SHEBANG_TEST_REMOVE"}, false)
	if got := envValue(env, "SHEBANG_TEST_KEEP"); got != "new" {
		t.Errorf("SHEBANG_TEST_KEEP = %q", got)
	}
	if got := envValue(env, "SHEBANG_TEST_REMOVE"); got != "" {
		t.Errorf("SHEBANG_TEST_REMOVE should be removed, got %q", got)
	}
	if got := envValue(env, "NEW_VAR"); got != "1" {
		t.Errorf("NEW_VAR = %q", got)
	}
	if got := envValue(env, "SHEBANG_LEVEL"); got != "4" {
		t.Errorf("SHEBANG_LEVEL = %q", got)
	}

	env = buildChildEnv(nil, nil, true)
	if got := envValue(env, "PATH"); got == "" {
		t.Error("minimal env should keep PATH")
	}
	if got := envValue(env, "SHEBANG_TEST_KEEP"); got != "" {
		t.Errorf("ignoreEnv should drop SHEBANG_TEST_KEEP, got %q", got)
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		args       []string
		script     string
		scriptArgs []string
		which      bool
		interp     string
		config     string
		wantErr    bool
	}{
		{args: []string{"script.py", "-x", "--flag"}, script: "script.py", scriptArgs: []string{"-x", "--flag"}},
		{args: []string{"-n", "script.py"}, script: "script.py", which: true},
		{args: []string{"-i", "node", "--", "script"}, script: "script", interp: "node"},
		{args: []string{"-i=node", "script"}, script: "script", interp: "node"},
		{args: []string{"-c", "cfg.json", "script"}, script: "script", config: "cfg.json"},
		{args: []string{"--bad", "script"}, script: "script", wantErr: true},
	}
	for _, tt := range tests {
		opts, err := parseArgs(tt.args)
		if tt.wantErr {
			if err == nil {
				t.Errorf("parseArgs(%q) expected error", tt.args)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseArgs(%q) error: %v", tt.args, err)
			continue
		}
		if opts.script != tt.script || !equalStrings(opts.scriptArgs, tt.scriptArgs) {
			t.Errorf("parseArgs(%q) script=%q args=%q", tt.args, opts.script, opts.scriptArgs)
		}
		if opts.which != tt.which || opts.interpreter != tt.interp || opts.configPath != tt.config {
			t.Errorf("parseArgs(%q) opts=%+v", tt.args, opts)
		}
	}
}

func envValue(env []string, name string) string {
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if envNameEqual(k, name) {
			return v
		}
	}
	return ""
}
