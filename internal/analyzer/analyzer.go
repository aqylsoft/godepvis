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
	// Skip generated code entirely
	if isGenerated(f.Content) {
		return nil
	}

	isTest := strings.HasSuffix(f.Path, "_test.go")

	var sins []domain.Sin
	fileSins := analyzeFile(f, isTest)
	sins = append(sins, fileSins...)
	sins = append(sins, checkNoTestFile(f)...)
	return sins
}

// isGenerated checks if file is auto-generated code
func isGenerated(content []byte) bool {
	// Check first 500 bytes for generation markers
	headerLen := 500
	if len(content) < headerLen {
		headerLen = len(content)
	}
	header := string(content[:headerLen])
	return strings.Contains(header, "Code generated") ||
		strings.Contains(header, "DO NOT EDIT")
}

func analyzeFile(f *collector.File, isTest bool) []domain.Sin {
	var sins []domain.Sin
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, f.Path, f.Content, parser.ParseComments)
	if err != nil {
		return nil
	}
	isMain := node.Name.Name == "main"

	// Track range variables for range_pointer check
	rangeVars := make(map[string]bool)

	// Check top-level declarations
	for _, decl := range node.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			// Skip global var check in main package (it's common there)
			if d.Tok == token.VAR && !isMain {
				for _, spec := range d.Specs {
					if vs, ok := spec.(*ast.ValueSpec); ok {
						for _, name := range vs.Names {
							// Skip: _, sentinel errors (ErrXxx), and common patterns
							if name.Name == "_" ||
								strings.HasPrefix(name.Name, "Err") ||
								strings.HasPrefix(name.Name, "err") {
								continue
							}
							line := fset.Position(d.Pos()).Line
							sins = append(sins, domain.Sin{
								Type:    domain.SinGlobalVar,
								File:    f.Path,
								Line:    line,
								Detail:  fmt.Sprintf("global var %s", name.Name),
								Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
							})
						}
					}
				}
			}
			// Check for god struct and god interface
			for _, spec := range d.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok {
					switch t := ts.Type.(type) {
					case *ast.StructType:
						if t.Fields != nil && len(t.Fields.List) > 15 {
							line := fset.Position(ts.Pos()).Line
							sins = append(sins, domain.Sin{
								Type:    domain.SinGodStruct,
								File:    f.Path,
								Line:    line,
								Detail:  fmt.Sprintf("struct %s has %d fields", ts.Name.Name, len(t.Fields.List)),
								Snippet: strings.Split(extractLines(f.Lines, line, 5), "\n"),
							})
						}
					case *ast.InterfaceType:
						if t.Methods != nil && len(t.Methods.List) > 5 {
							line := fset.Position(ts.Pos()).Line
							sins = append(sins, domain.Sin{
								Type:    domain.SinGodInterface,
								File:    f.Path,
								Line:    line,
								Detail:  fmt.Sprintf("interface %s has %d methods", ts.Name.Name, len(t.Methods.List)),
								Snippet: strings.Split(extractLines(f.Lines, line, 5), "\n"),
							})
						}
					}
				}
			}
		}
	}

	var currentFunc *ast.FuncDecl
	var loopDepth int

	ast.Inspect(node, func(n ast.Node) bool {
		if n == nil {
			// Exiting a node
			return true
		}

		switch v := n.(type) {
		case *ast.FuncDecl:
			currentFunc = v
			if v.Body == nil {
				return true
			}

			// Check init function (skip in main package - it's common there)
			if v.Name.Name == "init" && !isTest && !isMain {
				line := fset.Position(v.Pos()).Line
				sins = append(sins, domain.Sin{
					Type:    domain.SinInitFunction,
					File:    f.Path,
					Line:    line,
					Detail:  "init() function found",
					Snippet: strings.Split(extractLines(f.Lines, line, 5), "\n"),
				})
			}

			// Check too many params (skip constructors New*)
			if v.Type.Params != nil && !strings.HasPrefix(v.Name.Name, "New") {
				paramCount := 0
				for _, field := range v.Type.Params.List {
					if len(field.Names) == 0 {
						paramCount++
					} else {
						paramCount += len(field.Names)
					}
				}
				if paramCount > 7 {
					line := fset.Position(v.Pos()).Line
					sins = append(sins, domain.Sin{
						Type:    domain.SinTooManyParams,
						File:    f.Path,
						Line:    line,
						Detail:  fmt.Sprintf("func %s has %d parameters", v.Name.Name, paramCount),
						Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
					})
				}
			}

			start := fset.Position(v.Body.Lbrace).Line
			end := fset.Position(v.Body.Rbrace).Line
			length := end - start

			if isMain && v.Name.Name == "main" && length > 80 {
				sins = append(sins, domain.Sin{
					Type:    domain.SinHugeMain,
					File:    f.Path,
					Line:    start,
					Detail:  fmt.Sprintf("%d lines crammed into main()", length),
					Snippet: strings.Split(extractLines(f.Lines, start, 5), "\n"),
				})
				return true
			}
			if length > 50 {
				sins = append(sins, domain.Sin{
					Type:    domain.SinHugeFunction,
					File:    f.Path,
					Line:    start,
					Detail:  fmt.Sprintf("func %s is %d lines long", v.Name.Name, length),
					Snippet: strings.Split(extractLines(f.Lines, start, 5), "\n"),
				})
			}
			if depth := maxNestingDepth(v.Body); depth > 4 {
				sins = append(sins, domain.Sin{
					Type:    domain.SinDeepNesting,
					File:    f.Path,
					Line:    fset.Position(v.Pos()).Line,
					Detail:  fmt.Sprintf("func %s has nesting depth of %d", v.Name.Name, depth),
					Snippet: strings.Split(extractLines(f.Lines, fset.Position(v.Pos()).Line, 5), "\n"),
				})
			}

			// Check for naked returns in long functions
			if length > 5 && v.Type.Results != nil && len(v.Type.Results.List) > 0 {
				ast.Inspect(v.Body, func(inner ast.Node) bool {
					if ret, ok := inner.(*ast.ReturnStmt); ok && len(ret.Results) == 0 {
						line := fset.Position(ret.Pos()).Line
						sins = append(sins, domain.Sin{
							Type:    domain.SinNakedReturn,
							File:    f.Path,
							Line:    line,
							Detail:  fmt.Sprintf("naked return in func %s (%d lines)", v.Name.Name, length),
							Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
						})
					}
					return true
				})
			}

		case *ast.RangeStmt:
			loopDepth++
			defer func() { loopDepth-- }()
			// Track range variables
			if v.Key != nil {
				if ident, ok := v.Key.(*ast.Ident); ok && ident.Name != "_" {
					rangeVars[ident.Name] = true
					defer delete(rangeVars, ident.Name)
				}
			}
			if v.Value != nil {
				if ident, ok := v.Value.(*ast.Ident); ok && ident.Name != "_" {
					rangeVars[ident.Name] = true
					defer delete(rangeVars, ident.Name)
				}
			}

		case *ast.ForStmt:
			loopDepth++
			defer func() { loopDepth-- }()

		case *ast.DeferStmt:
			if loopDepth > 0 {
				line := fset.Position(v.Pos()).Line
				sins = append(sins, domain.Sin{
					Type:    domain.SinDeferInLoop,
					File:    f.Path,
					Line:    line,
					Detail:  "defer inside loop",
					Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
				})
			}

		case *ast.UnaryExpr:
			// Check for pointer to range variable
			if v.Op == token.AND {
				if ident, ok := v.X.(*ast.Ident); ok {
					if rangeVars[ident.Name] {
						line := fset.Position(v.Pos()).Line
						sins = append(sins, domain.Sin{
							Type:    domain.SinRangePointer,
							File:    f.Path,
							Line:    line,
							Detail:  fmt.Sprintf("pointer to range variable %s", ident.Name),
							Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
						})
					}
				}
			}

		case *ast.AssignStmt:
			// Check for ignored error
			if len(v.Lhs) == 2 {
				if ident, ok := v.Lhs[1].(*ast.Ident); ok && ident.Name == "_" {
					if isCallExpr(v.Rhs) {
						line := fset.Position(v.Pos()).Line
						sins = append(sins, domain.Sin{
							Type:    domain.SinIgnoredError,
							File:    f.Path,
							Line:    line,
							Detail:  "error silently discarded with _",
							Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
						})
					}
				}
			}

		case *ast.BinaryExpr:
			// Check for time.Time comparison with ==
			if v.Op == token.EQL || v.Op == token.NEQ {
				if isTimeExpr(v.X) || isTimeExpr(v.Y) {
					line := fset.Position(v.Pos()).Line
					sins = append(sins, domain.Sin{
						Type:    domain.SinTimeEqual,
						File:    f.Path,
						Line:    line,
						Detail:  "time.Time compared with == (use .Equal())",
						Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
					})
				}
			}

		case *ast.CallExpr:
			// Skip panic check in test files and main packages
			if !isMain && !isTest {
				if ident, ok := v.Fun.(*ast.Ident); ok && ident.Name == "panic" {
					line := fset.Position(v.Pos()).Line
					sins = append(sins, domain.Sin{
						Type:    domain.SinPanicInLib,
						File:    f.Path,
						Line:    line,
						Detail:  "panic() in library code",
						Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
					})
				}
			}

			// Check for exec.Command
			if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
				if pkg, ok := sel.X.(*ast.Ident); ok {
					if pkg.Name == "exec" && sel.Sel.Name == "Command" {
						// Check if first argument is not a string literal
						if len(v.Args) > 0 {
							if _, isLit := v.Args[0].(*ast.BasicLit); !isLit {
								line := fset.Position(v.Pos()).Line
								sins = append(sins, domain.Sin{
									Type:    domain.SinExecCommand,
									File:    f.Path,
									Line:    line,
									Detail:  "exec.Command with variable argument",
									Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
								})
							}
						}
					}
				}
			}

			// Check for context.Background() in non-main, non-init, non-test
			if !isMain && !isTest && currentFunc != nil && currentFunc.Name.Name != "init" {
				if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
					if pkg, ok := sel.X.(*ast.Ident); ok {
						if pkg.Name == "context" && (sel.Sel.Name == "Background" || sel.Sel.Name == "TODO") {
							// Check if function has context parameter
							if currentFunc.Type.Params != nil {
								hasCtx := false
								for _, field := range currentFunc.Type.Params.List {
									if sel, ok := field.Type.(*ast.SelectorExpr); ok {
										if pkg, ok := sel.X.(*ast.Ident); ok {
											if pkg.Name == "context" && sel.Sel.Name == "Context" {
												hasCtx = true
												break
											}
										}
									}
								}
								if hasCtx {
									line := fset.Position(v.Pos()).Line
									sins = append(sins, domain.Sin{
										Type:    domain.SinContextBackground,
										File:    f.Path,
										Line:    line,
										Detail:  fmt.Sprintf("context.%s() used when ctx parameter available", sel.Sel.Name),
										Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
									})
								}
							}
						}
					}
				}
			}

		case *ast.CompositeLit:
			// Check for http.Client{} without Timeout
			if sel, ok := v.Type.(*ast.SelectorExpr); ok {
				if pkg, ok := sel.X.(*ast.Ident); ok {
					if pkg.Name == "http" && sel.Sel.Name == "Client" {
						hasTimeout := false
						for _, elt := range v.Elts {
							if kv, ok := elt.(*ast.KeyValueExpr); ok {
								if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "Timeout" {
									hasTimeout = true
									break
								}
							}
						}
						if !hasTimeout {
							line := fset.Position(v.Pos()).Line
							sins = append(sins, domain.Sin{
								Type:    domain.SinHTTPNoTimeout,
								File:    f.Path,
								Line:    line,
								Detail:  "http.Client without Timeout",
								Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
							})
						}
					}

					// Check for tls.Config with InsecureSkipVerify
					if pkg.Name == "tls" && sel.Sel.Name == "Config" {
						for _, elt := range v.Elts {
							if kv, ok := elt.(*ast.KeyValueExpr); ok {
								if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "InsecureSkipVerify" {
									if lit, ok := kv.Value.(*ast.Ident); ok && lit.Name == "true" {
										line := fset.Position(v.Pos()).Line
										sins = append(sins, domain.Sin{
											Type:    domain.SinTLSInsecure,
											File:    f.Path,
											Line:    line,
											Detail:  "TLS InsecureSkipVerify is true",
											Snippet: strings.Split(extractLines(f.Lines, line, 3), "\n"),
										})
									}
								}
							}
						}
					}
				}
			}
		}
		return true
	})

	sins = append(sins, regexpChecks(f, isTest)...)
	return sins
}

// isTimeExpr checks if expression looks like time.Time
func isTimeExpr(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		if pkg, ok := e.X.(*ast.Ident); ok {
			return pkg.Name == "time"
		}
	case *ast.CallExpr:
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok {
				if pkg.Name == "time" {
					return true
				}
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
	reStringConcat = regexp.MustCompile(`\w+\s*\+=\s*["\w]`)
)

func regexpChecks(f *collector.File, isTest bool) []domain.Sin {
	var sins []domain.Sin
	inLoop := false

	for i, line := range f.Lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)

		// Track if we're in a loop (simple heuristic)
		if strings.HasPrefix(trimmed, "for ") || strings.Contains(trimmed, "range ") {
			inLoop = true
		}
		if trimmed == "}" {
			inLoop = false
		}

		// Skip hardcoded secret check in test files
		if !isTest && reSecret.MatchString(line) {
			sins = append(sins, domain.Sin{
				Type:    domain.SinHardcodedSecret,
				File:    f.Path,
				Line:    lineNum,
				Detail:  "hardcoded credential in source code",
				Snippet: strings.Split(extractLines(f.Lines, lineNum, 3), "\n"),
			})
		}
		if reTodo.MatchString(line) {
			sins = append(sins, domain.Sin{
				Type:    domain.SinTodoComment,
				File:    f.Path,
				Line:    lineNum,
				Detail:  strings.TrimSpace(line),
				Snippet: []string{strings.TrimSpace(line)},
			})
		}
		if reSelectStar.MatchString(line) {
			sins = append(sins, domain.Sin{
				Type:    domain.SinSelectStar,
				File:    f.Path,
				Line:    lineNum,
				Detail:  "SELECT * in production query",
				Snippet: strings.Split(extractLines(f.Lines, lineNum, 3), "\n"),
			})
		}
		// SQL string concatenation
		if !isTest && reSQLConcat.MatchString(line) {
			sins = append(sins, domain.Sin{
				Type:    domain.SinSQLConcat,
				File:    f.Path,
				Line:    lineNum,
				Detail:  "SQL query built with string concatenation",
				Snippet: strings.Split(extractLines(f.Lines, lineNum, 3), "\n"),
			})
		}
		// String concatenation in loop
		if inLoop && reStringConcat.MatchString(line) && !strings.Contains(line, "//") {
			sins = append(sins, domain.Sin{
				Type:    domain.SinStringConcatLoop,
				File:    f.Path,
				Line:    lineNum,
				Detail:  "string concatenation in loop (use strings.Builder)",
				Snippet: strings.Split(extractLines(f.Lines, lineNum, 3), "\n"),
			})
		}
	}
	return sins
}

func checkNoTestFile(f *collector.File) []domain.Sin {
	if strings.HasSuffix(f.Path, "_test.go") {
		return nil
	}
	dir := filepath.Dir(f.Path)
	matches, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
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

func extractLines(lines []string, lineNum, count int) string {
	start := lineNum - 1
	if start < 0 {
		start = 0
	}
	end := start + count
	if end > len(lines) {
		end = len(lines)
	}
	return strings.Join(lines[start:end], "\n")
}

func maxNestingDepth(node ast.Node) int {
	max := 0
	var walk func(ast.Node, int)
	walk = func(n ast.Node, depth int) {
		if depth > max {
			max = depth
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
	return max
}

func isCallExpr(exprs []ast.Expr) bool {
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
	top, max := "", 0
	for f, c := range count {
		if c > max {
			max = c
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
	max := 0
	for t, c := range count {
		if c > max {
			max = c
			top = t
		}
	}
	return top
}
