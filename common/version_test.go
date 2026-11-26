package common

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoadVersionFromFile(t *testing.T) {
	t.Run("reads the first non-empty line and strips BOM and whitespace", func(t *testing.T) {
		dir := t.TempDir()
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "VERSION"), []byte("\ufeff\r\n  v1.2.3  \r\nv9.9.9\r\n"), 0o644))
		t.Chdir(dir)

		assert.Equal(t, "v1.2.3", loadVersionFromFile())
	})

	t.Run("returns empty when no readable VERSION file exists", func(t *testing.T) {
		t.Chdir(t.TempDir())

		assert.Empty(t, loadVersionFromFile())
	})
}
