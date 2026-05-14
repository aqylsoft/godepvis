package domain

import "fmt"

type SinType string

const (
	SinHugeFunction    SinType = "huge_function"
	SinDeepNesting     SinType = "deep_nesting"
	SinIgnoredError    SinType = "ignored_error"
	SinHardcodedSecret SinType = "hardcoded_secret"
	SinPanicInLib      SinType = "panic_in_lib"
	SinTodoComment     SinType = "todo_comment"
	SinSelectStar      SinType = "select_star"
	SinMagicNumber     SinType = "magic_number"
	SinHugeMain        SinType = "huge_main"
	SinNoTests         SinType = "no_tests"

	// Architecture / Structure
	SinGodStruct     SinType = "god_struct"
	SinGodInterface  SinType = "god_interface"
	SinTooManyParams SinType = "too_many_params"
	SinInitFunction  SinType = "init_function"
	SinGlobalVar     SinType = "global_var"
	SinNakedReturn   SinType = "naked_return"

	// Security
	SinSQLConcat     SinType = "sql_concat"
	SinExecCommand   SinType = "exec_command"
	SinHTTPNoTimeout SinType = "http_no_timeout"
	SinTLSInsecure   SinType = "tls_insecure"

	// Go-specific bugs
	SinDeferInLoop  SinType = "defer_in_loop"
	SinTimeEqual    SinType = "time_equal"
	SinRangePointer SinType = "range_pointer"

	// Quality
	SinStringConcatLoop  SinType = "string_concat_loop"
	SinContextBackground SinType = "context_background"
)

type SinMeta struct {
	Emoji       string
	Description string
}

var SinMetaMap = map[SinType]SinMeta{
	SinHugeFunction:    {"📏", "function too long"},
	SinDeepNesting:     {"🪆", "deeply nested code"},
	SinIgnoredError:    {"🙈", "ignored error"},
	SinHardcodedSecret: {"🔑", "hardcoded secret"},
	SinPanicInLib:      {"💣", "panic in library code"},
	SinTodoComment:     {"📝", "TODO left forever"},
	SinSelectStar:      {"💾", "SELECT * query"},
	SinMagicNumber:     {"🔢", "magic number"},
	SinHugeMain:        {"🐘", "main() too long"},
	SinNoTests:         {"🧪", "no tests"},

	// Architecture / Structure
	SinGodStruct:     {"🏛️", "god struct (too many fields)"},
	SinGodInterface:  {"📜", "god interface (too many methods)"},
	SinTooManyParams: {"📋", "too many parameters"},
	SinInitFunction:  {"🎬", "init() function"},
	SinGlobalVar:     {"🌍", "global mutable variable"},
	SinNakedReturn:   {"🫣", "naked return"},

	// Security
	SinSQLConcat:     {"💉", "SQL string concatenation"},
	SinExecCommand:   {"🐚", "command injection risk"},
	SinHTTPNoTimeout: {"⏳", "HTTP client without timeout"},
	SinTLSInsecure:   {"🔓", "TLS verification disabled"},

	// Go-specific bugs
	SinDeferInLoop:  {"🔁", "defer in loop"},
	SinTimeEqual:    {"⏰", "time.Time compared with =="},
	SinRangePointer: {"👻", "pointer to range variable"},

	// Quality
	SinStringConcatLoop:  {"🐌", "string concatenation in loop"},
	SinContextBackground: {"🎭", "context.Background() misuse"},
}

type Sin struct {
	File    string
	Line    int
	Type    SinType
	Detail  string
	Snippet []string
}

func (s Sin) String() string {
	meta := SinMetaMap[s.Type]
	return fmt.Sprintf("%s %s:%d — %s", meta.Emoji, s.File, s.Line, s.Detail)
}

type Roast struct {
	Sin     Sin
	Message string
}

type SavageLevel int

const (
	LevelGentle SavageLevel = iota
	LevelNormal
	LevelSavage
)

func (l SavageLevel) Instruction() string {
	switch l {
	case LevelGentle:
		return "Be mildly sarcastic, like a disappointed senior engineer."
	case LevelNormal:
		return "Be sharp and funny, like a brutal code reviewer who has seen too much."
	case LevelSavage:
		return "Be absolutely ruthless. No mercy. Channel your inner Gordon Ramsay but for code."
	}
	return ""
}
