package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/aqylsoft/godepvis/internal/analyzer"
	"github.com/aqylsoft/godepvis/internal/collector"
	"github.com/aqylsoft/godepvis/internal/domain"
	"github.com/aqylsoft/godepvis/internal/formatter"
	"github.com/aqylsoft/godepvis/internal/mcp"
	"github.com/aqylsoft/godepvis/internal/roaster"
)

func main() {
	var (
		file      = flag.String("file", "", "analyze a single file")
		savage    = flag.Bool("savage", false, "no mercy mode")
		gentle    = flag.Bool("gentle", false, "be a bit nicer")
		lang      = flag.String("lang", "en", "roast language (en, ru)")
		maxSins   = flag.Int("max", 20, "max sins to roast")
		dryRun    = flag.Bool("dry", false, "find sins but skip LLM (free preview)")
		provider  = flag.String("provider", "", "force provider: anthropic, openai, ollama")
		mcpServer = flag.Bool("mcp", false, "run as MCP server for Claude Code integration")
	)
	flag.Parse()

	// Run as MCP server if requested
	if *mcpServer {
		server := mcp.NewServer()
		if err := server.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "MCP server error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// Auto-detect provider
	var llmProvider roaster.Provider
	var apiKey string
	var providerErr error

	if *provider != "" {
		// Manual provider selection
		llmProvider = roaster.Provider(*provider)
		switch llmProvider {
		case roaster.ProviderAnthropic:
			apiKey = os.Getenv("ANTHROPIC_API_KEY")
			if apiKey == "" {
				providerErr = fmt.Errorf("ANTHROPIC_API_KEY not set")
			}
		case roaster.ProviderOpenAI:
			apiKey = os.Getenv("OPENAI_API_KEY")
			if apiKey == "" {
				providerErr = fmt.Errorf("OPENAI_API_KEY not set")
			}
		case roaster.ProviderOllama:
			// No key needed
		default:
			providerErr = fmt.Errorf("unknown provider: %s", *provider)
		}
	} else {
		// Auto-detect
		llmProvider, apiKey, providerErr = roaster.DetectProvider(
			os.Getenv("ANTHROPIC_API_KEY"),
			os.Getenv("OPENAI_API_KEY"),
		)
	}

	if providerErr != nil && !*dryRun {
		fmt.Fprintln(os.Stderr, "⚠️  No LLM provider found. Checked:")
		fmt.Fprintln(os.Stderr, "   - ANTHROPIC_API_KEY (not set)")
		fmt.Fprintln(os.Stderr, "   - OPENAI_API_KEY (not set)")
		fmt.Fprintln(os.Stderr, "   - Ollama at localhost:11434 (not running)")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "💡 Options:")
		fmt.Fprintln(os.Stderr, "   1. Set ANTHROPIC_API_KEY or OPENAI_API_KEY")
		fmt.Fprintln(os.Stderr, "   2. Install Ollama: curl -fsSL https://ollama.com/install.sh | sh")
		fmt.Fprintln(os.Stderr, "      Then: ollama pull llama3.2 && ollama serve")
		fmt.Fprintln(os.Stderr, "   3. Use --dry to preview sins without roasting")
		os.Exit(1)
	}

	level := domain.LevelNormal
	if *savage {
		level = domain.LevelSavage
	} else if *gentle {
		level = domain.LevelGentle
	}

	root := "."
	if flag.NArg() > 0 {
		root = flag.Arg(0)
	}

	fmt.Println("🔍 Scanning for sins...")

	var files []*collector.File
	var err error

	if *file != "" {
		content, readErr := os.ReadFile(*file)
		if readErr != nil {
			fmt.Fprintf(os.Stderr, "❌ Cannot read file: %v\n", readErr)
			os.Exit(1)
		}
		files = []*collector.File{{
			Path:    *file,
			Content: content,
			Lines:   strings.Split(string(content), "\n"),
		}}
	} else {
		files, err = collector.Collect(root)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ Collection error: %v\n", err)
			os.Exit(1)
		}
	}

	if len(files) == 0 {
		fmt.Println("No .go files found.")
		os.Exit(0)
	}

	// Analyze — deduplicate no-test sins per package dir
	seenNoTest := map[string]bool{}
	var allSins []domain.Sin
	for _, f := range files {
		for _, s := range analyzer.Analyze(f) {
			if s.Type == domain.SinNoTests {
				if seenNoTest[s.File] {
					continue
				}
				seenNoTest[s.File] = true
			}
			allSins = append(allSins, s)
		}
	}

	fmt.Printf("📋 Found %d sins across %d files\n", len(allSins), len(files))

	if len(allSins) == 0 {
		fmt.Println("\n✅ Nothing to roast. Your code is either clean or boring.")
		os.Exit(0)
	}

	allSins = prioritize(allSins, *maxSins)

	if *dryRun {
		fmt.Println("\n--- DRY RUN ---")
		for _, s := range allSins {
			fmt.Println(s.String())
		}
		return
	}

	fmt.Printf("🔥 Roasting %d sins with %s...\n", len(allSins), llmProvider)

	r := roaster.New(llmProvider, apiKey, level, *lang)
	roasts, err := r.RoastAll(context.Background(), allSins)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ Roaster error: %v\n", err)
		os.Exit(1)
	}

	formatter.Print(roasts, len(files))
}

func prioritize(sins []domain.Sin, max int) []domain.Sin {
	priority := map[domain.SinType]int{
		domain.SinHardcodedSecret: 0,
		domain.SinPanicInLib:      1,
		domain.SinHugeMain:        2,
		domain.SinHugeFunction:    3,
		domain.SinIgnoredError:    4,
		domain.SinDeepNesting:     5,
		domain.SinSelectStar:      6,
		domain.SinNoTests:         7,
		domain.SinTodoComment:     8,
		domain.SinMagicNumber:     9,
	}
	sort.Slice(sins, func(i, j int) bool {
		pi, pj := priority[sins[i].Type], priority[sins[j].Type]
		if pi != pj {
			return pi < pj
		}
		return sins[i].File < sins[j].File
	})
	if len(sins) > max {
		return sins[:max]
	}
	return sins
}
