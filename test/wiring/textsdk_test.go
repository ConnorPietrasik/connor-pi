package wiring

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// sourceFile is one production source file of a non-Go SDK.
type sourceFile struct {
	path string // repository-relative
	text string
}

// textSDK is an SDK whose wire code is read as text: the Node runtime. Each
// language names its wire method parameter `method`, so a function with that
// parameter whose body builds the call frame, or forwards the parameter to such
// a function, is a sender.
type textSDK struct {
	name  string
	files []sourceFile
	// def matches a function header; group 1 is the name, group 2 the parameters.
	def *regexp.Regexp
	// sink matches, all together, the call frame construction that carries the method parameter.
	sink []*regexp.Regexp
	// notifySink matches, all together, the notify frame construction that carries the method parameter.
	notifySink []*regexp.Regexp
}

func readSourceTree(t *testing.T, rel, suffix string) []sourceFile {
	t.Helper()
	root := filepath.Join(moduleRoot, filepath.FromSlash(rel))
	var files []sourceFile
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			switch name {
			case "testdata", "shims", "harness", "node_modules", "tests":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, suffix) || strings.HasPrefix(name, "test_") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relPath, _ := filepath.Rel(moduleRoot, path)
		files = append(files, sourceFile{path: filepath.ToSlash(relPath), text: string(data)})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no %s sources under %s", suffix, rel)
	}
	return files
}

func sdkSources(t *testing.T) []*textSDK {
	t.Helper()
	return []*textSDK{
		{
			name:       "node",
			files:      readSourceTree(t, "coding/extension/host/subprocess/runtime-node", ".mjs"),
			def:        regexp.MustCompile(`(?m)^[ \t]*(?:async[ \t]+)?(?:function[ \t]+)?([A-Za-z_]\w*)[ \t]*\(([^()]*)\)[ \t]*\{`),
			sink:       []*regexp.Regexp{regexp.MustCompile(`call:\s*\{\s*method\b`)},
			notifySink: []*regexp.Regexp{regexp.MustCompile(`type:\s*"notify",\s*notify:\s*\{\s*method\b`)},
		},
	}
}

// function is one function definition in a text SDK.
type function struct {
	file   *sourceFile
	name   string
	params []string
	body   string
	line   int
}

func (s *textSDK) functions() []function {
	var out []function
	for i := range s.files {
		file := &s.files[i]
		for _, match := range s.def.FindAllStringSubmatchIndex(file.text, -1) {
			name := file.text[match[2]:match[3]]
			switch name {
			case "if", "for", "while", "switch", "catch", "return", "function":
				continue
			}
			var params []string
			for param := range strings.SplitSeq(file.text[match[4]:match[5]], ",") {
				param = strings.TrimSpace(param)
				param, _, _ = strings.Cut(param, ":")
				param, _, _ = strings.Cut(param, "=")
				params = append(params, strings.TrimSpace(param))
			}
			out = append(out, function{file: file, name: name, params: params, body: s.bodyAt(file.text, match[0]), line: strings.Count(file.text[:match[0]], "\n") + 1})
		}
	}
	return out
}

// bodyAt returns a function's text from its header to its end.
func (s *textSDK) bodyAt(text string, start int) string {
	lineStart := strings.LastIndexByte(text[:start], '\n') + 1
	indent := len(text[lineStart:]) - len(strings.TrimLeft(text[lineStart:], " \t"))
	rest := text[lineStart:]
	lines := strings.SplitAfter(rest, "\n")
	var body strings.Builder
	for i, line := range lines {
		body.WriteString(line)
		if i == 0 {
			if strings.HasSuffix(strings.TrimSpace(line), "}") && strings.Count(line, "{") <= strings.Count(line, "}") {
				break
			}
			continue
		}
		trimmed := strings.TrimSpace(line)
		lead := len(line) - len(strings.TrimLeft(line, " \t"))
		if lead == indent && strings.HasPrefix(trimmed, "}") {
			break
		}
	}
	return body.String()
}

var stringArg = regexp.MustCompile(`^\s*"([^"\\]*)"\s*$`)

// callArgs returns the top-level arguments of every call to name in text, with each call's offset.
func callArgs(text, name string) (calls [][]string, offsets []int) {
	pattern := regexp.MustCompile(`(?:^|[^\w$])` + regexp.QuoteMeta(name) + `(?:::<[^>]*>)?\(`)
	for _, match := range pattern.FindAllStringIndex(text, -1) {
		open := match[1] - 1
		var args []string
		depth, last := 0, open+1
		var quote byte
	scan:
		for i := open; i < len(text); i++ {
			c := text[i]
			switch {
			case quote != 0:
				switch c {
				case '\\':
					i++
				case quote:
					quote = 0
				}
			case c == '"' || c == '\'' || c == '`':
				quote = c
			case c == '(' || c == '[' || c == '{':
				depth++
			case c == ')' || c == ']' || c == '}':
				depth--
				if depth == 0 {
					args = append(args, text[last:i])
					break scan
				}
			case c == ',' && depth == 1:
				args = append(args, text[last:i])
				last = i + 1
			}
		}
		calls = append(calls, args)
		offsets = append(offsets, match[0])
	}
	return calls, offsets
}

// sentMethods derives every method name the SDK sends in a call frame.
func (s *textSDK) sentMethods() methodSet { return s.sentFrames(s.sink) }

// sentNotifies derives every method name the SDK sends in a notify frame.
func (s *textSDK) sentNotifies() methodSet { return s.sentFrames(s.notifySink) }

// sentFrames derives every method name the SDK puts in the frame that sink matches.
func (s *textSDK) sentFrames(sink []*regexp.Regexp) methodSet {
	fns := s.functions()
	senders := map[string]int{} // function name -> index of its method parameter
	for _, fn := range fns {
		if index := slices.Index(fn.params, "method"); index >= 0 && matchesAll(sink, fn.body) {
			senders[fn.name] = index
		}
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range fns {
			index := slices.Index(fn.params, "method")
			if index < 0 {
				continue
			}
			if _, done := senders[fn.name]; done {
				continue
			}
			for name, at := range senders {
				calls, _ := callArgs(fn.body, name)
				for _, args := range calls {
					if at < len(args) && strings.TrimSpace(args[at]) == "method" {
						senders[fn.name] = index
						changed = true
					}
				}
			}
		}
	}
	sent := methodSet{}
	for i := range s.files {
		file := &s.files[i]
		for name, at := range senders {
			calls, offsets := callArgs(file.text, name)
			for j, args := range calls {
				if at < len(args) {
					if m := stringArg.FindStringSubmatch(args[at]); m != nil {
						sent.add(m[1], file.path+":"+strconv.Itoa(strings.Count(file.text[:offsets[j]], "\n")+1))
					}
				}
			}
		}
	}
	return sent
}

// contains reports whether a quoted literal appears in the SDK's production source.
func (s *textSDK) contains(literal string) bool {
	quoted := strconv.Quote(literal)
	for _, file := range s.files {
		if strings.Contains(file.text, quoted) {
			return true
		}
	}
	return false
}

func matchesAll(patterns []*regexp.Regexp, text string) bool {
	for _, pattern := range patterns {
		if !pattern.MatchString(text) {
			return false
		}
	}
	return true
}

var quoted = regexp.MustCompile(`"([^"\\]+)"`)

func quotedIn(text string) []string {
	var out []string
	for _, m := range quoted.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return out
}

// declaredObjectMethods derives the provider object methods the SDK puts in a
// native provider declaration's "methods" list, which tells the host which
// members the object implements.
func (s *textSDK) declaredObjectMethods(t *testing.T) methodSet {
	t.Helper()
	declared := methodSet{}
	add := func(file *sourceFile, offset int, names ...string) {
		at := file.path + ":" + strconv.Itoa(strings.Count(file.text[:offset], "\n")+1)
		for _, name := range names {
			declared.add(name, at)
		}
	}
	for i := range s.files {
		file := &s.files[i]
		// methods: paths.filter(...) keeps the members the object has.
		if m := regexp.MustCompile(`const methods = (\w+)\.filter`).FindStringSubmatch(file.text); m != nil {
			if list := regexp.MustCompile(`const ` + m[1] + ` = \[([^\]]*)\]`).FindStringSubmatchIndex(file.text); list != nil {
				add(file, list[0], quotedIn(file.text[list[2]:list[3]])...)
			}
		}
	}
	if len(declared) == 0 {
		t.Fatalf("%s SDK: found no provider declaration methods list; update this check's extraction", s.name)
	}
	return declared
}
