package lib

import (
	"strings"
	"testing"
)

func TestCoreFileNotEmpty(t *testing.T) {
	if CoreFile == "" {
		t.Fatal("CoreFile should not be empty")
	}
}

func TestCoreFileContainsFunctions(t *testing.T) {
	if !strings.Contains(CoreFile, "fun") {
		t.Error("CoreFile should contain function definitions")
	}
}

func TestCoreFileContainsDocComments(t *testing.T) {
	if !strings.Contains(CoreFile, "##") {
		t.Error("CoreFile should contain doc comments")
	}
}

// TestReadStdFileToString is the single source of truth for "every embedded
// std module is readable and non-empty": the file list must mirror the
// //go:embed std/* directive in lib.go.
func TestReadStdFileToString(t *testing.T) {
	tests := []string{
		"math.b",
		"http.b",
		"crypto.b",
		"db.b",
		"time.b",
		"net.b",
		"csv.b",
		"config.b",
		"color.b",
		"psutil.b",
		"search.b",
		"wasm.b",
		"gg.b",
		"gg-static.b",
		"ui.b",
		"ui-static.b",
		"ml.b",
		"num.b",
		"plot.b",
		"plot-static.b",
	}

	for _, fname := range tests {
		t.Run(fname, func(t *testing.T) {
			content := ReadStdFileToString(fname)
			if content == "" {
				t.Errorf("ReadStdFileToString(%q) returned empty string", fname)
			}
		})
	}
}

func TestReadStdFileToStringInvalidFile(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("ReadStdFileToString should panic on invalid file")
		}
	}()
	ReadStdFileToString("nonexistent.b")
}

func TestReadStdFileToStringWithSubdir(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("ReadStdFileToString should panic on file in subdirectory")
		}
	}()
	ReadStdFileToString("core/core.b")
}
