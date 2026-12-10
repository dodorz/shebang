package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseConfigData(t *testing.T) {
	t.Run("valid with shorthands", func(t *testing.T) {
		data := []byte(`
_comment: ignored
$schema: ignored
shebangArgsMode: split
defaultInterpreter: python
searchPath:
  - "%USERPROFILE%/bin"
interpreters:
  str: tool.exe
  arr:
    - a.exe
    - b.exe
  obj:
    command: c.exe
    candidates:
      - d.exe
    args:
      - --x
    pathStyle: posix
aliases:
  "py*": python
extensions:
  .PY: python
`)
		cfg, err := parseConfigData(data, "test.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if cfg.ShebangArgsMode != "split" || cfg.DefaultInterpreter != "python" {
			t.Fatalf("unexpected cfg: %+v", cfg)
		}
		if got := cfg.Interpreters["str"].names(); !equalStrings(got, []string{"tool.exe"}) {
			t.Errorf("str names = %q", got)
		}
		if got := cfg.Interpreters["arr"].names(); !equalStrings(got, []string{"a.exe", "b.exe"}) {
			t.Errorf("arr names = %q", got)
		}
		if got := cfg.Interpreters["obj"].names(); !equalStrings(got, []string{"c.exe", "d.exe"}) {
			t.Errorf("obj names = %q", got)
		}
		if got := cfg.Interpreters["obj"].Args; !equalStrings(got, []string{"--x"}) {
			t.Errorf("obj args = %q", got)
		}
		if cfg.Interpreters["obj"].PathStyle != "posix" {
			t.Errorf("pathStyle = %q", cfg.Interpreters["obj"].PathStyle)
		}
	})

	t.Run("inline and quoted values", func(t *testing.T) {
		data := []byte(`
interpreters:
  python: ["python.exe", "python3.exe"]
  bash:
    candidates: ["bash.exe", 'C:\Program Files\Git\bin\bash.exe']
    pathStyle: posix
aliases: {sh: bash, "python3*": python}
defaultInterpreter:
extensions:
  ".py": python
`)
		cfg, err := parseConfigData(data, "test.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.Interpreters["python"].names(); !equalStrings(got, []string{"python.exe", "python3.exe"}) {
			t.Errorf("python = %q", got)
		}
		if got := cfg.Interpreters["bash"].names(); len(got) != 2 || got[1] != `C:\Program Files\Git\bin\bash.exe` {
			t.Errorf("bash = %q", got)
		}
		if cfg.Aliases["sh"] != "bash" || cfg.Aliases["python3*"] != "python" {
			t.Errorf("aliases = %v", cfg.Aliases)
		}
		if cfg.DefaultInterpreter != "" {
			t.Errorf("defaultInterpreter = %q", cfg.DefaultInterpreter)
		}
	})

	t.Run("null and empty", func(t *testing.T) {
		for _, data := range []string{"", "# only comments\n", "null\n", "{}\n"} {
			cfg, err := parseConfigData([]byte(data), "empty.yaml")
			if err != nil {
				t.Fatalf("%q: %v", data, err)
			}
			if cfg == nil {
				t.Fatalf("%q: nil cfg", data)
			}
		}
	})

	t.Run("unknown key", func(t *testing.T) {
		_, err := parseConfigData([]byte("unknown: 1\n"), "test.yaml")
		if err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("non-mapping root", func(t *testing.T) {
		_, err := parseConfigData([]byte("- a\n- b\n"), "test.yaml")
		if err == nil || !strings.Contains(err.Error(), "映射") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("unknown interpreter field", func(t *testing.T) {
		_, err := parseConfigData([]byte("interpreters:\n  x:\n    candidate: y\n"), "test.yaml")
		if err == nil || !strings.Contains(err.Error(), "未知字段") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("bad args mode", func(t *testing.T) {
		_, err := parseConfigData([]byte("shebangArgsMode: weird\n"), "test.yaml")
		if err == nil || !strings.Contains(err.Error(), "shebangArgsMode") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("bad yaml", func(t *testing.T) {
		_, err := parseConfigData([]byte("foo: [\n"), "test.yaml")
		if err == nil || !strings.Contains(err.Error(), "YAML") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestMergeConfig(t *testing.T) {
	dst := &Config{
		Interpreters: map[string]Interpreter{"python": {Candidates: []string{"builtin.exe"}}},
		Aliases:      map[string]string{"sh": "bash"},
		Extensions:   map[string]string{".py": "python"},
		SearchPath:   []string{"/old"},
	}
	src := &Config{
		Interpreters: map[string]Interpreter{"python": {Candidates: []string{"user.exe"}}},
		Aliases:      map[string]string{"sh": "bash", "py": "python"},
		Extensions:   map[string]string{".PY": "python", ".js": "node"},
		SearchPath:   []string{"/new"},
	}
	mergeConfig(dst, src)

	if got := dst.Interpreters["python"].names(); !equalStrings(got, []string{"user.exe"}) {
		t.Errorf("python = %q", got)
	}
	if dst.Aliases["py"] != "python" {
		t.Errorf("aliases = %v", dst.Aliases)
	}
	if dst.Extensions[".py"] != "python" || dst.Extensions[".js"] != "node" {
		t.Errorf("extensions = %v", dst.Extensions)
	}
	if !equalStrings(dst.SearchPath, []string{"/new", "/old"}) {
		t.Errorf("searchPath = %q", dst.SearchPath)
	}
}

func TestAliasFor(t *testing.T) {
	cfg := builtinConfig()
	tests := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{in: "python3", want: "python", wantOK: true},
		{in: "python3.13", want: "python", wantOK: true},
		{in: "Python3.EXE", want: "python", wantOK: true},
		{in: "/usr/bin/python3.11", want: "python", wantOK: true},
		{in: "sh", want: "bash", wantOK: true},
		{in: "/bin/sh", want: "bash", wantOK: true},
		{in: "node", wantOK: false},
		{in: "bash", wantOK: false},
	}
	for _, tt := range tests {
		got, ok := cfg.aliasFor(tt.in)
		if ok != tt.wantOK || (ok && got != tt.want) {
			t.Errorf("aliasFor(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestInterpreterEntry(t *testing.T) {
	cfg := builtinConfig()
	for _, name := range []string{"python", "Python", "PYTHON.EXE", `C:\Python312\python.exe`} {
		if _, ok := cfg.interpreterEntry(name); !ok {
			t.Errorf("interpreterEntry(%q) not found", name)
		}
	}
	if _, ok := cfg.interpreterEntry("does-not-exist"); ok {
		t.Error("unexpected match")
	}
}

func TestExpandPath(t *testing.T) {
	t.Setenv("SHEBANG_TEST_VAR", "C:/tools")
	tests := []struct {
		in, want string
	}{
		{in: "%SHEBANG_TEST_VAR%/bin", want: "C:/tools/bin"},
		{in: "$SHEBANG_TEST_VAR/bin", want: "C:/tools/bin"},
		{in: "${SHEBANG_TEST_VAR}/bin", want: "C:/tools/bin"},
		{in: "%SHEBANG_MISSING_VAR%/bin", want: "%SHEBANG_MISSING_VAR%/bin"},
	}
	for _, tt := range tests {
		if got := expandPath(tt.in); got != tt.want {
			t.Errorf("expandPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestLoadConfigExplicit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(`
interpreters:
  mytool:
    candidates:
      - C:/tools/mytool.exe
    args:
      - "-q"
extensions:
  .MY: mytool
`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, sources, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Interpreters["mytool"].names(); !equalStrings(got, []string{"C:/tools/mytool.exe"}) {
		t.Errorf("mytool = %q", got)
	}
	if cfg.Extensions[".my"] != "mytool" {
		t.Errorf("extensions = %v", cfg.Extensions)
	}
	if cfg.Aliases["python3"] != "python" {
		t.Errorf("builtin aliases should remain: %v", cfg.Aliases)
	}
	found := false
	for _, src := range sources {
		if src.Kind == "显式指定" && src.Loaded {
			found = true
		}
	}
	if !found {
		t.Errorf("explicit source not marked loaded: %+v", sources)
	}
}

func TestLoadConfigPrefersYamlOverYml(t *testing.T) {
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "config.yaml")
	ymlPath := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(ymlPath, []byte("defaultInterpreter: yml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if picked := pickConfigFile(yamlPath, ymlPath); picked != ymlPath {
		t.Errorf("pickConfigFile = %q, want %q", picked, ymlPath)
	}
	if err := os.WriteFile(yamlPath, []byte("defaultInterpreter: yaml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if picked := pickConfigFile(yamlPath, ymlPath); picked != yamlPath {
		t.Errorf("pickConfigFile = %q, want %q", picked, yamlPath)
	}
}

func TestLoadConfigMissingExplicit(t *testing.T) {
	_, _, err := loadConfig(filepath.Join(t.TempDir(), "nope.yaml"))
	if err == nil {
		t.Fatal("expected error for missing explicit config")
	}
}

func TestBundledConfigFiles(t *testing.T) {
	data, err := os.ReadFile("config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := parseConfigData(data, "config.example.yaml")
	if err != nil {
		t.Fatalf("config.example.yaml 无法解析: %v", err)
	}
	if len(cfg.Interpreters) == 0 || len(cfg.Extensions) == 0 {
		t.Errorf("config.example.yaml 内容不完整: %+v", cfg)
	}

	if _, err := parseConfigData([]byte(configTemplate), "template"); err != nil {
		t.Fatalf("内置配置模板无法解析: %v", err)
	}
}

func TestConfigTemplateDefaultLoader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.yaml")
	if err := writeConfigTemplate(path, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseConfigData(data, path); err != nil {
		t.Fatalf("generated template cannot be parsed: %v", err)
	}
	if err := writeConfigTemplate(path, false); err == nil {
		t.Fatal("expected refusal to overwrite")
	}
	if err := writeConfigTemplate(path, true); err != nil {
		t.Fatalf("force overwrite failed: %v", err)
	}
}
