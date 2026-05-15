package analyzer

import (
	"strings"
	"testing"

	"github.com/aqylsoft/godepvis/internal/collector"
	"github.com/aqylsoft/godepvis/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func analyzeCode(code string) []domain.Sin {
	lines := strings.Split(code, "\n")
	f := &collector.File{
		Path:    "test.go",
		Content: []byte(code),
		Lines:   lines,
	}
	return Analyze(f)
}

func hasSinType(sins []domain.Sin, sinType domain.SinType) bool {
	for _, s := range sins {
		if s.Type == sinType {
			return true
		}
	}
	return false
}

func TestDetectHugeFunction(t *testing.T) {
	code := `package foo

func bigFunc() {
` + strings.Repeat("\tx := 1\n", 55) + `}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinHugeFunction))
}

func TestDetectHugeMain(t *testing.T) {
	code := `package main

func main() {
` + strings.Repeat("\tx := 1\n", 85) + `}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinHugeMain))
}

func TestDetectDeepNesting(t *testing.T) {
	code := `package foo

func deepFunc() {
	if true {
		if true {
			if true {
				if true {
					if true {
						x := 1
						_ = x
					}
				}
			}
		}
	}
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinDeepNesting))
}

func TestDetectIgnoredError(t *testing.T) {
	code := `package foo

import "os"

func bad() {
	_, _ = os.Open("file.txt")
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinIgnoredError))
}

func TestDetectHardcodedSecret(t *testing.T) {
	code := `package foo

func bad() {
	password := "supersecret123"
	_ = password
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinHardcodedSecret))
}

func TestDetectPanicInLib(t *testing.T) {
	code := `package foo

func bad() {
	panic("oops")
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinPanicInLib))
}

func TestDetectPanicInMainPackageOK(t *testing.T) {
	code := `package main

func someFunc() {
	panic("oops")
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinPanicInLib))
}

func TestDetectTodoComment(t *testing.T) {
	code := `package foo

// TODO: fix this later
func bad() {}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinTodoComment))
}

func TestDetectSelectStar(t *testing.T) {
	code := `package foo

func bad() {
	query := "SELECT * FROM users"
	_ = query
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinSelectStar))
}

func TestDetectGodStruct(t *testing.T) {
	fields := make([]string, 20)
	for i := range fields {
		fields[i] = "\tField" + string(rune('A'+i)) + " int"
	}
	code := `package foo

type BigStruct struct {
` + strings.Join(fields, "\n") + `
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinGodStruct))
}

func TestDetectGodInterface(t *testing.T) {
	code := `package foo

type BigInterface interface {
	Method1()
	Method2()
	Method3()
	Method4()
	Method5()
	Method6()
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinGodInterface))
}

func TestDetectTooManyParams(t *testing.T) {
	code := `package foo

func tooMany(a, b, c, d, e, f, g, h int) {}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinTooManyParams))
}

func TestDetectInitFunction(t *testing.T) {
	code := `package foo

func init() {
	x := 1
	_ = x
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinInitFunction))
}

func TestDetectInitInMainPackageOK(t *testing.T) {
	code := `package main

func init() {
	x := 1
	_ = x
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinInitFunction))
}

func TestDetectGlobalVar(t *testing.T) {
	code := `package foo

var globalState = 42`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinGlobalVar))
}

func TestDetectGlobalVarInMainPackageOK(t *testing.T) {
	code := `package main

var globalState = 42`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinGlobalVar))
}

func TestDetectNakedReturn(t *testing.T) {
	code := `package foo

func nakedReturn() (x int) {
	x = 1
	if x > 0 {
		return
	}
	return
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinNakedReturn))
}

func TestDetectSQLConcat(t *testing.T) {
	code := `package foo

func bad(id string) {
	query := "SELECT name FROM users WHERE id = " + id
	_ = query
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinSQLConcat))
}

func TestDetectExecCommand(t *testing.T) {
	code := `package foo

import "os/exec"

func bad(cmd string) {
	exec.Command(cmd)
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinExecCommand))
}

func TestDetectExecCommandWithLiteralOK(t *testing.T) {
	code := `package foo

import "os/exec"

func ok() {
	exec.Command("ls", "-la")
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinExecCommand))
}

func TestDetectHTTPNoTimeout(t *testing.T) {
	code := `package foo

import "net/http"

func bad() {
	client := http.Client{}
	_ = client
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinHTTPNoTimeout))
}

func TestDetectHTTPWithTimeoutOK(t *testing.T) {
	code := `package foo

import (
	"net/http"
	"time"
)

func ok() {
	client := http.Client{Timeout: 10 * time.Second}
	_ = client
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinHTTPNoTimeout))
}

func TestDetectTLSInsecure(t *testing.T) {
	code := `package foo

import "crypto/tls"

func bad() {
	cfg := tls.Config{InsecureSkipVerify: true}
	_ = cfg
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinTLSInsecure))
}

func TestDetectDeferInLoop(t *testing.T) {
	code := `package foo

import "os"

func bad() {
	for i := 0; i < 10; i++ {
		f, _ := os.Open("file")
		defer f.Close()
	}
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinDeferInLoop))
}

func TestDetectTimeEqual(t *testing.T) {
	code := `package foo

import "time"

func bad() bool {
	return time.Now() == time.Now()
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinTimeEqual))
}

func TestDetectRangePointer(t *testing.T) {
	code := `package foo

func bad() {
	items := []int{1, 2, 3}
	var ptrs []*int
	for _, v := range items {
		ptrs = append(ptrs, &v)
	}
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinRangePointer))
}

func TestDetectStringConcatLoop(t *testing.T) {
	code := `package foo

func bad() {
	result := ""
	for i := 0; i < 10; i++ {
		result += "x"
	}
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinStringConcatLoop))
}

func TestDetectContextBackground(t *testing.T) {
	code := `package foo

import "context"

func bad(ctx context.Context) {
	newCtx := context.Background()
	_ = newCtx
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinContextBackground))
}

func TestDetectContextBackgroundWithoutCtxParamOK(t *testing.T) {
	code := `package foo

import "context"

func ok() {
	ctx := context.Background()
	_ = ctx
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinContextBackground))
}

func TestSkipGeneratedCode(t *testing.T) {
	code := `// Code generated by mockgen. DO NOT EDIT.
package foo

func init() {
	x := 1
	_ = x
}`

	sins := analyzeCode(code)
	assert.Empty(t, sins)
}

func TestSkipTestFiles(t *testing.T) {
	code := `package foo

func TestSomething(t *testing.T) {
	panic("test panic is ok")
}`

	lines := strings.Split(code, "\n")
	f := &collector.File{
		Path:    "foo_test.go",
		Content: []byte(code),
		Lines:   lines,
	}
	sins := Analyze(f)
	assert.False(t, hasSinType(sins, domain.SinPanicInLib))
}

func TestSkipConstructorParams(t *testing.T) {
	code := `package foo

func NewService(a, b, c, d, e, f, g, h int) *Service {
	return &Service{}
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinTooManyParams))
}

func TestSkipSentinelErrors(t *testing.T) {
	code := `package foo

import "errors"

var ErrNotFound = errors.New("not found")
var errInternal = errors.New("internal")`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinGlobalVar))
}

func TestSinDescription(t *testing.T) {
	desc := SinDescription(domain.SinHugeFunction)
	assert.NotEmpty(t, desc)
	assert.Equal(t, "function too long", desc)
}

func TestSinDescriptionUnknown(t *testing.T) {
	desc := SinDescription(domain.SinType("unknown"))
	assert.Equal(t, "unknown", desc)
}

func TestTopOffender(t *testing.T) {
	sins := []domain.Sin{
		{File: "a.go", Type: domain.SinHugeFunction},
		{File: "a.go", Type: domain.SinDeepNesting},
		{File: "b.go", Type: domain.SinHugeFunction},
	}
	top := TopOffender(sins)
	assert.Equal(t, "a.go", top)
}

func TestTopOffenderEmpty(t *testing.T) {
	top := TopOffender(nil)
	assert.Empty(t, top)
}

func TestMostCommonSin(t *testing.T) {
	sins := []domain.Sin{
		{Type: domain.SinHugeFunction},
		{Type: domain.SinHugeFunction},
		{Type: domain.SinDeepNesting},
	}
	most := MostCommonSin(sins)
	assert.Equal(t, domain.SinHugeFunction, most)
}

func TestMostCommonSinEmpty(t *testing.T) {
	most := MostCommonSin(nil)
	assert.Empty(t, most)
}

func TestExtractLines(t *testing.T) {
	lines := []string{"line1", "line2", "line3", "line4", "line5"}

	result := extractLines(lines, 2, 3)
	assert.Equal(t, "line2\nline3\nline4", result)
}

func TestExtractLinesAtStart(t *testing.T) {
	lines := []string{"line1", "line2", "line3"}
	result := extractLines(lines, 0, 2)
	assert.Equal(t, "line1\nline2", result)
}

func TestExtractLinesAtEnd(t *testing.T) {
	lines := []string{"line1", "line2", "line3"}
	result := extractLines(lines, 3, 5)
	assert.Equal(t, "line3", result)
}

func TestMaxNestingDepth(t *testing.T) {
	code := `package foo

func shallow() {
	if true {
		x := 1
		_ = x
	}
}`
	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinDeepNesting))
}

func TestIsGenerated(t *testing.T) {
	generated := []byte("// Code generated by some tool. DO NOT EDIT.\npackage foo")
	assert.True(t, isGenerated(generated))

	normal := []byte("package foo\n\nfunc main() {}")
	assert.False(t, isGenerated(normal))
}

func TestCountParams(t *testing.T) {
	code := `package foo

func multiParams(a, b int, c string) {}`
	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinTooManyParams))
}

func TestSmallStructOK(t *testing.T) {
	code := `package foo

type SmallStruct struct {
	A int
	B string
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinGodStruct))
}

func TestSmallInterfaceOK(t *testing.T) {
	code := `package foo

type SmallInterface interface {
	Method1()
	Method2()
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinGodInterface))
}

func TestShortFunctionOK(t *testing.T) {
	code := `package foo

func shortFunc() {
	x := 1
	_ = x
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinHugeFunction))
}

func TestNoNakedReturnInShortFunc(t *testing.T) {
	code := `package foo

func shortNamed() (x int) {
	return
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinNakedReturn))
}

func TestDeferOutsideLoopOK(t *testing.T) {
	code := `package foo

import "os"

func ok() {
	f, _ := os.Open("file")
	defer f.Close()
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinDeferInLoop))
}

func TestAnalyzeInvalidGoCode(t *testing.T) {
	code := `this is not valid go code at all!!!`
	sins := analyzeCode(code)
	require.Empty(t, sins)
}

func TestFixmeAndHackDetected(t *testing.T) {
	code := `package foo

// FIXME: broken
// HACK: workaround
// XXX: refactor this
func bad() {}`

	sins := analyzeCode(code)
	todoCount := 0
	for _, s := range sins {
		if s.Type == domain.SinTodoComment {
			todoCount++
		}
	}
	assert.Equal(t, 3, todoCount)
}

func TestSecretVariations(t *testing.T) {
	tests := []struct {
		name string
		code string
	}{
		{"password", "package foo\nvar password = \"mysecret123\""},
		{"secret", "package foo\nvar secret = \"topsecret1\""},
		{"token", "package foo\nvar token = \"abcd12345\""},
		{"apikey", "package foo\nvar apikey = \"key1234567\""},
		{"api_key", "package foo\nvar api_key = \"myapikey12\""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sins := analyzeCode(tt.code)
			assert.True(t, hasSinType(sins, domain.SinHardcodedSecret))
		})
	}
}

func TestTLSSecureConfigOK(t *testing.T) {
	code := `package foo

import "crypto/tls"

func ok() {
	cfg := tls.Config{InsecureSkipVerify: false}
	_ = cfg
}`

	sins := analyzeCode(code)
	assert.False(t, hasSinType(sins, domain.SinTLSInsecure))
}

func TestContextTODOAlsoDetected(t *testing.T) {
	code := `package foo

import "context"

func bad(ctx context.Context) {
	newCtx := context.TODO()
	_ = newCtx
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinContextBackground))
}

func TestRangeKeyPointer(t *testing.T) {
	code := `package foo

func bad() {
	items := map[string]int{"a": 1, "b": 2}
	var keys []*string
	for k := range items {
		keys = append(keys, &k)
	}
}`

	sins := analyzeCode(code)
	assert.True(t, hasSinType(sins, domain.SinRangePointer))
}
