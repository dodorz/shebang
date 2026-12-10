package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// maxShebangLine is the maximum number of bytes we are willing to read from
// the first line. Real shebangs are tiny, so this only guards broken files.
const maxShebangLine = 4096

var errNoShebang = errors.New("没有 shebang")

// Shebang is the parsed result of a script's first line.
type Shebang struct {
	Line        string   // raw first line
	HasShebang  bool     // starts with "#!"
	ViaEnv      bool     // interpreter is env/env.exe
	Interpreter string   // first token (after env preprocessing)
	Args        []string // arguments supplied on the shebang line
	EnvSet      []string // NAME=VALUE pairs from `env` shebangs
	EnvUnset    []string // names removed via `env -u`
	IgnoreEnv   bool     // `env -i`
}

// readShebangFile reads and parses the first line of a script.
func readShebangFile(path string) (Shebang, error) {
	f, err := os.Open(path)
	if err != nil {
		return Shebang{}, err
	}
	defer f.Close()

	br := bufio.NewReaderSize(f, maxShebangLine)
	line, err := br.ReadSlice('\n')
	switch {
	case err == nil:
	case errors.Is(err, bufio.ErrBufferFull):
		return Shebang{}, fmt.Errorf("首行超过 %d 字节，无法解析 shebang", maxShebangLine)
	case errors.Is(err, io.EOF):
		// The file has a single line without a trailing newline.
	default:
		return Shebang{}, err
	}

	raw := string(line)
	if strings.HasPrefix(raw, "\xff\xfe") || strings.HasPrefix(raw, "\xfe\xff") {
		return Shebang{}, errors.New("脚本使用 UTF-16 编码，shebang 解析需要 UTF-8（请另存为 UTF-8 或 UTF-8 BOM）")
	}
	raw = strings.TrimSuffix(raw, "\n")
	raw = strings.TrimSuffix(raw, "\r")
	return parseShebangLine(raw)
}

// parseShebangLine parses a single first line.
//
// Non-env shebangs follow POSIX semantics: everything after the interpreter
// token is passed as one argument. `env` shebangs are split into command and
// arguments (and support -S / --split-string, -i, -u and NAME=VALUE).
func parseShebangLine(line string) (Shebang, error) {
	s := Shebang{Line: line}
	line = strings.TrimPrefix(line, "\ufeff")
	if !strings.HasPrefix(line, "#!") {
		return s, errNoShebang
	}
	s.HasShebang = true

	body := strings.TrimLeft(line[2:], " \t")
	if body == "" {
		return s, errors.New(`shebang 为空："#!" 之后缺少解释器`)
	}

	var interp, rest string
	if quotedInterp, quotedRest, found, err := splitQuotedInterp(body); err != nil {
		return s, err
	} else if found {
		interp, rest = quotedInterp, quotedRest
	} else {
		interp, rest = cutToken(body)
	}
	if interp == "" {
		return s, errors.New("shebang 中缺少解释器")
	}

	if isEnvInterp(interp) {
		s.ViaEnv = true
		spec, err := parseEnvLine(rest)
		if err != nil {
			return s, err
		}
		s.Interpreter = spec.command
		s.Args = spec.args
		s.EnvSet = spec.set
		s.EnvUnset = spec.unset
		s.IgnoreEnv = spec.ignoreEnv
		return s, nil
	}

	s.Interpreter = interp
	if rest = strings.TrimSpace(rest); rest != "" {
		s.Args = []string{rest}
	}
	return s, nil
}

func isEnvInterp(interp string) bool {
	return strings.EqualFold(trimExeSuffix(pathBase(interp)), "env")
}

// splitQuotedInterp supports a quoted interpreter path, which is convenient
// on Windows (#!"C:\Program Files\Python\python.exe" -u).
func splitQuotedInterp(body string) (interp, rest string, found bool, err error) {
	if len(body) == 0 || (body[0] != '"' && body[0] != '\'') {
		return "", "", false, nil
	}
	quote := body[0]
	for i := 1; i < len(body); i++ {
		c := body[i]
		if c == '\\' && quote == '"' && i+1 < len(body) {
			i++
			continue
		}
		if c == quote {
			return body[1:i], strings.TrimLeft(body[i+1:], " \t"), true, nil
		}
	}
	return "", "", false, errors.New("shebang 中的解释器路径引号未闭合")
}

// cutToken splits the first whitespace-delimited token from the remainder.
func cutToken(s string) (token, rest string) {
	i := strings.IndexAny(s, " \t")
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimLeft(s[i:], " \t")
}

type envSpec struct {
	command   string
	args      []string
	set       []string
	unset     []string
	ignoreEnv bool
}

// parseEnvLine interprets the argument list of `/usr/bin/env ...`.
func parseEnvLine(rest string) (envSpec, error) {
	tokens, err := splitFields(rest)
	if err != nil {
		return envSpec{}, fmt.Errorf("解析 shebang 中的 env 参数失败: %w", err)
	}
	if len(tokens) == 0 {
		return envSpec{}, errors.New("shebang 使用了 env，但 env 后面没有命令")
	}

	var spec envSpec
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		switch {
		case tok == "-i" || tok == "--ignore-environment":
			spec.ignoreEnv = true

		case tok == "-S" || tok == "--split-string":
			// GNU env reprocesses the split string as arguments, so assignments
			// and options inside it are still honored.
			parts, err := splitFields(strings.Join(tokens[i+1:], " "))
			if err != nil {
				return spec, fmt.Errorf("解析 env -S 的命令失败: %w", err)
			}
			if len(parts) == 0 {
				return spec, errors.New("env -S 后面缺少命令")
			}
			tokens = parts
			i = -1
			continue

		case strings.HasPrefix(tok, "--split-string="):
			parts, err := splitFields(strings.TrimPrefix(tok, "--split-string="))
			if err != nil {
				return spec, fmt.Errorf("解析 env --split-string 的命令失败: %w", err)
			}
			if len(parts) == 0 {
				return spec, errors.New("env --split-string 后面缺少命令")
			}
			tokens = parts
			i = -1
			continue

		case tok == "--":
			if i+1 >= len(tokens) {
				return spec, errors.New("env -- 后面缺少命令")
			}
			spec.command = tokens[i+1]
			spec.args = tokens[i+2:]
			return spec, nil

		case tok == "-u" || tok == "--unset":
			if i+1 >= len(tokens) {
				return spec, fmt.Errorf("env %s 后面缺少变量名", tok)
			}
			i++
			spec.unset = append(spec.unset, tokens[i])

		case strings.HasPrefix(tok, "--unset="):
			spec.unset = append(spec.unset, strings.TrimPrefix(tok, "--unset="))

		case strings.HasPrefix(tok, "-u") && len(tok) > 2:
			spec.unset = append(spec.unset, tok[2:])

		case strings.HasPrefix(tok, "-") && tok != "-":
			return spec, fmt.Errorf("shebang 中的 env 选项 %q 暂不支持", tok)

		case isEnvAssignment(tok):
			spec.set = append(spec.set, tok)

		default:
			spec.command = tok
			spec.args = tokens[i+1:]
			return spec, nil
		}
	}
	return spec, errors.New("shebang 使用了 env，但 env 后面没有命令")
}

func isEnvAssignment(tok string) bool {
	if strings.HasPrefix(tok, "-") {
		return false
	}
	i := strings.IndexByte(tok, '=')
	return i > 0
}

// splitFields splits a command line into fields. It understands single and
// double quotes and keeps DOS-style backslashes intact unless they escape
// whitespace, a quote or another backslash.
func splitFields(s string) ([]string, error) {
	var (
		fields  []string
		b       strings.Builder
		inField bool
		quote   byte
	)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
				continue
			}
			if c == '\\' && quote == '"' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
				b.WriteByte(s[i+1])
				i++
				continue
			}
			b.WriteByte(c)

		case c == '"' || c == '\'':
			quote = c
			inField = true

		case c == ' ' || c == '\t':
			if inField {
				fields = append(fields, b.String())
				b.Reset()
				inField = false
			}

		case c == '\\':
			inField = true
			if i+1 < len(s) {
				n := s[i+1]
				if n == ' ' || n == '\t' || n == '"' || n == '\'' || n == '\\' {
					b.WriteByte(n)
					i++
					continue
				}
			}
			b.WriteByte(c)

		default:
			b.WriteByte(c)
			inField = true
		}
	}
	if quote != 0 {
		return nil, errors.New("引号没有闭合")
	}
	if inField {
		fields = append(fields, b.String())
	}
	return fields, nil
}
