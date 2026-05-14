package formatter

import (
	"fmt"
	"sort"
	"strings"

	"github.com/aqylsoft/godepvis/internal/domain"
)

// ANSI color helpers
const (
	reset  = "\033[0m"
	bold   = "\033[1m"
	red    = "\033[31m"
	yellow = "\033[33m"
	cyan   = "\033[36m"
	gray   = "\033[90m"
	white  = "\033[97;1m"
	green  = "\033[32m"
)

func c(color, s string) string { return color + s + reset }

func Print(roasts []domain.Roast, totalFiles int) {
	if len(roasts) == 0 {
		fmt.Println(c(green, "\n✅ No sins found. Either your code is perfect or the analyzer is broken."))
		return
	}

	byFile := map[string][]domain.Roast{}
	for _, r := range roasts {
		byFile[r.Sin.File] = append(byFile[r.Sin.File], r)
	}

	files := make([]string, 0, len(byFile))
	for f := range byFile {
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool {
		return len(byFile[files[i]]) > len(byFile[files[j]])
	})

	fmt.Println()
	for _, file := range files {
		fileRoasts := byFile[file]

		sinWord := "sin"
		if len(fileRoasts) > 1 {
			sinWord = "sins"
		}
		fmt.Printf("  %s  %s\n",
			c(cyan, file),
			c(gray, fmt.Sprintf("(%d %s)", len(fileRoasts), sinWord)),
		)

		for _, r := range fileRoasts {
			meta := domain.SinMetaMap[r.Sin.Type]
			fmt.Printf("  %s %s %s\n",
				meta.Emoji,
				c(yellow, fmt.Sprintf("line %-4d", r.Sin.Line)),
				c(gray, fmt.Sprintf("[%s]", r.Sin.Type)),
			)
			fmt.Printf("         %s\n\n", c(white, r.Message))
		}
	}

	printScore(roasts, totalFiles)
}

func printScore(roasts []domain.Roast, totalFiles int) {
	sinCount := len(roasts)
	typeCounts := map[domain.SinType]int{}
	fileCounts := map[string]int{}
	for _, r := range roasts {
		typeCounts[r.Sin.Type]++
		fileCounts[r.Sin.File]++
	}

	topFile, topCount := "", 0
	for f, cnt := range fileCounts {
		if cnt > topCount {
			topFile, topCount = f, cnt
		}
	}

	topSin, topSinCount := domain.SinType(""), 0
	for t, cnt := range typeCounts {
		if cnt > topSinCount {
			topSin, topSinCount = t, cnt
		}
	}

	score := 100 - sinCount*2
	if score < 0 {
		score = 0
	}

	status, statusColor := scoreStatus(score)
	line := strings.Repeat("━", 48)

	fmt.Println()
	fmt.Println(c(bold, " "+line))
	fmt.Println(c(red, "  💀 ROAST COMPLETE"))
	fmt.Println(c(bold, " "+line))
	fmt.Printf("  Files analyzed : %d\n", totalFiles)
	fmt.Printf("  Sins found     : %d\n", sinCount)
	fmt.Println()
	fmt.Printf("  Code Quality   : %d/100  %s\n", score, c(statusColor, status))
	fmt.Println()
	if topFile != "" {
		fmt.Printf(c(gray, "  Top offender   : %s (%d sins)\n"), topFile, topCount)
	}
	if topSin != "" {
		meta := domain.SinMetaMap[topSin]
		fmt.Printf(c(gray, "  Most common    : %s %s (%dx)\n"), meta.Emoji, topSin, topSinCount)
	}
	fmt.Println(c(bold, " "+line))
	fmt.Println()
}

func scoreStatus(score int) (string, string) {
	switch {
	case score >= 80:
		return "ACCEPTABLE (suspicious)", green
	case score >= 60:
		return "CONCERNING", yellow
	case score >= 40:
		return "YIKES", red
	default:
		return "PLEASE SEEK HELP", red + bold
	}
}
