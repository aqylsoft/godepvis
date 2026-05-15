package collector

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCollect(t *testing.T) {
	tmpDir := t.TempDir()

	err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte("package main"), 0644)
	require.NoError(t, err)

	err = os.WriteFile(filepath.Join(tmpDir, "helper.go"), []byte("package main"), 0644)
	require.NoError(t, err)

	files, err := Collect(tmpDir)
	require.NoError(t, err)
	assert.Len(t, files, 2)
}

func TestCollectSkipsVendor(t *testing.T) {
	tmpDir := t.TempDir()

	vendorDir := filepath.Join(tmpDir, "vendor")
	require.NoError(t, os.Mkdir(vendorDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(vendorDir, "lib.go"), []byte("package lib"), 0644))

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte("package main"), 0644))

	files, err := Collect(tmpDir)
	require.NoError(t, err)
	assert.Len(t, files, 1)
	assert.Equal(t, filepath.Join(tmpDir, "main.go"), files[0].Path)
}

func TestCollectSkipsGitDir(t *testing.T) {
	tmpDir := t.TempDir()

	gitDir := filepath.Join(tmpDir, ".git")
	require.NoError(t, os.Mkdir(gitDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(gitDir, "hooks.go"), []byte("package git"), 0644))

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte("package main"), 0644))

	files, err := Collect(tmpDir)
	require.NoError(t, err)
	assert.Len(t, files, 1)
}

func TestCollectSkipsMocks(t *testing.T) {
	tmpDir := t.TempDir()

	mocksDir := filepath.Join(tmpDir, "mocks")
	require.NoError(t, os.Mkdir(mocksDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(mocksDir, "mock.go"), []byte("package mocks"), 0644))

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte("package main"), 0644))

	files, err := Collect(tmpDir)
	require.NoError(t, err)
	assert.Len(t, files, 1)
}

func TestCollectSkipsTestdata(t *testing.T) {
	tmpDir := t.TempDir()

	testdataDir := filepath.Join(tmpDir, "testdata")
	require.NoError(t, os.Mkdir(testdataDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(testdataDir, "fixture.go"), []byte("package testdata"), 0644))

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte("package main"), 0644))

	files, err := Collect(tmpDir)
	require.NoError(t, err)
	assert.Len(t, files, 1)
}

func TestCollectReturnsFileContent(t *testing.T) {
	tmpDir := t.TempDir()

	content := "package main\n\nfunc main() {}\n"
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(content), 0644))

	files, err := Collect(tmpDir)
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, content, string(files[0].Content))
	assert.Equal(t, []string{"package main", "", "func main() {}", ""}, files[0].Lines)
}

func TestCollectEmptyDir(t *testing.T) {
	tmpDir := t.TempDir()

	files, err := Collect(tmpDir)
	require.NoError(t, err)
	assert.Empty(t, files)
}

func TestCollectNonGoFiles(t *testing.T) {
	tmpDir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "readme.md"), []byte("# README"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "config.json"), []byte("{}"), 0644))

	files, err := Collect(tmpDir)
	require.NoError(t, err)
	assert.Empty(t, files)
}

func TestCollectNestedDirs(t *testing.T) {
	tmpDir := t.TempDir()

	subDir := filepath.Join(tmpDir, "pkg", "util")
	require.NoError(t, os.MkdirAll(subDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(subDir, "util.go"), []byte("package util"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte("package main"), 0644))

	files, err := Collect(tmpDir)
	require.NoError(t, err)
	assert.Len(t, files, 2)
}

func TestIsGoFile(t *testing.T) {
	assert.True(t, isGoFile("main.go"))
	assert.True(t, isGoFile("/path/to/file.go"))
	assert.False(t, isGoFile("main.txt"))
	assert.False(t, isGoFile("go.mod"))
	assert.True(t, isGoFile(".go"))
}

func TestShouldSkipDir(t *testing.T) {
	skipDirs := []string{"vendor", ".git", "node_modules", "dist", "build", ".idea", "mocks", "testdata", "test"}
	for _, dir := range skipDirs {
		assert.True(t, shouldSkipDir(dir), "expected %s to be skipped", dir)
	}

	allowedDirs := []string{"pkg", "internal", "cmd", "src", "lib"}
	for _, dir := range allowedDirs {
		assert.False(t, shouldSkipDir(dir), "expected %s to not be skipped", dir)
	}
}
