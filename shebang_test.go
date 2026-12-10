package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseShebangLine(t *testing.T) {
	tests := []struct {
		name       string
		line       string
		hasShebang bool
		interp     string
		args       []string
		viaEnv     bool
		envSet     []string
		envUnset   []string
		ignoreEnv  bool
		errSubstr  string
	}{
		{name: "env python3", line: "#!/usr/bin/env python3", hasShebang: true, interp: "python3", viaEnv: true},
		{name: "posix bash", line: "#!/bin/bash", hasShebang: true, interp: "/bin/bash"},
		{name: "bash -e", line: "#!/bin/bash -e", hasShebang: true, interp: "/bin/bash", args: []string{"-e"}},
		{name: "python -u", line: "#!/usr/bin/python3 -u", hasShebang: true, interp: "/usr/bin/python3", args: []string{"-u"}},
		{name: "env -S split", line: "#!/usr/bin/env -S python3 -u", hasShebang: true, interp: "python3", args: []string{"-u"}, viaEnv: true},
		{name: "env --split-string", line: `#!/usr/bin/env --split-string="node --experimental-vm-modules"`, hasShebang: true, interp: "node", args: []string{"--experimental-vm-modules"}, viaEnv: true},
		{name: "windows path", line: `#!C:\Python312\python.exe -u`, hasShebang: true, interp: `C:\Python312\python.exe`, args: []string{"-u"}},
		{name: "quoted windows path", line: `#!"C:\Program Files\Python\python.exe" -u`, hasShebang: true, interp: `C:\Program Files\Python\python.exe`, args: []string{"-u"}},
		{name: "quoted env", line: `#!"/usr/bin/env" python3`, hasShebang: true, interp: "python3", viaEnv: true},
		{name: "unterminated quote", line: `#!"C:\Program Files\Python`, hasShebang: true, errSubstr: "引号未闭合"},
		{name: "env assignments", line: `#!/usr/bin/env FOO=1 "BAR=a b" python3`, hasShebang: true, interp: "python3", viaEnv: true, envSet: []string{"FOO=1", "BAR=a b"}},
		{name: "env unset", line: `#!/usr/bin/env -u PYTHONHOME python3`, hasShebang: true, interp: "python3", viaEnv: true, envUnset: []string{"PYTHONHOME"}},
		{name: "env ignore", line: `#!/usr/bin/env -i python3`, hasShebang: true, interp: "python3", viaEnv: true, ignoreEnv: true},
		{name: "bom", line: "\ufeff#!/usr/bin/env node", hasShebang: true, interp: "node", viaEnv: true},
		{name: "no shebang", line: "print('hi')"},
		{name: "empty shebang", line: "#!", hasShebang: true, errSubstr: "缺少解释器"},
		{name: "env without command", line: "#!/usr/bin/env -S", hasShebang: true, errSubstr: "缺少命令"},
		{name: "bad env option", line: "#!/usr/bin/env -v python3", hasShebang: true, errSubstr: "暂不支持"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseShebangLine(tt.line)
			if tt.errSubstr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errSubstr) {
					t.Fatalf("err = %v, want containing %q", err, tt.errSubstr)
				}
				return
			}
			if err != nil && !errors.Is(err, errNoShebang) {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.HasShebang != tt.hasShebang {
				t.Fatalf("HasShebang = %v, want %v", got.HasShebang, tt.hasShebang)
			}
			if got.Interpreter != tt.interp {
				t.Errorf("Interpreter = %q, want %q", got.Interpreter, tt.interp)
			}
			if len(tt.args) != len(got.Args) {
				t.Errorf("Args = %q, want %q", got.Args, tt.args)
			} else {
				for i := range tt.args {
					if got.Args[i] != tt.args[i] {
						t.Errorf("Args[%d] = %q, want %q", i, got.Args[i], tt.args[i])
					}
				}
			}
			if got.ViaEnv != tt.viaEnv {
				t.Errorf("ViaEnv = %v, want %v", got.ViaEnv, tt.viaEnv)
			}
			if got.IgnoreEnv != tt.ignoreEnv {
				t.Errorf("IgnoreEnv = %v, want %v", got.IgnoreEnv, tt.ignoreEnv)
			}
			if !equalStrings(got.EnvSet, tt.envSet) {
				t.Errorf("EnvSet = %q, want %q", got.EnvSet, tt.envSet)
			}
			if !equalStrings(got.EnvUnset, tt.envUnset) {
				t.Errorf("EnvUnset = %q, want %q", got.EnvUnset, tt.envUnset)
			}
		})
	}
}

func TestReadShebangFile(t *testing.T) {
	dir := t.TempDir()

	write := func(name, content string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	t.Run("BOM and CRLF", func(t *testing.T) {
		sb, err := readShebangFile(write("bom.sh", "\ufeff#!/usr/bin/env python3\r\nprint(1)\r\n"))
		if err != nil {
			t.Fatal(err)
		}
		if !sb.HasShebang || sb.Interpreter != "python3" {
			t.Fatalf("unexpected shebang: %+v", sb)
		}
	})

	t.Run("single line without newline", func(t *testing.T) {
		sb, err := readShebangFile(write("single.sh", "#!/bin/bash -e"))
		if err != nil {
			t.Fatal(err)
		}
		if len(sb.Args) != 1 || sb.Args[0] != "-e" {
			t.Fatalf("Args = %q", sb.Args)
		}
	})

	t.Run("UTF-16 rejected", func(t *testing.T) {
		_, err := readShebangFile(write("utf16.sh", "\xff\xfe#\x00!\x00"))
		if err == nil || !strings.Contains(err.Error(), "UTF-16") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("too long", func(t *testing.T) {
		_, err := readShebangFile(write("long.sh", "#!"+strings.Repeat("x", maxShebangLine+10)+"\n"))
		if err == nil || !strings.Contains(err.Error(), "首行") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("no shebang", func(t *testing.T) {
		_, err := readShebangFile(write("plain.txt", "hello\n"))
		if err != errNoShebang {
			t.Fatalf("err = %v, want errNoShebang", err)
		}
	})
}

func TestSplitFields(t *testing.T) {
	tests := []struct {
		in      string
		want    []string
		wantErr bool
	}{
		{in: `a b c`, want: []string{"a", "b", "c"}},
		{in: `a "b c" d`, want: []string{"a", "b c", "d"}},
		{in: `"a b"`, want: []string{"a b"}},
		{in: `""`, want: []string{""}},
		{in: `C:\Python312\python.exe -u`, want: []string{`C:\Python312\python.exe`, "-u"}},
		{in: `C:\Program\ Files\python.exe`, want: []string{`C:\Program Files\python.exe`}},
		{in: `a\ b`, want: []string{"a b"}},
		{in: `'a b'`, want: []string{"a b"}},
		{in: `"a\"b"`, want: []string{`a"b`}},
		{in: `"unterminated`, wantErr: true},
	}
	for _, tt := range tests {
		got, err := splitFields(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("splitFields(%q) expected error, got %q", tt.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("splitFields(%q) error: %v", tt.in, err)
			continue
		}
		if !equalStrings(got, tt.want) {
			t.Errorf("splitFields(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
