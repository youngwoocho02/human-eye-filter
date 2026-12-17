package humaneye

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

var ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
var pathLinePattern = regexp.MustCompile(`^(.+?):(\d+)(?::(\d+))?:(.*)$`)
var longTokenPattern = regexp.MustCompile(`(?i)(?:[A-Za-z]:[\\/]|https?://|[./\\])[^\s\]})>,;'"]{24,}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

type filterStep struct {
	name string
	fn   func(string, Options) (string, bool)
}

type matchLine struct {
	line string
	text string
}

type rangeRun struct {
	first, last string
	start, end  int
	count       int
}

func Reduce(input string, options Options) (string, error) {
	if options.MaxLines <= 0 {
		options.MaxLines = DefaultOptions().MaxLines
	}
	if options.MaxChars <= 0 {
		options.MaxChars = DefaultOptions().MaxChars
	}
	input = normalizeInput(input)
	if strings.TrimSpace(input) == "" {
		return "", nil
	}

	current := input
	applied := []string{}
	for _, step := range []filterStep{
		{name: "RepeatedLine", fn: repeatedLineFilter},
		{name: "PathLineGroup", fn: pathLineGroupFilter},
		{name: "DirectoryGroup", fn: directoryGroupFilter},
		{name: "SequentialRange", fn: sequentialRangeFilter},
		{name: "CommonPrefix", fn: commonPrefixFilter},
		{name: "DictionaryToken", fn: dictionaryTokenFilter},
	} {
		next, ok := step.fn(current, options)
		if !ok || !shorter(current, next) {
			continue
		}
		current = next
		applied = append(applied, step.name)
	}

	if !fits(current, options) {
		if fits(input, options) {
			return input + "\n", nil
		}
		return boundedSample(input, options) + "\n", nil
	}
	if len(applied) > 0 {
		withSummary := current + summary(input, current, applied)
		if shorter(input, withSummary) && fits(withSummary, options) {
			return withSummary + "\n", nil
		}
	}
	return current + "\n", nil
}

func fits(text string, options Options) bool {
	return strings.Count(text, "\n") < options.MaxLines && utf8.RuneCountInString(text) <= options.MaxChars
}

func normalizeInput(input string) string {
	input = strings.ToValidUTF8(input, "�")
	input = strings.TrimPrefix(input, "\ufeff")
	input = ansiEscapePattern.ReplaceAllString(input, "")
	input = strings.ReplaceAll(input, "\r\n", "\n")
	input = strings.ReplaceAll(input, "\r", "\n")
	input = strings.ReplaceAll(input, "\x00", "")
	lines := strings.Split(input, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func repeatedLineFilter(input string, options Options) (string, bool) {
	lines := linesOf(input)
	if len(lines) < 3 {
		return "", false
	}
	out := make([]string, 0, len(lines))
	changed := false
	for i := 0; i < len(lines); {
		j := i + 1
		for j < len(lines) && lines[j] == lines[i] {
			j++
		}
		count := j - i
		if count >= 3 {
			out = append(out, fmt.Sprintf("%s (x%d)", lines[i], count))
			changed = true
		} else {
			out = append(out, lines[i:j]...)
		}
		i = j
	}
	return strings.Join(out, "\n"), changed
}

func sequentialRangeFilter(input string, options Options) (string, bool) {
	lines := linesOf(input)
	if len(lines) < 3 {
		return "", false
	}
	out := make([]string, 0, len(lines))
	changed := false
	for i := 0; i < len(lines); {
		run := findSequentialRun(lines, i)
		if run.count >= 3 {
			out = append(out, formatRange(run))
			changed = true
			i += run.count
			continue
		}
		out = append(out, lines[i])
		i++
	}
	return strings.Join(out, "\n"), changed
}

func pathLineGroupFilter(input string, options Options) (string, bool) {
	lines := linesOf(input)
	if len(lines) < 3 {
		return "", false
	}
	groups := map[string][]matchLine{}
	order := []string{}
	matches := 0
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := pathLinePattern.FindStringSubmatch(line)
		if len(parts) == 0 || !looksPathish(parts[1]) {
			return "", false
		}
		path := strings.ReplaceAll(parts[1], "\\", "/")
		loc := parts[2]
		if parts[3] != "" {
			loc += ":" + parts[3]
		}
		if _, exists := groups[path]; !exists {
			order = append(order, path)
		}
		groups[path] = append(groups[path], matchLine{line: loc, text: parts[4]})
		matches++
	}
	if matches < 3 {
		return "", false
	}
	sort.Strings(order)
	root := commonPathRoot(order)
	if len(root) < 12 {
		root = ""
	}
	out := []string{}
	if root != "" {
		out = append(out, "$root="+root)
	}
	for _, path := range order {
		display := path
		if root != "" && strings.HasPrefix(display, root) {
			display = "$root" + strings.TrimPrefix(display, root)
		}
		items := groups[path]
		out = append(out, fmt.Sprintf("%s (%d)", display, len(items)))
		for _, item := range items {
			out = append(out, fmt.Sprintf("  %s:%s", item.line, item.text))
		}
	}
	return strings.Join(out, "\n"), true
}

func directoryGroupFilter(input string, options Options) (string, bool) {
	lines := nonBlank(linesOf(input))
	if len(lines) < 6 {
		return "", false
	}
	normalized := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.ReplaceAll(strings.TrimSpace(line), "\\", "/")
		if !looksPathish(line) {
			return "", false
		}
		normalized = append(normalized, line)
	}
	root := commonPathRoot(normalized)
	if root == "" {
		return "", false
	}
	groups := map[string][]string{}
	dirs := []string{}
	for _, path := range normalized {
		dir, file := splitPath(path)
		if _, exists := groups[dir]; !exists {
			dirs = append(dirs, dir)
		}
		groups[dir] = append(groups[dir], file)
	}
	sort.Strings(dirs)
	out := []string{"$root=" + root}
	for _, dir := range dirs {
		display := dir
		if strings.HasPrefix(display, root) {
			display = "$root" + strings.TrimPrefix(display, root)
		}
		out = append(out, fmt.Sprintf("%s/ (%d)", strings.TrimRight(display, "/"), len(groups[dir])))
		files := append([]string{}, groups[dir]...)
		sort.Strings(files)
		for _, file := range files {
			out = append(out, "  "+file)
		}
	}
	return strings.Join(out, "\n"), true
}
func commonPrefixFilter(input string, options Options) (string, bool) {
	lines := nonBlank(linesOf(input))
	if len(lines) < 3 {
		return "", false
	}
	prefix := trimPrefixBoundary(commonPrefix(lines))
	if len(prefix) < 20 {
		return "", false
	}
	out := []string{"$prefix1=" + prefix}
	for _, line := range linesOf(input) {
		out = append(out, strings.Replace(line, prefix, "$prefix1", 1))
	}
	return strings.Join(out, "\n"), true
}

func dictionaryTokenFilter(input string, options Options) (string, bool) {
	matches := longTokenPattern.FindAllString(input, -1)
	if len(matches) == 0 {
		return "", false
	}
	counts := map[string]int{}
	for _, match := range matches {
		counts[match]++
	}
	tokens := []string{}
	for token, count := range counts {
		if count >= 2 && len(token) >= 24 {
			tokens = append(tokens, token)
		}
	}
	if len(tokens) == 0 {
		return "", false
	}
	sort.Slice(tokens, func(i, j int) bool {
		if len(tokens[i]) == len(tokens[j]) {
			return tokens[i] < tokens[j]
		}
		return len(tokens[i]) > len(tokens[j])
	})
	if len(tokens) > 6 {
		tokens = tokens[:6]
	}
	out := input
	defs := []string{}
	for i, token := range tokens {
		name := fmt.Sprintf("$t%d", i+1)
		out = strings.ReplaceAll(out, token, name)
		defs = append(defs, name+"="+token)
	}
	return strings.Join(defs, "\n") + "\n" + out, true
}

func boundedSample(input string, options Options) string {
	lines := linesOf(input)
	focus := focusKeywords(options)
	errors := []string{"error", "exception", "failed", "fatal", "denied", "panic", "오류", "실패", "에러", "예외", "input limit reached"}
	warnings := []string{"warning", "경고"}
	remaining, slots := options.MaxChars, options.MaxLines
	notice := func(count int) string {
		return fmt.Sprintf("… <%d lines omitted>", count)
	}
	noticeSize := utf8.RuneCountInString(notice(len(lines))) + 1
	showNotice := len(lines) > 1 && slots > 1 && remaining >= 2*noticeSize
	if showNotice {
		remaining -= noticeSize
		slots--
	}
	selected := make(map[int]string)
	diagnostics := make(map[string]bool)
	keep := func(index int, keyword string) {
		if len(selected) >= slots || remaining < 1 {
			return
		}
		line := lines[index]
		if _, exists := selected[index]; exists || diagnostics[line] || strings.TrimSpace(line) == "" {
			return
		}
		if keyword != "" {
			diagnostics[line] = true
		}
		if len(selected) > 0 {
			remaining--
		}
		limit := remaining
		if len(lines) > 1 && slots > 1 {
			limit = min(limit, max(1, options.MaxChars/2))
		}
		if limit > 0 {
			text := excerpt(line, keyword, limit)
			selected[index] = text
			remaining -= utf8.RuneCountInString(text)
		}
	}
	for _, keys := range [][]string{focus, errors, warnings} {
		if len(keys) == 0 {
			continue
		}
		for i := len(lines) - 1; i >= 0 && len(selected) < slots && remaining > 0; i-- {
			lower := strings.ToLower(lines[i])
			for _, key := range keys {
				if strings.Contains(lower, key) {
					keep(i, key)
					break
				}
			}
		}
	}
	slots = min(slots, len(selected)+max(4, options.MaxLines/3))
	for i := range lines {
		if _, ok := selected[i]; !ok || !diagnostics[lines[i]] {
			continue
		}
		if i > 0 {
			keep(i-1, "")
		}
		if i+1 < len(lines) {
			keep(i+1, "")
		}
	}
	for i := 0; i < len(lines)-i && len(selected) < slots && remaining > 0; i++ {
		keep(i, "")
		keep(len(lines)-1-i, "")
	}
	out := make([]string, 0, len(selected)+1)
	if showNotice && len(lines) > len(selected) {
		out = append(out, notice(len(lines)-len(selected)))
	}
	for i := range lines {
		if text, ok := selected[i]; ok {
			out = append(out, text)
		}
	}
	return strings.Join(out, "\n")
}

func excerpt(line, keyword string, limit int) string {
	if utf8.RuneCountInString(line) <= limit {
		return line
	}
	runes := []rune(line)
	if limit == 1 {
		return "…"
	}
	if keyword == "" {
		head := limit / 2
		return string(runes[:head]) + "…" + string(runes[len(runes)-(limit-head-1):])
	}
	lower := strings.ToLower(line)
	pos := utf8.RuneCountInString(lower[:strings.Index(lower, keyword)])
	start := max(0, pos-max(0, limit-utf8.RuneCountInString(keyword))/3)
	if start == 0 {
		return string(runes[:limit-1]) + "…"
	}
	start = min(start, len(runes)-limit+1)
	return "…" + string(runes[start:start+limit-1])
}

func findSequentialRun(lines []string, start int) rangeRun {
	if len(lines)-start < 3 {
		return rangeRun{}
	}
	first, second := lines[start], lines[start+1]
	if len(first) != len(second) {
		return rangeRun{}
	}
	pos := 0
	for pos < len(first) && first[pos] == second[pos] {
		pos++
	}
	if pos == len(first) || !digit(first[pos]) {
		return rangeRun{}
	}
	left, right := pos, pos+1
	for left > 0 && digit(first[left-1]) {
		left--
	}
	for right < len(first) && digit(first[right]) {
		right++
	}
	value, err := strconv.Atoi(first[left:right])
	if err != nil {
		return rangeRun{}
	}
	run := rangeRun{first: first, last: first, start: left, end: right, count: 1}
	for _, line := range lines[start+1:] {
		if len(line) != len(first) || line[:left] != first[:left] || line[right:] != first[right:] || !digit(line[left]) {
			break
		}
		next, err := strconv.Atoi(line[left:right])
		if err != nil || next != value+1 {
			break
		}
		run.last = line
		run.count++
		value = next
	}
	return run
}

func digit(b byte) bool {
	return b >= '0' && b <= '9'
}

func formatRange(run rangeRun) string {
	return fmt.Sprintf("%s..%s (%d lines)", run.first[:run.end], run.last[run.start:], run.count)
}

func linesOf(input string) []string {
	if input == "" {
		return nil
	}
	return strings.Split(strings.TrimRight(input, "\n"), "\n")
}

func looksPathish(value string) bool {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	if value == "" || strings.Contains(value, ": ") || strings.Contains(value, "://") {
		return false
	}
	return strings.Contains(value, "/") && (strings.Contains(lastPathPart(value), ".") || strings.Contains(value, ":/"))
}

func splitPath(path string) (string, string) {
	path = strings.TrimRight(path, "/")
	idx := strings.LastIndex(path, "/")
	if idx < 0 {
		return "", path
	}
	return path[:idx], path[idx+1:]
}

func lastPathPart(path string) string {
	_, file := splitPath(path)
	return file
}

func commonPathRoot(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	dirs := make([][]string, 0, len(paths))
	for _, path := range paths {
		dir, _ := splitPath(path)
		dirs = append(dirs, strings.Split(dir, "/"))
	}
	if len(dirs) == 0 || len(dirs[0]) == 0 {
		return ""
	}
	common := []string{}
	for i, part := range dirs[0] {
		for _, dir := range dirs[1:] {
			if i >= len(dir) || dir[i] != part {
				return strings.Join(common, "/")
			}
		}
		common = append(common, part)
	}
	return strings.Join(common, "/")
}
func nonBlank(lines []string) []string {
	out := []string{}
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

func commonPrefix(values []string) string {
	if len(values) == 0 {
		return ""
	}
	prefix := values[0]
	for _, value := range values[1:] {
		n := 0
		for n < len(prefix) && n < len(value) && prefix[n] == value[n] {
			n++
		}
		prefix = prefix[:n]
	}
	for len(prefix) > 0 && !utf8.ValidString(prefix) {
		prefix = prefix[:len(prefix)-1]
	}
	return prefix
}

func trimPrefixBoundary(prefix string) string {
	idx := strings.LastIndexAny(prefix, "/\\._:- ")
	if idx <= 0 {
		return prefix
	}
	return prefix[:idx+1]
}

func focusKeywords(options Options) []string {
	parts := strings.Split(options.Focus, ",")
	out := []string{}
	for _, part := range parts {
		part = strings.ToLower(strings.TrimSpace(part))
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func shorter(before string, after string) bool {
	before = strings.TrimSpace(before)
	after = strings.TrimSpace(after)
	return after != "" && len(after) < len(before) && utf8.RuneCountInString(after) < utf8.RuneCountInString(before)
}

func summary(input string, output string, filters []string) string {
	return fmt.Sprintf("\n\n--- hef summary ---\nfilters=%s lines=%d->%d chars=%d->%d",
		strings.Join(filters, "+"),
		len(linesOf(input)),
		len(linesOf(output)),
		utf8.RuneCountInString(input),
		utf8.RuneCountInString(output))
}
