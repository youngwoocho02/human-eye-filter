package humaneye

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRepeatedLineFilter(t *testing.T) {
	output, err := Reduce("loading\nloading\nloading\nerror: failed\n", DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, output, "loading (x3)")
	if strings.Contains(output, "hef summary") {
		t.Fatal("footer would make the output longer than its input")
	}
}

func TestSequentialRangeFilter(t *testing.T) {
	output, err := Reduce("file_001.tmp\nfile_002.tmp\nfile_003.tmp\nfile_004.tmp\n", DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, output, "file_001..004.tmp (4 lines)")
}

func TestSequentialRangeDoesNotCrossOtherLines(t *testing.T) {
	output, err := Reduce("file_001.tmp\nother\nfile_002.tmp\nfile_003.tmp\n", DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "file_001..003") {
		t.Fatalf("range crossed unrelated line:\n%s", output)
	}
}

func TestPathLineGroupFilter(t *testing.T) {
	lines := []string{}
	for i := 1; i <= 12; i++ {
		lines = append(lines, "C:/WorkSpace/ProjectMaid/Assets/Accelix/Scripts/Domain/Foo/FooController.cs:"+strconv.Itoa(i)+": repeated match")
	}
	for i := 1; i <= 6; i++ {
		lines = append(lines, "C:/WorkSpace/ProjectMaid/Assets/Accelix/Scripts/Domain/Bar/BarPresenter.cs:"+strconv.Itoa(i)+": repeated match")
	}
	output, err := Reduce(strings.Join(lines, "\n"), DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, output, "FooController.cs (12)")
	assertContains(t, output, "10..12: repeated match (3 lines)")
	assertContains(t, output, "BarPresenter.cs (6)")
	assertContains(t, output, "filters=PathLineGroup")
}

func TestDirectoryGroupFilter(t *testing.T) {
	lines := []string{}
	for i := 0; i < 12; i++ {
		lines = append(lines, "C:/WorkSpace/ProjectMaid/Assets/Accelix/Scripts/Domain/CookStation/A/File"+strconv.Itoa(i)+".cs")
	}
	for i := 0; i < 10; i++ {
		lines = append(lines, "C:/WorkSpace/ProjectMaid/Assets/Accelix/Scripts/Domain/CookStation/B/File"+strconv.Itoa(i)+".cs")
	}
	output, err := Reduce(strings.Join(lines, "\n"), DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, output, "$root=C:/WorkSpace/ProjectMaid/Assets/Accelix/Scripts/Domain/CookStation")
	assertContains(t, output, "$root/A/ (12)")
	assertContains(t, output, "  File11.cs")
	assertContains(t, output, "filters=DirectoryGroup")
}
func TestCommonPrefixFilter(t *testing.T) {
	output, err := Reduce("Namespace.Project.Feature.Alpha\nNamespace.Project.Feature.Beta\nNamespace.Project.Feature.Gamma\n", DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, output, "$prefix1=Namespace.Project.Feature.")
	assertContains(t, output, "$prefix1Alpha")
}

func TestDictionaryTokenFilter(t *testing.T) {
	id := "550e8400-e29b-41d4-a716-446655440000"
	output, err := Reduce("created "+id+"\nupdated "+id+"\ndeleted "+id+"\n", DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, output, "$t1="+id)
	assertContains(t, output, "created $t1")
}

func TestBoundedSampleFilter(t *testing.T) {
	options := DefaultOptions()
	options.MaxLines = 12
	lines := []string{}
	for i := 0; i < 40; i++ {
		lines = append(lines, "line "+string(rune('a'+(i%20))))
	}
	lines[20] = "fatal: access denied"
	output, err := Reduce(strings.Join(lines, "\n"), options)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, output, "fatal: access denied")
	assertContains(t, output, "35 lines omitted")
	assertContains(t, output, "line t\nfatal: access denied\nline b")
	if len(linesOf(output)) > options.MaxLines || strings.Count(output, "fatal: access denied") != 1 {
		t.Fatalf("incorrect sample: %s", output)
	}
}

func TestNormalizeRemovesAnsiAndNul(t *testing.T) {
	output, err := Reduce("\x1b[31merror\x1b[0m\x00\n", DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "\x1b") || strings.Contains(output, "\x00") {
		t.Fatalf("expected control chars removed:\n%s", output)
	}
	assertContains(t, output, "error")
}

func TestPathLineGroupDefinesEveryAlias(t *testing.T) {
	output, err := Reduce("./cmd/a.go:1:x\n./cmd/a.go:2:y\n./cmd/b.go:3:z\n./cmd/b.go:4:w\n", DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "$root") {
		t.Fatalf("short root must not be aliased without a definition:\n%s", output)
	}
	assertContains(t, output, "cmd/a.go (2)")
}

func TestPathLineGroupSkipsMixedOutput(t *testing.T) {
	input := "C:/WorkSpace/proj/src/a.go:1:x\nsome context line\nC:/WorkSpace/proj/src/a.go:2:y\nC:/WorkSpace/proj/src/b.go:3:z\n"
	output, err := Reduce(input, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "PathLineGroup") {
		t.Fatalf("mixed output must keep its original order:\n%s", output)
	}
	assertContains(t, output, "some context line")
}

func TestUnchangedOutputHasNoSummary(t *testing.T) {
	output, err := Reduce("On branch master\nnothing to commit\n", DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if output != "On branch master\nnothing to commit\n" {
		t.Fatalf("unchanged output must pass through as-is:\n%q", output)
	}
}

func TestCharLimitKeepsValidUTF8(t *testing.T) {
	options := DefaultOptions()
	options.MaxChars = 100
	lines := []string{}
	for i := 0; i < 20; i++ {
		lines = append(lines, "한글 출력 줄 "+strconv.Itoa(i*7))
	}
	output, err := Reduce(strings.Join(lines, "\n"), options)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(output) {
		t.Fatalf("char limit split a rune:\n%q", output)
	}
}

func TestLimitsAndDiagnosticPriority(t *testing.T) {
	input := strings.Repeat("가", 12500) + "\nERROR: cause\n경고: 반복\n실패: 종료\n"
	for _, chars := range []int{1, 2, 10, 31, 32, 80, 12000} {
		for _, lines := range []int{1, 2, 3, 10, 160} {
			out, err := Reduce(input, Options{MaxLines: lines, MaxChars: chars})
			text := strings.TrimSuffix(out, "\n")
			if err != nil || !utf8.ValidString(text) || utf8.RuneCountInString(text) > chars || len(linesOf(text)) > lines {
				t.Fatalf("limit %d/%d failed: %q (%v)", lines, chars, text, err)
			}
			if chars >= 31 {
				assertContains(t, text, "실패: 종료")
			}
		}
	}
	out, _ := Reduce(input, DefaultOptions())
	assertContains(t, out, "ERROR: cause")
	out, _ = Reduce(input, Options{MaxLines: 1, Focus: "cause"})
	assertContains(t, out, "ERROR: cause")
}

func TestRepeatedErrorsDoNotDisplaceCause(t *testing.T) {
	var input strings.Builder
	for n := 0; n < 170; n++ {
		input.WriteString(strconv.Itoa(n*7) + "\n")
	}
	input.WriteString("fatal: cause\n" + strings.Repeat("error: retry\n", 200))
	out, _ := Reduce(input.String(), DefaultOptions())
	assertContains(t, out, "fatal: cause")
	if strings.Count(out, "error: retry") != 1 {
		t.Fatalf("repeated diagnostics: %s", out)
	}
}

func TestSummaryDoesNotExpandUnicode(t *testing.T) {
	input := strings.Repeat(strings.Repeat("가", 15)+"\n", 3)
	out, _ := Reduce(input, DefaultOptions())
	if utf8.RuneCountInString(out) >= utf8.RuneCountInString(input) {
		t.Fatalf("expanded output: %q", out)
	}
}

func TestBlankLineDoesNotDisplaceText(t *testing.T) {
	out, _ := Reduce("\nhello", Options{MaxLines: 1})
	if out != "hello\n" {
		t.Fatalf("lost text: %q", out)
	}
}

func TestLongSingleLineKeepsFocus(t *testing.T) {
	input := strings.Repeat("한", 300) + "FOCUS" + strings.Repeat("글", 300)
	out, _ := Reduce(input, Options{MaxChars: 25, Focus: "focus"})
	assertContains(t, out, "FOCUS")
}

func TestSharedPartialRune(t *testing.T) {
	prefix := strings.Repeat("a", 24)
	out, _ := Reduce(prefix+"가\n"+prefix+"각\n"+prefix+"간", DefaultOptions())
	if !utf8.ValidString(out) {
		t.Fatalf("invalid UTF-8: %q", out)
	}
}

func TestRangeWithSeveralNumbers(t *testing.T) {
	out, _ := Reduce("build 53 file 098 OK\nbuild 53 file 099 OK\nbuild 53 file 100 OK\nbuild 54 file 101 OK", DefaultOptions())
	assertContains(t, out, "build 53 file 098..100 OK")
	assertContains(t, out, "build 54 file 101 OK")
}

func assertContains(t *testing.T, value string, want string) {
	t.Helper()
	if !strings.Contains(value, want) {
		t.Fatalf("expected %q in:\n%s", want, value)
	}
}
