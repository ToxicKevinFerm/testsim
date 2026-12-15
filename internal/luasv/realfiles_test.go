package luasv

import (
	"os"
	"path/filepath"
	"testing"
)

// Reads every SavedVariables file of a local Forever install, when there is one.
func TestRealSavedVariables(t *testing.T) {
	dir := os.Getenv("WOWSIMS_SV_DIR")
	if dir == "" {
		t.Skip("WOWSIMS_SV_DIR not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.lua"))
	for _, f := range files {
		src, _ := os.ReadFile(f)
		if _, err := Parse(src); err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
		}
	}
	t.Logf("%d files", len(files))
}
