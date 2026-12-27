//go:build windows

package previewpop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Open shows the page in an Edge app window, which is the popup over MPTube.
// The returned command is already started. The caller waits on it so a closed
// window ends the cut, and may kill it when a newer cut replaces this one.
func Open(page string) (*exec.Cmd, error) {
	edge := edgePath()
	if edge == "" {
		return nil, fmt.Errorf("Microsoft Edge was not found")
	}
	cmd := exec.Command(edge, "--app="+page, "--window-size=760,640")
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

func edgePath() string {
	roots := []string{
		os.Getenv("ProgramFiles"),
		os.Getenv("ProgramFiles(x86)"),
		os.Getenv("LocalAppData"),
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		candidate := filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe")
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	return ""
}
