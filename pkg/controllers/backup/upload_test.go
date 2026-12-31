package backup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateTarAndGzipClosesFile(t *testing.T) {
	const fdDir = "/proc/self/fd"
	if _, err := os.Stat(fdDir); err != nil {
		t.Skipf("%s is not available: %v", fdDir, err)
	}

	backupPath, targetPath := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(backupPath, "resource.json"), []byte("{}"), 0o600))
	require.NoError(t, CreateTarAndGzip(backupPath, targetPath, "backup.tar.gz", "test"))

	fds, err := os.ReadDir(fdDir)
	require.NoError(t, err)

	for _, fd := range fds {
		// A file descriptor can be closed after ReadDir, for example the one of ReadDir.
		openFile, _ := os.Readlink(filepath.Join(fdDir, fd.Name()))
		assert.NotEqual(t, filepath.Join(targetPath, "backup.tar.gz"), openFile, "Expected the backup file to be closed")
	}
}
