package touchid

import (
	"os"
	"path/filepath"
)

// Find looks for the helper inside the app. Without it, for example after a plain
// `go build`, Touch ID is simply not offered.
func Find() Helper {
	exe, err := os.Executable()
	if err != nil {
		return Helper{}
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return Helper{}
	}
	p := filepath.Join(filepath.Dir(exe), "..", "Helpers", "OpsLocker")
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return Helper{}
	}
	return Helper{Path: p}
}
