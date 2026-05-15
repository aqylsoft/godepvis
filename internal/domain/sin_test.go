package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSinString(t *testing.T) {
	sin := Sin{
		File:   "main.go",
		Line:   42,
		Type:   SinHugeFunction,
		Detail: "func bigFunc is 100 lines long",
	}

	result := sin.String()
	assert.Contains(t, result, "📏")
	assert.Contains(t, result, "main.go:42")
	assert.Contains(t, result, "func bigFunc is 100 lines long")
}

func TestSinStringWithUnknownType(t *testing.T) {
	sin := Sin{
		File:   "test.go",
		Line:   1,
		Type:   SinType("unknown_type"),
		Detail: "some detail",
	}

	result := sin.String()
	assert.Contains(t, result, "test.go:1")
}

func TestSavageLevelInstruction(t *testing.T) {
	tests := []struct {
		level    SavageLevel
		contains string
	}{
		{LevelGentle, "mildly sarcastic"},
		{LevelNormal, "sharp and funny"},
		{LevelSavage, "ruthless"},
	}

	for _, tt := range tests {
		t.Run(tt.contains, func(t *testing.T) {
			instruction := tt.level.Instruction()
			assert.Contains(t, instruction, tt.contains)
		})
	}
}

func TestSavageLevelInstructionDefault(t *testing.T) {
	unknownLevel := SavageLevel(999)
	result := unknownLevel.Instruction()
	assert.Empty(t, result)
}

func TestAllSinTypesHaveMeta(t *testing.T) {
	allTypes := []SinType{
		SinHugeFunction,
		SinDeepNesting,
		SinIgnoredError,
		SinHardcodedSecret,
		SinPanicInLib,
		SinTodoComment,
		SinSelectStar,
		SinMagicNumber,
		SinHugeMain,
		SinNoTests,
		SinGodStruct,
		SinGodInterface,
		SinTooManyParams,
		SinInitFunction,
		SinGlobalVar,
		SinNakedReturn,
		SinSQLConcat,
		SinExecCommand,
		SinHTTPNoTimeout,
		SinTLSInsecure,
		SinDeferInLoop,
		SinTimeEqual,
		SinRangePointer,
		SinStringConcatLoop,
		SinContextBackground,
	}

	for _, sinType := range allTypes {
		t.Run(string(sinType), func(t *testing.T) {
			meta, ok := SinMetaMap[sinType]
			assert.True(t, ok, "missing meta for %s", sinType)
			assert.NotEmpty(t, meta.Emoji, "missing emoji for %s", sinType)
			assert.NotEmpty(t, meta.Description, "missing description for %s", sinType)
		})
	}
}

func TestSinMetaMapHasCorrectEmojis(t *testing.T) {
	tests := []struct {
		sinType SinType
		emoji   string
	}{
		{SinHugeFunction, "📏"},
		{SinIgnoredError, "🙈"},
		{SinPanicInLib, "💣"},
		{SinNoTests, "🧪"},
		{SinDeferInLoop, "🔁"},
	}

	for _, tt := range tests {
		t.Run(string(tt.sinType), func(t *testing.T) {
			meta := SinMetaMap[tt.sinType]
			assert.Equal(t, tt.emoji, meta.Emoji)
		})
	}
}

func TestRoastStruct(t *testing.T) {
	sin := Sin{File: "test.go", Line: 1, Type: SinHugeFunction}
	roast := Roast{
		Sin:     sin,
		Message: "This function is way too long!",
	}

	assert.Equal(t, sin, roast.Sin)
	assert.Equal(t, "This function is way too long!", roast.Message)
}

func TestSinWithSnippet(t *testing.T) {
	sin := Sin{
		File:    "main.go",
		Line:    10,
		Type:    SinDeepNesting,
		Detail:  "nesting depth of 6",
		Snippet: []string{"if true {", "  if true {", "    if true {"},
	}

	assert.Len(t, sin.Snippet, 3)
	assert.Equal(t, "if true {", sin.Snippet[0])
}
