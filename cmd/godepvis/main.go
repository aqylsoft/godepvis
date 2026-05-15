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

type config struct {
	file      string
	savage    bool
	gentle    bool
	lang      string
	maxSins   int
	dryRun    bool
	provider  string
	mcpServer bool
	root      string
}

func main() {
	cfg := parseFlags()

	if cfg.mcpServer {
		runMCPServer()
		return
	}

	provider, apiKey, err := detectProvider(cfg)
	if err != nil && !cfg.dryRun {
		printProviderError()
		os.Exit(1)
	}

	files, err := collectFiles(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ Collection error: %v\n", err)
		os.Exit(1)
	}

	if len(files) == 0 {
		fmt.Println("No .go files found.")
		os.Exit(0)
	}

	sins := analyzeFiles(files)
	fmt.Printf("📋 Found %d sins across %d files\n", len(sins), len(files))

	if len(sins) == 0 {
		fmt.Println("\n✅ Nothing to roast. Your code is either clean or boring.")
		os.Exit(0)
	}

	sins = prioritize(sins, cfg.maxSins)

	if cfg.dryRun {
		printDryRun(sins)
		return
	}

	runRoaster(cfg, provider, apiKey, sins, len(files))
}

func parseFlags() config {
	var cfg config
	flag.StringVar(&cfg.file, "file", "", "analyze a single file")
	flag.BoolVar(&cfg.savage, "savage", false, "no mercy mode")
	flag.BoolVar(&cfg.gentle, "gentle", false, "be a bit nicer")
	flag.StringVar(&cfg.lang, "lang", "en", "roast language (en, ru)")
	flag.IntVar(&cfg.maxSins, "max", 20, "max sins to roast")
	flag.BoolVar(&cfg.dryRun, "dry", false, "find sins but skip LLM (free preview)")
	flag.StringVar(&cfg.provider, "provider", "", "force provider: anthropic, openai, ollama")
	flag.BoolVar(&cfg.mcpServer, "mcp", false, "run as MCP server for Claude Code integration")
	flag.Parse()

	cfg.root = "."
	if flag.NArg() > 0 {
		cfg.root = flag.Arg(0)
	}
	return cfg
}

func runMCPServer() {
	server := mcp.NewServer()
	if err := server.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "MCP server error: %v\n", err)
		os.Exit(1)
	}
}

func detectProvider(cfg config) (roaster.Provider, string, error) {
	if cfg.provider != "" {
		return detectManualProvider(cfg.provider)
	}
	return roaster.DetectProvider(
		os.Getenv("ANTHROPIC_API_KEY"),
		os.Getenv("OPENAI_API_KEY"),
	)
}

func detectManualProvider(name string) (roaster.Provider, string, error) {
	provider := roaster.Provider(name)
	switch provider {
	case roaster.ProviderAnthropic:
		key := os.Getenv("ANTHROPIC_API_KEY")
		if key == "" {
			return "", "", fmt.Errorf("ANTHROPIC_API_KEY not set")
		}
		return provider, key, nil
	case roaster.ProviderOpenAI:
		key := os.Getenv("OPENAI_API_KEY")
		if key == "" {
			return "", "", fmt.Errorf("OPENAI_API_KEY not set")
		}
		return provider, key, nil
	case roaster.ProviderOllama:
		return provider, "", nil
	default:
		return "", "", fmt.Errorf("unknown provider: %s", name)
	}
}

func printProviderError() {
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
}

func collectFiles(cfg config) ([]*collector.File, error) {
	fmt.Println("🔍 Scanning for sins...")

	if cfg.file != "" {
		content, err := os.ReadFile(cfg.file)
		if err != nil {
			return nil, fmt.Errorf("cannot read file: %w", err)
		}
		return []*collector.File{{
			Path:    cfg.file,
			Content: content,
			Lines:   strings.Split(string(content), "\n"),
		}}, nil
	}

	return collector.Collect(cfg.root)
}

func analyzeFiles(files []*collector.File) []domain.Sin {
	seenNoTest := map[string]bool{}
	var sins []domain.Sin
	for _, f := range files {
		for _, s := range analyzer.Analyze(f) {
			if s.Type == domain.SinNoTests {
				if seenNoTest[s.File] {
					continue
				}
				seenNoTest[s.File] = true
			}
			sins = append(sins, s)
		}
	}
	return sins
}

func printDryRun(sins []domain.Sin) {
	fmt.Println("\n--- DRY RUN ---")
	for _, s := range sins {
		fmt.Println(s.String())
	}
}

func runRoaster(cfg config, provider roaster.Provider, apiKey string, sins []domain.Sin, fileCount int) {
	level := domain.LevelNormal
	if cfg.savage {
		level = domain.LevelSavage
	} else if cfg.gentle {
		level = domain.LevelGentle
	}

	fmt.Printf("🔥 Roasting %d sins with %s...\n", len(sins), provider)

	r := roaster.New(provider, apiKey, level, cfg.lang)
	roasts, err := r.RoastAll(context.Background(), sins)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ Roaster error: %v\n", err)
		os.Exit(1)
	}

	formatter.Print(roasts, fileCount)
}

func prioritize(sins []domain.Sin, maxCount int) []domain.Sin {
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
	if len(sins) > maxCount {
		return sins[:maxCount]
	}
	return sins
}
