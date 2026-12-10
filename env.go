package main

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

func shebangDepth() int {
	n, err := strconv.Atoi(os.Getenv("SHEBANG_LEVEL"))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// buildChildEnv applies `env` directives from the shebang and bumps the
// recursion counter.
func buildChildEnv(set, unset []string, ignoreEnv bool) []string {
	var env []string
	if ignoreEnv {
		env = minimalEnv()
	} else {
		env = os.Environ()
	}
	for _, name := range unset {
		env = removeEnvVar(env, name)
	}
	for _, kv := range set {
		name, val, ok := strings.Cut(kv, "=")
		if !ok || name == "" {
			continue
		}
		env = setEnvVar(env, name, val)
	}
	env = setEnvVar(env, "SHEBANG_LEVEL", strconv.Itoa(shebangDepth()+1))
	return env
}

func envNameEqual(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func removeEnvVar(env []string, name string) []string {
	var out []string
	for _, kv := range env {
		n, _, _ := strings.Cut(kv, "=")
		if envNameEqual(n, name) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func setEnvVar(env []string, name, val string) []string {
	env = removeEnvVar(env, name)
	return append(env, name+"="+val)
}

// minimalEnv approximates `env -i` while keeping variables needed by the
// Windows loader and by common runtimes.
func minimalEnv() []string {
	keep := []string{
		"SystemRoot", "SystemDrive", "windir", "COMSPEC", "PATHEXT", "PATH",
		"TEMP", "TMP", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "ProgramData",
		"ProgramFiles", "ProgramFiles(x86)", "HOME", "USER", "LANG", "LC_ALL", "TERM",
	}
	var env []string
	for _, name := range keep {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return env
}
