package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// interpNotFoundError lists the candidates that were tried. Shells use exit
// code 127 for this case.
type interpNotFoundError struct {
	Candidates []string
}

func (e *interpNotFoundError) Error() string {
	var b strings.Builder
	b.WriteString("未找到解释器，已尝试以下候选:")
	limit := len(e.Candidates)
	if limit > 12 {
		limit = 12
	}
	for i := 0; i < limit; i++ {
		b.WriteString("\n  " + e.Candidates[i])
	}
	if len(e.Candidates) > limit {
		fmt.Fprintf(&b, "\n  ... 共 %d 个候选", len(e.Candidates))
	}
	b.WriteString("\n提示: 在配置文件的 interpreters 中为该名称配置 candidates（可写绝对路径或 %环境变量%，支持 * 通配），或把解释器加入 PATH。")
	return b.String()
}

// findExecutable resolves the first usable candidate to a concrete path.
func findExecutable(cfg *Config, candidates []string) (string, error) {
	var tried []string
	for _, raw := range candidates {
		expanded := expandPath(raw)
		if expanded == "" {
			continue
		}

		if hasGlobMeta(expanded) {
			patterns := []string{expanded}
			if !looksLikePath(expanded) {
				for _, dir := range cfg.searchDirectories() {
					patterns = append(patterns, filepath.Join(dir, expanded))
				}
			}
			for _, pattern := range patterns {
				for _, match := range globExpand(pattern) {
					tried = append(tried, match)
					if exe, ok := checkExecutableFile(match); ok {
						return exe, nil
					}
				}
			}
			continue
		}

		if looksLikePath(expanded) {
			tried = append(tried, expanded)
			if exe, ok := checkExecutableFile(expanded); ok {
				return exe, nil
			}
			continue
		}

		for _, dir := range cfg.searchDirectories() {
			candidate := filepath.Join(dir, expanded)
			tried = append(tried, candidate)
			if exe, ok := checkExecutableFile(candidate); ok {
				return exe, nil
			}
		}
	}
	return "", &interpNotFoundError{Candidates: tried}
}

// checkExecutableFile returns the concrete file for a path, appending PATHEXT
// extensions on Windows when the path has none.
func checkExecutableFile(p string) (string, bool) {
	for _, variant := range executableVariants(p) {
		st, err := os.Stat(variant)
		if err != nil || st.IsDir() {
			continue
		}
		if runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
			continue
		}
		return variant, true
	}
	return "", false
}

func executableVariants(p string) []string {
	if runtime.GOOS != "windows" || filepath.Ext(p) != "" {
		return []string{p}
	}
	variants := []string{p}
	for _, ext := range pathExtensions() {
		variants = append(variants, p+ext)
	}
	return variants
}

func pathExtensions() []string {
	raw := os.Getenv("PATHEXT")
	if raw == "" {
		raw = ".COM;.EXE;.BAT;.CMD"
	}
	var exts []string
	for _, ext := range filepath.SplitList(raw) {
		if ext != "" {
			exts = append(exts, ext)
		}
	}
	return exts
}

func looksLikePath(p string) bool {
	if filepath.IsAbs(p) || filepath.VolumeName(p) != "" {
		return true
	}
	if strings.ContainsAny(p, `/\`) {
		return true
	}
	return strings.HasPrefix(p, "~")
}
