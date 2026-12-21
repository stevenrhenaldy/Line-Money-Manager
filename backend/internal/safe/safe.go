// Package safe contains helpers that keep background goroutines from crashing the process.
package safe

import (
	"fmt"
	"log/slog"
	"runtime/debug"
)

// Recover stops a panic from escaping the calling goroutine and logs it with a stack trace.
// Use it as `defer safe.Recover("component")`: recover must be called by the deferred
// function itself, so this function must not be wrapped in another closure.
// Gin's recovery middleware only covers request goroutines, so background work needs this.
func Recover(component string) {
	if v := recover(); v != nil {
		slog.Error("panic recovered",
			"component", component,
			"panic", fmt.Sprint(v),
			"stack", string(debug.Stack()),
		)
	}
}
