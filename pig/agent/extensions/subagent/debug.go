package subagent

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// debugLog is an opt-in trace of the dialog, for diagnosing a window that does
// not respond. Set PIG_SUBAGENT_DEBUG=1 and inspect
// <tmp>/pig-subagent-debug.log.
var debugLog struct {
	mu   sync.Mutex
	file *os.File
}

func debugf(format string, args ...any) {
	if os.Getenv("PIG_SUBAGENT_DEBUG") == "" {
		return
	}
	debugLog.mu.Lock()
	defer debugLog.mu.Unlock()
	if debugLog.file == nil {
		path := filepath.Join(os.TempDir(), "pig-subagent-debug.log")
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return
		}
		debugLog.file = file
	}
	fmt.Fprintf(debugLog.file, "%s %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
}
