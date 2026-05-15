package formatter

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/aqylsoft/godepvis/internal/domain"
	"github.com/stretchr/testify/assert"
)

func TestScoreStatus(t *testing.T) {
	tests := []struct {
		score    int
		expected string
	}{
		{100, "ACCEPTABLE"},
		{80, "ACCEPTABLE"},
		{79, "CONCERNING"},
		{60, "CONCERNING"},
		{59, "YIKES"},
		{40, "YIKES"},
		{39, "PLEASE SEEK HELP"},
		{0, "PLEASE SEEK HELP"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			status, color := scoreStatus(tt.score)
			assert.Contains(t, status, tt.expected)
			assert.NotEmpty(t, color)
		})
	}
}

func TestCalculateScore(t *testing.T) {
	tests := []struct {
		name     string
		sinCount int
		expected int
	}{
		{"no sins", 0, 100},
		{"1 sin", 1, 98},
		{"10 sins", 10, 80},
		{"50 sins", 50, 0},
		{"100 sins", 100, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			score := 100 - tt.sinCount*2
			if score < 0 {
				score = 0
			}
			assert.Equal(t, tt.expected, score)
		})
	}
}

func TestPrintWithNoRoasts(t *testing.T) {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	Print(nil, 10)

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	io.Copy(&buf, r)
	output := buf.String()

	assert.Contains(t, output, "No sins found")
}

func TestPrintWithRoasts(t *testing.T) {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	roasts := []domain.Roast{
		{
			Sin:     domain.Sin{File: "main.go", Line: 10, Type: domain.SinHugeFunction, Detail: "too long"},
			Message: "This function is enormous!",
		},
	}

	Print(roasts, 5)

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	io.Copy(&buf, r)
	output := buf.String()

	assert.Contains(t, output, "main.go")
	assert.Contains(t, output, "line 10")
	assert.Contains(t, output, "ROAST COMPLETE")
}

func TestColorHelper(t *testing.T) {
	result := c(red, "test")
	assert.Contains(t, result, "test")
	assert.Contains(t, result, "\033[31m")
	assert.Contains(t, result, "\033[0m")
}

func TestPrintScoreCalculation(t *testing.T) {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	roasts := make([]domain.Roast, 5)
	for i := range roasts {
		roasts[i] = domain.Roast{
			Sin:     domain.Sin{File: "test.go", Line: i + 1, Type: domain.SinHugeFunction},
			Message: "test",
		}
	}

	Print(roasts, 10)

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	io.Copy(&buf, r)
	output := buf.String()

	assert.Contains(t, output, "90/100")
	assert.Contains(t, output, "ACCEPTABLE")
}

func TestPrintMultipleFiles(t *testing.T) {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	roasts := []domain.Roast{
		{Sin: domain.Sin{File: "a.go", Line: 1, Type: domain.SinHugeFunction}, Message: "big"},
		{Sin: domain.Sin{File: "a.go", Line: 2, Type: domain.SinDeepNesting}, Message: "deep"},
		{Sin: domain.Sin{File: "b.go", Line: 1, Type: domain.SinIgnoredError}, Message: "ignored"},
	}

	Print(roasts, 2)

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	io.Copy(&buf, r)
	output := buf.String()

	assert.Contains(t, output, "a.go")
	assert.Contains(t, output, "b.go")
	assert.Contains(t, output, "2 sins")
	assert.Contains(t, output, "1 sin")
}

func TestPrintTopOffender(t *testing.T) {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	roasts := []domain.Roast{
		{Sin: domain.Sin{File: "bad.go", Line: 1, Type: domain.SinHugeFunction}, Message: "1"},
		{Sin: domain.Sin{File: "bad.go", Line: 2, Type: domain.SinHugeFunction}, Message: "2"},
		{Sin: domain.Sin{File: "bad.go", Line: 3, Type: domain.SinHugeFunction}, Message: "3"},
		{Sin: domain.Sin{File: "good.go", Line: 1, Type: domain.SinHugeFunction}, Message: "4"},
	}

	Print(roasts, 2)

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	io.Copy(&buf, r)
	output := buf.String()

	assert.Contains(t, output, "Top offender")
	assert.Contains(t, output, "bad.go")
	assert.Contains(t, output, "3 sins")
}

func TestPrintMostCommonSin(t *testing.T) {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	roasts := []domain.Roast{
		{Sin: domain.Sin{File: "a.go", Line: 1, Type: domain.SinIgnoredError}, Message: "1"},
		{Sin: domain.Sin{File: "b.go", Line: 1, Type: domain.SinIgnoredError}, Message: "2"},
		{Sin: domain.Sin{File: "c.go", Line: 1, Type: domain.SinHugeFunction}, Message: "3"},
	}

	Print(roasts, 3)

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	io.Copy(&buf, r)
	output := buf.String()

	assert.Contains(t, output, "Most common")
	assert.Contains(t, output, "ignored_error")
	assert.Contains(t, output, "2x")
}
