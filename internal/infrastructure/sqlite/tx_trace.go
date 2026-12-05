package sqlite

import (
	"fmt"
	"runtime"
	"strings"
	"time"
)

// traceTransaction records the INFO start of a transaction and returns the function that records
// its end, named by the function that opened it. A transaction that starts and never ends is a
// connection held for good. An end with rejected set is a rollback asked by the function's own
// error, which its caller reports at the level it deserves (a validation error is no storage
// failure), so it is an INFO "transaction rolled back"; any other error is an ERROR.
func (t *SQLTransactor) traceTransaction(caller string) func(err *error, rejected *bool) {
	started := time.Now()
	t.logger.Info("transaction started", "operation", "transaction", "caller", caller)
	return func(err *error, rejected *bool) {
		if recovered := recover(); recovered != nil {
			t.logger.Error("transaction panicked", "operation", "transaction", "caller", caller,
				"duration_ms", time.Since(started).Milliseconds(), "panic", fmt.Sprint(recovered))
			panic(recovered)
		}
		attrs := []any{"operation", "transaction", "caller", caller, "duration_ms", time.Since(started).Milliseconds()}
		if err != nil && *err != nil {
			if rejected != nil && *rejected {
				t.logger.Info("transaction rolled back", append(attrs, "error", *err)...)
				return
			}
			t.logger.Error("transaction failed", append(attrs, "error", *err)...)
			return
		}
		t.logger.Info("transaction finished", attrs...)
	}
}

// callerName returns the function that called WithinTx, such as "study.(*Service).SendMessage".
func callerName() string {
	const skip = 2 // callerName, WithinTx
	pc, _, _, ok := runtime.Caller(skip)
	if !ok {
		return "unknown"
	}
	name := runtime.FuncForPC(pc).Name()
	return name[strings.LastIndex(name, "/")+1:]
}
