package analyzer

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/aqylsoft/godepvis/internal/collector"
	"github.com/aqylsoft/godepvis/internal/domain"
)

func Analyze(f *collector.File) []domain.Sin {
	if isGenerated(f.Content) {
		return nil
	}

	isTest := strings.HasSuffix(f.Path, "_test.go")

	var sins []domain.Sin
	sins = append(sins, analyzeFile(f, isTest)...)
	sins = append(sins, checkNoTestFile(f)...)
	return sins
}

func isGenerated(content []byte) bool {
	headerLen := min(500, len(content))
	header := string(content[:headerLen])
	return strings.Contains(header, "Code generated") ||
		strings.Contains(header, "DO NOT EDIT")
}

type fileContext struct {
	file      *collector.File
	fset      *token.FileSet
	isMain    bool
	isTest    bool
	rangeVars map[string]bool
	loopDepth int
	currFunc  *ast.FuncDecl
}

func analyzeFile(f *collector.File, isTest bool) []domain.Sin {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, f.Path, f.Content, parser.ParseComments)
	if err != nil {
		return nil
	}

	ctx := &fileContext{
		file:      f,
		fset:      fset,
		isMain:    node.Name.Name == "main",
		isTest:    isTest,
		rangeVars: make(map[string]bool),
	}

	var sins []domain.Sin
	sins = append(sins, checkDeclarations(ctx, node.Decls)...)
	sins = append(sins, walkAST(ctx, node)...)
	sins = append(sins, regexpChecks(f, isTest)...)
	return sins
}

func checkDeclarations(ctx *fileContext, decls []ast.Decl) []domain.Sin {
	var sins []domain.Sin
	for _, decl := range decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}

		if genDecl.Tok == token.VAR && !ctx.isMain {
			sins = append(sins, checkGlobalVars(ctx, genDecl)...)
		}

		sins = append(sins, checkTypeDecls(ctx, genDecl)...)
	}
	return sins
}

func checkGlobalVars(ctx *fileContext, decl *ast.GenDecl) []domain.Sin {
	var sins []domain.Sin
	for _, spec := range decl.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for i, name := range vs.Names {
			if isAllowedGlobalVar(name.Name, vs, i) {
				continue
			}
			line := ctx.fset.Position(decl.Pos()).Line
			sins = append(sins, domain.Sin{
				Type:    domain.SinGlobalVar,
				File:    ctx.file.Path,
				Line:    line,
				Detail:  fmt.Sprintf("global var %s", name.Name),
				Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
			})
		}
	}
	return sins
}

func isAllowedGlobalVar(name string, vs *ast.ValueSpec, idx int) bool {
	if name == "_" {
		return true
	}
	if strings.HasPrefix(name, "Err") || strings.HasPrefix(name, "err") {
		return true
	}
	if len(name) > 2 && name[0] == 'r' && name[1] == 'e' && name[2] >= 'A' && name[2] <= 'Z' {
		return true
	}
	if strings.HasSuffix(name, "Map") {
		return true
	}
	if idx >= len(vs.Values) {
		return false
	}
	return isConstantInitializer(vs.Values[idx])
}

func isConstantInitializer(expr ast.Expr) bool {
	switch v := expr.(type) {
	case *ast.CompositeLit:
		_, isMap := v.Type.(*ast.MapType)
		return isMap
	case *ast.CallExpr:
		return isRegexpCall(v)
	}
	return false
}

func isRegexpCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	return pkg.Name == "regexp" && (sel.Sel.Name == "MustCompile" || sel.Sel.Name == "Compile")
}

func checkTypeDecls(ctx *fileContext, decl *ast.GenDecl) []domain.Sin {
	var sins []domain.Sin
	for _, spec := range decl.Specs {
		ts, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		switch t := ts.Type.(type) {
		case *ast.StructType:
			if t.Fields != nil && len(t.Fields.List) > 15 {
				line := ctx.fset.Position(ts.Pos()).Line
				sins = append(sins, domain.Sin{
					Type:    domain.SinGodStruct,
					File:    ctx.file.Path,
					Line:    line,
					Detail:  fmt.Sprintf("struct %s has %d fields", ts.Name.Name, len(t.Fields.List)),
					Snippet: strings.Split(extractLines(ctx.file.Lines, line, 5), "\n"),
				})
			}
		case *ast.InterfaceType:
			if t.Methods != nil && len(t.Methods.List) > 5 {
				line := ctx.fset.Position(ts.Pos()).Line
				sins = append(sins, domain.Sin{
					Type:    domain.SinGodInterface,
					File:    ctx.file.Path,
					Line:    line,
					Detail:  fmt.Sprintf("interface %s has %d methods", ts.Name.Name, len(t.Methods.List)),
					Snippet: strings.Split(extractLines(ctx.file.Lines, line, 5), "\n"),
				})
			}
		}
	}
	return sins
}

func walkAST(ctx *fileContext, node *ast.File) []domain.Sin {
	var sins []domain.Sin

	for _, decl := range node.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ctx.currFunc = fn
		sins = append(sins, checkFuncDecl(ctx, fn)...)
		sins = append(sins, walkFuncBody(ctx, fn.Body)...)
	}

	return sins
}

func walkFuncBody(ctx *fileContext, body *ast.BlockStmt) []domain.Sin {
	var sins []domain.Sin

	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			return true
		}

		switch v := n.(type) {
		case *ast.RangeStmt:
			sins = append(sins, walkLoopBody(ctx, v.Body, v)...)
			return false

		case *ast.ForStmt:
			sins = append(sins, walkLoopBody(ctx, v.Body, nil)...)
			return false

		case *ast.UnaryExpr:
			sins = append(sins, checkRangePointer(ctx, v)...)

		case *ast.AssignStmt:
			sins = append(sins, checkIgnoredError(ctx, v)...)

		case *ast.BinaryExpr:
			sins = append(sins, checkTimeComparison(ctx, v)...)

		case *ast.CallExpr:
			sins = append(sins, checkCallExpr(ctx, v)...)

		case *ast.CompositeLit:
			sins = append(sins, checkCompositeLit(ctx, v)...)
		}
		return true
	})

	return sins
}

func walkLoopBody(ctx *fileContext, body *ast.BlockStmt, rangeStmt *ast.RangeStmt) []domain.Sin {
	trackRangeVars(ctx, rangeStmt)
	ctx.loopDepth++
	defer func() { ctx.loopDepth-- }()

	var sins []domain.Sin
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			return true
		}
		nodeSins, descend := inspectLoopNode(ctx, n)
		sins = append(sins, nodeSins...)
		return descend
	})
	return sins
}

func trackRangeVars(ctx *fileContext, rangeStmt *ast.RangeStmt) {
	if rangeStmt == nil {
		return
	}
	trackRangeVar(ctx, rangeStmt.Key)
	trackRangeVar(ctx, rangeStmt.Value)
}

func trackRangeVar(ctx *fileContext, expr ast.Expr) {
	if expr == nil {
		return
	}
	if ident, ok := expr.(*ast.Ident); ok && ident.Name != "_" {
		ctx.rangeVars[ident.Name] = true
	}
}

func inspectLoopNode(ctx *fileContext, n ast.Node) ([]domain.Sin, bool) {
	switch v := n.(type) {
	case *ast.RangeStmt:
		return walkLoopBody(ctx, v.Body, v), false
	case *ast.ForStmt:
		return walkLoopBody(ctx, v.Body, nil), false
	case *ast.GoStmt:
		return nil, false
	case *ast.DeferStmt:
		return checkDeferInLoop(ctx, v), true
	case *ast.UnaryExpr:
		return checkRangePointer(ctx, v), true
	case *ast.AssignStmt:
		return checkIgnoredError(ctx, v), true
	case *ast.BinaryExpr:
		return checkTimeComparison(ctx, v), true
	case *ast.CallExpr:
		return checkCallExpr(ctx, v), true
	case *ast.CompositeLit:
		return checkCompositeLit(ctx, v), true
	}
	return nil, true
}

func checkFuncDecl(ctx *fileContext, fn *ast.FuncDecl) []domain.Sin {
	if fn.Body == nil {
		return nil
	}

	var sins []domain.Sin
	sins = append(sins, checkInitFunc(ctx, fn)...)
	sins = append(sins, checkParamCount(ctx, fn)...)
	sins = append(sins, checkFuncLength(ctx, fn)...)
	sins = append(sins, checkNestingDepth(ctx, fn)...)
	return sins
}

func checkInitFunc(ctx *fileContext, fn *ast.FuncDecl) []domain.Sin {
	if fn.Name.Name != "init" || ctx.isTest || ctx.isMain {
		return nil
	}
	line := ctx.fset.Position(fn.Pos()).Line
	return []domain.Sin{{
		Type:    domain.SinInitFunction,
		File:    ctx.file.Path,
		Line:    line,
		Detail:  "init() function found",
		Snippet: strings.Split(extractLines(ctx.file.Lines, line, 5), "\n"),
	}}
}

func checkParamCount(ctx *fileContext, fn *ast.FuncDecl) []domain.Sin {
	if fn.Type.Params == nil || strings.HasPrefix(fn.Name.Name, "New") {
		return nil
	}
	paramCount := countParams(fn.Type.Params)
	if paramCount <= 7 {
		return nil
	}
	line := ctx.fset.Position(fn.Pos()).Line
	return []domain.Sin{{
		Type:    domain.SinTooManyParams,
		File:    ctx.file.Path,
		Line:    line,
		Detail:  fmt.Sprintf("func %s has %d parameters", fn.Name.Name, paramCount),
		Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
	}}
}

func checkFuncLength(ctx *fileContext, fn *ast.FuncDecl) []domain.Sin {
	start := ctx.fset.Position(fn.Body.Lbrace).Line
	end := ctx.fset.Position(fn.Body.Rbrace).Line
	length := end - start

	if ctx.isMain && fn.Name.Name == "main" && length > 80 {
		return []domain.Sin{{
			Type:    domain.SinHugeMain,
			File:    ctx.file.Path,
			Line:    start,
			Detail:  fmt.Sprintf("%d lines crammed into main()", length),
			Snippet: strings.Split(extractLines(ctx.file.Lines, start, 5), "\n"),
		}}
	}

	if length > 50 {
		return []domain.Sin{{
			Type:    domain.SinHugeFunction,
			File:    ctx.file.Path,
			Line:    start,
			Detail:  fmt.Sprintf("func %s is %d lines long", fn.Name.Name, length),
			Snippet: strings.Split(extractLines(ctx.file.Lines, start, 5), "\n"),
		}}
	}

	if length > 5 && fn.Type.Results != nil && len(fn.Type.Results.List) > 0 {
		return checkNakedReturns(ctx, fn, length)
	}

	return nil
}

func checkNestingDepth(ctx *fileContext, fn *ast.FuncDecl) []domain.Sin {
	depth := maxNestingDepth(fn.Body)
	if depth <= 4 {
		return nil
	}
	line := ctx.fset.Position(fn.Pos()).Line
	return []domain.Sin{{
		Type:    domain.SinDeepNesting,
		File:    ctx.file.Path,
		Line:    line,
		Detail:  fmt.Sprintf("func %s has nesting depth of %d", fn.Name.Name, depth),
		Snippet: strings.Split(extractLines(ctx.file.Lines, line, 5), "\n"),
	}}
}

func countParams(params *ast.FieldList) int {
	count := 0
	for _, field := range params.List {
		if len(field.Names) == 0 {
			count++
		} else {
			count += len(field.Names)
		}
	}
	return count
}

func checkNakedReturns(ctx *fileContext, fn *ast.FuncDecl, length int) []domain.Sin {
	var sins []domain.Sin
	ast.Inspect(fn.Body, func(inner ast.Node) bool {
		if _, ok := inner.(*ast.FuncLit); ok {
			return false
		}
		ret, ok := inner.(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 0 {
			return true
		}
		line := ctx.fset.Position(ret.Pos()).Line
		sins = append(sins, domain.Sin{
			Type:    domain.SinNakedReturn,
			File:    ctx.file.Path,
			Line:    line,
			Detail:  fmt.Sprintf("naked return in func %s (%d lines)", fn.Name.Name, length),
			Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
		})
		return true
	})
	return sins
}

func checkDeferInLoop(ctx *fileContext, ds *ast.DeferStmt) []domain.Sin {
	line := ctx.fset.Position(ds.Pos()).Line
	return []domain.Sin{{
		Type:    domain.SinDeferInLoop,
		File:    ctx.file.Path,
		Line:    line,
		Detail:  "defer inside loop",
		Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
	}}
}

func checkRangePointer(ctx *fileContext, ue *ast.UnaryExpr) []domain.Sin {
	if ue.Op != token.AND {
		return nil
	}
	ident, ok := ue.X.(*ast.Ident)
	if !ok || !ctx.rangeVars[ident.Name] {
		return nil
	}
	line := ctx.fset.Position(ue.Pos()).Line
	return []domain.Sin{{
		Type:    domain.SinRangePointer,
		File:    ctx.file.Path,
		Line:    line,
		Detail:  fmt.Sprintf("pointer to range variable %s", ident.Name),
		Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
	}}
}

func checkIgnoredError(ctx *fileContext, as *ast.AssignStmt) []domain.Sin {
	if len(as.Lhs) != 2 {
		return nil
	}
	ident, ok := as.Lhs[1].(*ast.Ident)
	if !ok || ident.Name != "_" {
		return nil
	}
	if !containsCallExpr(as.Rhs) {
		return nil
	}
	line := ctx.fset.Position(as.Pos()).Line
	return []domain.Sin{{
		Type:    domain.SinIgnoredError,
		File:    ctx.file.Path,
		Line:    line,
		Detail:  "error silently discarded with _",
		Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
	}}
}

func checkTimeComparison(ctx *fileContext, be *ast.BinaryExpr) []domain.Sin {
	if be.Op != token.EQL && be.Op != token.NEQ {
		return nil
	}
	if !isTimeExpr(be.X) && !isTimeExpr(be.Y) {
		return nil
	}
	line := ctx.fset.Position(be.Pos()).Line
	return []domain.Sin{{
		Type:    domain.SinTimeEqual,
		File:    ctx.file.Path,
		Line:    line,
		Detail:  "time.Time compared with == (use .Equal())",
		Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
	}}
}

func checkCallExpr(ctx *fileContext, ce *ast.CallExpr) []domain.Sin {
	var sins []domain.Sin
	sins = append(sins, checkPanicCall(ctx, ce)...)
	sins = append(sins, checkSelectorCall(ctx, ce)...)
	return sins
}

func checkPanicCall(ctx *fileContext, ce *ast.CallExpr) []domain.Sin {
	if ctx.isMain || ctx.isTest {
		return nil
	}
	ident, ok := ce.Fun.(*ast.Ident)
	if !ok || ident.Name != "panic" {
		return nil
	}
	line := ctx.fset.Position(ce.Pos()).Line
	return []domain.Sin{{
		Type:    domain.SinPanicInLib,
		File:    ctx.file.Path,
		Line:    line,
		Detail:  "panic() in library code",
		Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
	}}
}

func checkSelectorCall(ctx *fileContext, ce *ast.CallExpr) []domain.Sin {
	sel, ok := ce.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil
	}

	var sins []domain.Sin
	sins = append(sins, checkExecCommand(ctx, ce, pkg, sel)...)
	sins = append(sins, checkContextMisuse(ctx, ce, pkg, sel)...)
	return sins
}

func checkExecCommand(ctx *fileContext, ce *ast.CallExpr, pkg *ast.Ident, sel *ast.SelectorExpr) []domain.Sin {
	if pkg.Name != "exec" || sel.Sel.Name != "Command" || len(ce.Args) == 0 {
		return nil
	}
	if _, isLit := ce.Args[0].(*ast.BasicLit); isLit {
		return nil
	}
	line := ctx.fset.Position(ce.Pos()).Line
	return []domain.Sin{{
		Type:    domain.SinExecCommand,
		File:    ctx.file.Path,
		Line:    line,
		Detail:  "exec.Command with variable argument",
		Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
	}}
}

func checkContextMisuse(ctx *fileContext, ce *ast.CallExpr, pkg *ast.Ident, sel *ast.SelectorExpr) []domain.Sin {
	if ctx.isMain || ctx.isTest || ctx.currFunc == nil || ctx.currFunc.Name.Name == "init" {
		return nil
	}
	if pkg.Name != "context" || (sel.Sel.Name != "Background" && sel.Sel.Name != "TODO") {
		return nil
	}
	if !hasContextParam(ctx.currFunc) {
		return nil
	}
	line := ctx.fset.Position(ce.Pos()).Line
	return []domain.Sin{{
		Type:    domain.SinContextBackground,
		File:    ctx.file.Path,
		Line:    line,
		Detail:  fmt.Sprintf("context.%s() used when ctx parameter available", sel.Sel.Name),
		Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
	}}
}

func hasContextParam(fn *ast.FuncDecl) bool {
	if fn.Type.Params == nil {
		return false
	}
	for _, field := range fn.Type.Params.List {
		sel, ok := field.Type.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok {
			continue
		}
		if pkg.Name == "context" && sel.Sel.Name == "Context" {
			return true
		}
	}
	return false
}

func checkCompositeLit(ctx *fileContext, cl *ast.CompositeLit) []domain.Sin {
	sel, ok := cl.Type.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil
	}

	var sins []domain.Sin

	if pkg.Name == "http" && sel.Sel.Name == "Client" {
		if !hasField(cl.Elts, "Timeout") {
			line := ctx.fset.Position(cl.Pos()).Line
			sins = append(sins, domain.Sin{
				Type:    domain.SinHTTPNoTimeout,
				File:    ctx.file.Path,
				Line:    line,
				Detail:  "http.Client without Timeout",
				Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
			})
		}
	}

	if pkg.Name == "tls" && sel.Sel.Name == "Config" {
		if hasInsecureSkipVerify(cl.Elts) {
			line := ctx.fset.Position(cl.Pos()).Line
			sins = append(sins, domain.Sin{
				Type:    domain.SinTLSInsecure,
				File:    ctx.file.Path,
				Line:    line,
				Detail:  "TLS InsecureSkipVerify is true",
				Snippet: strings.Split(extractLines(ctx.file.Lines, line, 3), "\n"),
			})
		}
	}

	return sins
}

func hasField(elts []ast.Expr, name string) bool {
	for _, elt := range elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if ok && key.Name == name {
			return true
		}
	}
	return false
}

func hasInsecureSkipVerify(elts []ast.Expr) bool {
	for _, elt := range elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || key.Name != "InsecureSkipVerify" {
			continue
		}
		lit, ok := kv.Value.(*ast.Ident)
		if ok && lit.Name == "true" {
			return true
		}
	}
	return false
}

func isTimeExpr(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		if pkg, ok := e.X.(*ast.Ident); ok {
			return pkg.Name == "time"
		}
	case *ast.CallExpr:
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok {
				return pkg.Name == "time"
			}
		}
	}
	return false
}

var (
	reSecret       = regexp.MustCompile(`(?i)(password|secret|token|apikey|api_key)\s*[:=]+\s*"[^"]{4,}"`)
	reTodo         = regexp.MustCompile(`(?i)//\s*(TODO|FIXME|HACK|XXX)\b`)
	reSelectStar   = regexp.MustCompile(`(?i)SELECT\s+\*`)
	reSQLConcat    = regexp.MustCompile(`(?i)(SELECT|INSERT|UPDATE|DELETE|FROM|WHERE).*"\s*\+`)
	reStringConcat = regexp.MustCompile(`\w+\s*\+=\s*"`)
)

func regexpChecks(f *collector.File, isTest bool) []domain.Sin {
	if isTest {
		return nil
	}

	var sins []domain.Sin
	inLoop := false

	for i, line := range f.Lines {
		lineNum := i + 1
		inLoop = trackLoopState(line, inLoop)
		sins = append(sins, checkLinePatterns(f, line, lineNum, inLoop)...)
	}
	return sins
}

func trackLoopState(line string, inLoop bool) bool {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "for ") || strings.Contains(trimmed, "range ") {
		return true
	}
	if trimmed == "}" {
		return false
	}
	return inLoop
}

func checkLinePatterns(f *collector.File, line string, lineNum int, inLoop bool) []domain.Sin {
	var sins []domain.Sin

	if reSecret.MatchString(line) {
		sins = append(sins, makeSin(f, lineNum, domain.SinHardcodedSecret, "hardcoded credential in source code"))
	}
	if reTodo.MatchString(line) {
		sins = append(sins, domain.Sin{
			Type: domain.SinTodoComment, File: f.Path, Line: lineNum,
			Detail: strings.TrimSpace(line), Snippet: []string{strings.TrimSpace(line)},
		})
	}
	if reSelectStar.MatchString(line) && !isMetaString(line) {
		sins = append(sins, makeSin(f, lineNum, domain.SinSelectStar, "SELECT * in production query"))
	}
	if reSQLConcat.MatchString(line) {
		sins = append(sins, makeSin(f, lineNum, domain.SinSQLConcat, "SQL query built with string concatenation"))
	}
	if inLoop && reStringConcat.MatchString(line) && !strings.Contains(line, "//") {
		sins = append(sins, makeSin(f, lineNum, domain.SinStringConcatLoop, "string concatenation in loop (use strings.Builder)"))
	}

	return sins
}

func makeSin(f *collector.File, lineNum int, sinType domain.SinType, detail string) domain.Sin {
	return domain.Sin{
		Type:    sinType,
		File:    f.Path,
		Line:    lineNum,
		Detail:  detail,
		Snippet: strings.Split(extractLines(f.Lines, lineNum, 3), "\n"),
	}
}

func isMetaString(line string) bool {
	return strings.Contains(line, "MustCompile") ||
		strings.Contains(line, "Compile(") ||
		strings.Contains(line, "Description") ||
		strings.Contains(line, "Detail:") ||
		strings.Contains(line, "makeSin") ||
		strings.Contains(line, "SinSelectStar") ||
		strings.Contains(line, `{"`)
}

func checkNoTestFile(f *collector.File) []domain.Sin {
	if strings.HasSuffix(f.Path, "_test.go") {
		return nil
	}
	if isExcludedFromTestCheck(f.Path) {
		return nil
	}
	dir := filepath.Dir(f.Path)
	matches, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return nil
	}
	if len(matches) == 0 {
		return []domain.Sin{{
			Type:   domain.SinNoTests,
			File:   f.Path,
			Line:   1,
			Detail: "entire package has zero test files",
		}}
	}
	return nil
}

func isExcludedFromTestCheck(path string) bool {
	return strings.Contains(path, "/cmd/") ||
		strings.Contains(path, "\\cmd\\") ||
		strings.HasPrefix(path, "cmd/") ||
		strings.HasPrefix(path, "cmd\\")
}

func extractLines(lines []string, lineNum, count int) string {
	start := max(lineNum-1, 0)
	end := min(start+count, len(lines))
	return strings.Join(lines[start:end], "\n")
}

func maxNestingDepth(node ast.Node) int {
	maxDepth := 0
	var walk func(ast.Node, int)
	walk = func(n ast.Node, depth int) {
		if depth > maxDepth {
			maxDepth = depth
		}
		ast.Inspect(n, func(child ast.Node) bool {
			if child == n {
				return true
			}
			switch child.(type) {
			case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt,
				*ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				walk(child, depth+1)
				return false
			}
			return true
		})
	}
	walk(node, 0)
	return maxDepth
}

func containsCallExpr(exprs []ast.Expr) bool {
	for _, e := range exprs {
		if _, ok := e.(*ast.CallExpr); ok {
			return true
		}
	}
	return false
}

func SinDescription(t domain.SinType) string {
	if meta, ok := domain.SinMetaMap[t]; ok {
		return meta.Description
	}
	return string(t)
}

func TopOffender(sins []domain.Sin) string {
	count := map[string]int{}
	for _, s := range sins {
		count[s.File]++
	}
	top, maxCount := "", 0
	for f, c := range count {
		if c > maxCount {
			maxCount = c
			top = f
		}
	}
	return top
}

func MostCommonSin(sins []domain.Sin) domain.SinType {
	count := map[domain.SinType]int{}
	for _, s := range sins {
		count[s.Type]++
	}
	var top domain.SinType
	maxCount := 0
	for t, c := range count {
		if c > maxCount {
			maxCount = c
			top = t
		}
	}
	return top
}
