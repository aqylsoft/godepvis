package collector

import (
	"os"
	"path/filepath"
	"strings"
)

type File struct {
	Path    string
	Content []byte
	Lines   []string
}

func Collect(root string) ([]*File, error) {
	var files []*File
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && shouldSkipDir(info.Name()) {
			return filepath.SkipDir
		}
		if !info.IsDir() && isGoFile(path) {
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files = append(files, &File{
				Path:    path,
				Content: content,
				Lines:   strings.Split(string(content), "\n"),
			})
		}
		return nil
	})
	return files, err
}

func isGoFile(path string) bool {
	return strings.HasSuffix(path, ".go")
}

func shouldSkipDir(name string) bool {
	skip := map[string]bool{
		"vendor": true, ".git": true, "node_modules": true,
		"dist": true, "build": true, ".idea": true,
		"mocks": true, "testdata": true, "test": true,
	}
	return skip[name]
}
