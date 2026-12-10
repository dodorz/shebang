package main

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// pathRefPattern matches %VAR%, $VAR and ${VAR} forms used in configuration values.
var pathRefPattern = regexp.MustCompile(`\$\{([A-Za-z0-9_]+)\}|\$([A-Za-z0-9_]+)|%([^%]+)%`)

// pathBase returns the last element of a path, accepting both slash styles.
// It is intentionally independent of the host OS.
func pathBase(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimRight(p, "/")
	if p == "" {
		return ""
	}
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

// trimExeSuffix removes a case-insensitive ".exe" suffix.
func trimExeSuffix(s string) string {
	if len(s) > 4 && strings.EqualFold(s[len(s)-4:], ".exe") {
		return s[:len(s)-4]
	}
	return s
}

func hasGlobMeta(s string) bool {
	return strings.ContainsAny(s, "*?[")
}

// mapLookupFold looks a key up exactly first, then case-insensitively.
func mapLookupFold[V any](m map[string]V, key string) (V, bool) {
	if v, ok := m[key]; ok {
		return v, true
	}
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	var zero V
	return zero, false
}

// expandPath expands %VAR%, $VAR, ${VAR} and a leading ~ in configuration values.
// Unknown variables are left untouched so that error messages stay meaningful.
func expandPath(s string) string {
	if s == "" {
		return ""
	}
	s = pathRefPattern.ReplaceAllStringFunc(s, func(ref string) string {
		var name string
		switch {
		case strings.HasPrefix(ref, "${"):
			name = ref[2 : len(ref)-1]
		case strings.HasPrefix(ref, "%"):
			name = ref[1 : len(ref)-1]
		default:
			name = ref[1:]
		}
		if v, ok := os.LookupEnv(name); ok {
			return v
		}
		return ref
	})
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if s == "~" {
			return home
		}
		if strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `~\`) {
			return filepath.Join(home, s[2:])
		}
	}
	return s
}

// patMatchFold matches a glob pattern against a name, ignoring case.
func patMatchFold(pattern, name string) bool {
	ok, err := path.Match(strings.ToLower(pattern), strings.ToLower(name))
	return err == nil && ok
}

// globExpand expands a glob pattern. On Windows a case-insensitive fallback
// walk is performed because filepath.Glob is case-sensitive.
func globExpand(pattern string) []string {
	if !hasGlobMeta(pattern) {
		return []string{pattern}
	}
	native := filepath.FromSlash(pattern)
	if matches, err := filepath.Glob(native); err == nil && len(matches) > 0 {
		sort.Strings(matches)
		return matches
	}
	if runtime.GOOS == "windows" {
		if matches := globFold(native); len(matches) > 0 {
			sort.Strings(matches)
			return matches
		}
	}
	return nil
}

// globFold walks path components and matches each component case-insensitively.
func globFold(pattern string) []string {
	sep := string(os.PathSeparator)
	vol := filepath.VolumeName(pattern)
	rest := strings.TrimPrefix(pattern, vol)

	var base string
	if strings.HasPrefix(rest, sep) {
		base = vol + sep
		rest = strings.TrimLeft(rest, sep)
	} else {
		base = vol
		if base == "" {
			base = "."
		}
	}

	results := []string{base}
	for _, part := range strings.Split(rest, sep) {
		if part == "" || part == "." {
			continue
		}
		var next []string
		if !hasGlobMeta(part) {
			for _, dir := range results {
				next = append(next, filepath.Join(dir, part))
			}
		} else {
			for _, dir := range results {
				entries, err := os.ReadDir(dir)
				if err != nil {
					continue
				}
				for _, entry := range entries {
					if patMatchFold(part, entry.Name()) {
						next = append(next, filepath.Join(dir, entry.Name()))
					}
				}
			}
		}
		results = next
		if len(results) == 0 {
			return nil
		}
	}
	return results
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// samePath reports whether two paths point at the same file name, comparing
// case-insensitively on Windows.
func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if abs, err := filepath.Abs(a); err == nil {
		a = abs
	}
	if abs, err := filepath.Abs(b); err == nil {
		b = abs
	}
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if a == b || (runtime.GOOS == "windows" && strings.EqualFold(a, b)) {
		return true
	}
	// Fall back to inode identity so symlinks, hard links and 8.3 short names
	// are recognized as the same file.
	sa, errA := os.Stat(a)
	sb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(sa, sb)
}
