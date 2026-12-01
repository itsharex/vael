package main

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
	"vael/internal/workspace"
)

type pluginSyntaxRule struct {
	pattern *regexp.Regexp
	kind    editor.TokenKind
}

type pluginSyntax struct {
	plugin    string
	language  *editor.Language
	filenames map[string]bool
	keywords  map[string]bool
	types     map[string]bool
	constants map[string]bool
	strings   []workspace.PluginSyntaxString
	rules     []pluginSyntaxRule
	operators string
}

func (a *app) registerPluginSyntax(item *plugin) error {
	var compiled []*pluginSyntax
	for _, spec := range item.manifest.Contributes.Languages {
		syntax := &pluginSyntax{
			plugin: item.manifest.Name, filenames: make(map[string]bool),
			keywords: stringSet(spec.Keywords), types: stringSet(spec.Types),
			constants: stringSet(spec.Constants), strings: spec.Strings,
		}
		for _, filename := range spec.Filenames {
			syntax.filenames[filename] = true
		}
		for _, rule := range spec.Rules {
			pattern, err := regexp.Compile("^(?:" + rule.Pattern + ")")
			if err != nil {
				return fmt.Errorf("语法 %s：%w", spec.Name, err)
			}
			syntax.rules = append(syntax.rules, pluginSyntaxRule{pattern: pattern, kind: pluginSyntaxKind(rule.Scope)})
		}
		syntax.operators = "+-*/%=&|^!<>~?:@#"
		lineComment, block := spec.LineComment, spec.BlockComment
		lang := &editor.Language{
			Name: spec.Name, Extensions: append([]string(nil), spec.Extensions...),
			Filenames: append([]string(nil), spec.Filenames...), LineComment: lineComment,
			TabSize: spec.TabSize, HardTabs: spec.HardTabs,
			Tokenizer: editor.TokenizerFunc(syntax.tokenize),
		}
		if block[0] != "" {
			lang.BlockComment = block
		}
		lang.Brackets = []editor.BracketPair{{Open: "(", Close: ")"}, {Open: "[", Close: "]"}, {Open: "{", Close: "}"}}
		lang.AutoClose = []editor.BracketPair{
			{Open: "(", Close: ")"}, {Open: "[", Close: "]"}, {Open: "{", Close: "}"},
			{Open: "\"", Close: "\"", NotIn: []editor.TokenKind{editor.TokenString, editor.TokenComment}},
			{Open: "'", Close: "'", NotIn: []editor.TokenKind{editor.TokenString, editor.TokenComment}},
		}
		syntax.language = lang
		compiled = append(compiled, syntax)
	}
	a.pluginSyntax = append(a.pluginSyntax, compiled...)
	return nil
}

func stringSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

func pluginSyntaxKind(scope string) editor.TokenKind {
	switch scope {
	case "keyword":
		return editor.TokenKeyword
	case "type":
		return editor.TokenType
	case "function":
		return editor.TokenFunction
	case "variable":
		return editor.TokenVariable
	case "property":
		return editor.TokenProperty
	case "constant":
		return editor.TokenConstant
	case "number":
		return editor.TokenNumber
	case "string":
		return editor.TokenString
	case "escape":
		return editor.TokenEscape
	case "regexp":
		return editor.TokenRegexp
	case "comment":
		return editor.TokenComment
	case "operator":
		return editor.TokenOperator
	case "punctuation":
		return editor.TokenPunctuation
	case "tag":
		return editor.TokenTag
	case "attribute":
		return editor.TokenAttribute
	case "meta":
		return editor.TokenMeta
	default:
		return editor.TokenText
	}
}

func (s *pluginSyntax) tokenize(line string, state uint64, tokens []editor.Token) ([]editor.Token, uint64) {
	start := len(tokens)
	add := func(end int, kind editor.TokenKind) {
		if end <= 0 {
			return
		}
		if len(tokens) > start {
			last := &tokens[len(tokens)-1]
			if last.End >= end {
				return
			}
			if last.Kind == kind {
				last.End = end
				return
			}
		}
		tokens = append(tokens, editor.Token{End: end, Kind: kind})
	}
	pos := 0
	for pos < len(line) {
		if state == 1 && s.language.BlockComment[1] != "" {
			closeAt := strings.Index(line[pos:], s.language.BlockComment[1])
			if closeAt < 0 {
				add(len(line), editor.TokenComment)
				return tokens, 1
			}
			pos += closeAt + len(s.language.BlockComment[1])
			add(pos, editor.TokenComment)
			state = 0
			continue
		}
		if state >= 2 {
			index := int(state - 2)
			if index < len(s.strings) {
				end, closed := syntaxStringEnd(line, pos, s.strings[index])
				add(end, editor.TokenString)
				pos = end
				if !closed {
					return tokens, state
				}
				state = 0
				continue
			}
			state = 0
		}
		if s.language.LineComment != "" && strings.HasPrefix(line[pos:], s.language.LineComment) {
			add(len(line), editor.TokenComment)
			return tokens, 0
		}
		if s.language.BlockComment[0] != "" && strings.HasPrefix(line[pos:], s.language.BlockComment[0]) {
			begin := pos + len(s.language.BlockComment[0])
			closeAt := strings.Index(line[begin:], s.language.BlockComment[1])
			if closeAt < 0 {
				add(len(line), editor.TokenComment)
				return tokens, 1
			}
			pos = begin + closeAt + len(s.language.BlockComment[1])
			add(pos, editor.TokenComment)
			continue
		}
		matchedString := false
		for i, item := range s.strings {
			if !strings.HasPrefix(line[pos:], item.Open) {
				continue
			}
			end, closed := syntaxStringEnd(line, pos+len(item.Open), item)
			add(end, editor.TokenString)
			pos = end
			if !closed && item.Multiline {
				state = uint64(i + 2)
				return tokens, state
			}
			matchedString = true
			break
		}
		if matchedString {
			continue
		}
		matchedRule := false
		for _, rule := range s.rules {
			loc := rule.pattern.FindStringIndex(line[pos:])
			if loc != nil && loc[0] == 0 && loc[1] > 0 {
				pos += loc[1]
				add(pos, rule.kind)
				matchedRule = true
				break
			}
		}
		if matchedRule {
			continue
		}
		r, width := utf8.DecodeRuneInString(line[pos:])
		if unicode.IsLetter(r) || r == '_' {
			end := pos + width
			for end < len(line) {
				next, size := utf8.DecodeRuneInString(line[end:])
				if !unicode.IsLetter(next) && !unicode.IsDigit(next) && next != '_' {
					break
				}
				end += size
			}
			word := line[pos:end]
			kind := editor.TokenText
			switch {
			case s.keywords[word]:
				kind = editor.TokenKeyword
			case s.types[word]:
				kind = editor.TokenType
			case s.constants[word]:
				kind = editor.TokenConstant
			default:
				next := end
				for next < len(line) && (line[next] == ' ' || line[next] == '\t') {
					next++
				}
				if next < len(line) && line[next] == '(' {
					kind = editor.TokenFunction
				}
			}
			pos = end
			add(pos, kind)
			continue
		}
		if unicode.IsDigit(r) {
			end := pos + width
			for end < len(line) {
				next, size := utf8.DecodeRuneInString(line[end:])
				if !unicode.IsDigit(next) && !strings.ContainsRune("._", next) && !unicode.IsLetter(next) {
					break
				}
				end += size
			}
			pos = end
			add(pos, editor.TokenNumber)
			continue
		}
		pos += width
		switch {
		case strings.ContainsRune("()[]{}.,;", r):
			add(pos, editor.TokenPunctuation)
		case strings.ContainsRune(s.operators, r):
			add(pos, editor.TokenOperator)
		default:
			add(pos, editor.TokenText)
		}
	}
	return tokens, state
}

func syntaxStringEnd(line string, pos int, spec workspace.PluginSyntaxString) (int, bool) {
	close := spec.Close
	if close == "" {
		close = spec.Open
	}
	for pos < len(line) {
		if spec.Escape != "" && strings.HasPrefix(line[pos:], spec.Escape) {
			pos += len(spec.Escape)
			if pos < len(line) {
				_, size := utf8.DecodeRuneInString(line[pos:])
				pos += size
			}
			continue
		}
		if strings.HasPrefix(line[pos:], close) {
			return pos + len(close), true
		}
		_, size := utf8.DecodeRuneInString(line[pos:])
		pos += size
	}
	return len(line), false
}

func (a *app) languageForFile(filename string) *editor.Language {
	base := path.Base(strings.ReplaceAll(filename, "\\", "/"))
	ext := strings.ToLower(path.Ext(base))
	for _, syntax := range a.pluginSyntax {
		if syntax.filenames[base] {
			return syntax.language
		}
		for _, candidate := range syntax.language.Extensions {
			if strings.EqualFold(candidate, ext) {
				return syntax.language
			}
		}
	}
	return editor.LanguageFor(filename)
}
