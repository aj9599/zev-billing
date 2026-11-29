package loxone

import (
	"fmt"
	"log"
	"os"
	"runtime/debug"
)

// logPanic keeps one bad Loxone message from ending the whole process: the
// panic is logged with its stack trace and the read loop carries on.
func logPanic(where string) {
	if r := recover(); r != nil {
		log.Printf("PANIC RECOVERED in %s: %v\n%s", where, r, debug.Stack())
	}
}

// debugLogging enables the very detailed per-message Loxone logs (every
// output value, UUID match, buffered reading). Off by default to spare the
// Pi's SD card; set ZEV_DEBUG=1 in the service environment to turn on.
var debugLogging = os.Getenv("ZEV_DEBUG") == "1"

// debugf logs like log.Printf, but only when ZEV_DEBUG=1.
func debugf(format string, args ...interface{}) {
	if debugLogging {
		_ = log.Output(2, fmt.Sprintf(format, args...))
	}
}
