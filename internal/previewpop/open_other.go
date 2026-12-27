//go:build !windows

package previewpop

import (
	"fmt"
	"os/exec"
)

// Open is the browser window. This build is not Windows, so there is nothing to open.
func Open(page string) (*exec.Cmd, error) {
	return nil, fmt.Errorf("preview window is only available on Windows")
}
