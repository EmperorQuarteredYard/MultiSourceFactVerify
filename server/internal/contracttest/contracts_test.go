package contracttest

import (
	"path/filepath"
	"testing"
)

// TestRESTContracts 执行 rest/ 目录下的全部契约样本。
func TestRESTContracts(t *testing.T) {
	runContracts(t, filepath.Join("..", "..", "testdata", "contracts", "rest"))
}
