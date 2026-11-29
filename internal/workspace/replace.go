package workspace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// ReplaceResult is what a replacement across a project changed.
type ReplaceResult struct {
	Files       int
	Occurrences int
}

// ReplaceAll replaces every occurrence of a query in the files of a
// project, and says how much it changed. Each file is written only when its
// text on disk is still what was read, as Save does.
func ReplaceAll(ctx context.Context, root string, files []string, query, replacement string, matchCase bool) (ReplaceResult, error) {
	return ReplaceAllOptions(ctx, root, files, query, replacement, ReplaceOptions{MatchCase: matchCase})
}

// ReplaceOptions are how a project replacement reads its query, as a search
// does: case, whole words and regular expressions.
type ReplaceOptions struct {
	MatchCase bool
	WholeWord bool
	Regex     bool
}

// ReplaceAllOptions is ReplaceAll with all its options. A regular
// expression is compiled once, and its replacement is literal, as in See.
func ReplaceAllOptions(ctx context.Context, root string, files []string, query, replacement string, opts ReplaceOptions) (ReplaceResult, error) {
	result := ReplaceResult{}
	query = strings.TrimSpace(query)
	if query == "" {
		return result, fmt.Errorf("请输入要替换的文本")
	}
	var pattern *regexp.Regexp
	if opts.Regex {
		expression := query
		if !opts.MatchCase {
			expression = "(?i)" + expression
		}
		compiled, err := regexp.Compile(expression)
		if err != nil {
			return result, fmt.Errorf("正则表达式无效: %w", err)
		}
		pattern = compiled
	}
	for _, path := range files {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if !filepath.IsLocal(path) {
			continue
		}
		full := filepath.Join(root, path)
		info, err := os.Lstat(full)
		if err != nil || !info.Mode().IsRegular() || info.Size() > MaxFileSize {
			continue
		}
		text, err := Read(full)
		if err != nil {
			continue
		}
		next, count, err := replaceAllOptions(text, query, replacement, opts, pattern)
		if err != nil {
			return result, err
		}
		if count == 0 {
			continue
		}
		if err := Save(full, text, next); err != nil {
			return result, fmt.Errorf("%s: %w", path, err)
		}
		result.Files++
		result.Occurrences += count
	}
	return result, nil
}

// replaceAll replaces every occurrence of a query in a text, without
// overlapping, and says how many there were.
func replaceAll(text, query, replacement string, matchCase bool) (string, int) {
	out, count, _ := replaceAllOptions(text, query, replacement, ReplaceOptions{MatchCase: matchCase}, nil)
	return out, count
}

// replaceAllOptions replaces the matches of a query in a text, as the
// options read it.
func replaceAllOptions(text, query, replacement string, opts ReplaceOptions, pattern *regexp.Regexp) (string, int, error) {
	ranges, err := findAllOptions(text, query, opts, pattern)
	if err != nil {
		return text, 0, err
	}
	if len(ranges) == 0 {
		return text, 0, nil
	}
	builder := &strings.Builder{}
	last := 0
	for _, r := range ranges {
		builder.WriteString(text[last:r[0]])
		builder.WriteString(replacement)
		last = r[1]
	}
	builder.WriteString(text[last:])
	return builder.String(), len(ranges), nil
}

// findAll holds the byte ranges of every occurrence of a query in a text,
// in order, none overlapping.
func findAll(text, query string, matchCase bool) [][2]int {
	ranges, _ := findAllOptions(text, query, ReplaceOptions{MatchCase: matchCase}, nil)
	return ranges
}

// findAllOptions holds the byte ranges of every occurrence of a query in a
// text, in order, none overlapping, as the options read it.
func findAllOptions(text, query string, opts ReplaceOptions, pattern *regexp.Regexp) ([][2]int, error) {
	if query == "" || len(text) == 0 {
		return nil, nil
	}
	if opts.Regex {
		if pattern == nil {
			expression := query
			if !opts.MatchCase {
				expression = "(?i)" + expression
			}
			compiled, err := regexp.Compile(expression)
			if err != nil {
				return nil, fmt.Errorf("正则表达式无效: %w", err)
			}
			pattern = compiled
		}
		var ranges [][2]int
		for _, found := range pattern.FindAllStringIndex(text, -1) {
			if found[1] > found[0] {
				ranges = append(ranges, [2]int{found[0], found[1]})
			}
		}
		return ranges, nil
	}
	needle := []rune(query)
	if !opts.MatchCase {
		for i, r := range needle {
			needle[i] = toLower(r)
		}
	}
	positions := make([]int, 0, len(text)+1)
	for pos := range text {
		positions = append(positions, pos)
	}
	positions = append(positions, len(text))
	runes := make([]rune, 0, len(positions))
	for _, r := range text {
		if opts.MatchCase {
			runes = append(runes, r)
		} else {
			runes = append(runes, toLower(r))
		}
	}
	var ranges [][2]int
	for i := 0; i+len(needle) <= len(runes); i++ {
		found := true
		for j, r := range needle {
			if runes[i+j] != r {
				found = false
				break
			}
		}
		if !found {
			continue
		}
		if opts.WholeWord && !wholeWordAt(runes, i, i+len(needle)) {
			continue
		}
		ranges = append(ranges, [2]int{positions[i], positions[i+len(needle)]})
		i += len(needle) - 1
	}
	return ranges, nil
}

// toLower lowers one rune, the way a search that ignores case does.
func toLower(r rune) rune { return unicode.ToLower(r) }
