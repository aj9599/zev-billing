package services

import (
	"log"
	"runtime/debug"
)

// logPanic is deferred at the top of background work (one collection cycle,
// one poll, one device tick). A bug in that piece of work is logged with its
// stack trace and the caller simply continues with the next cycle, instead of
// the panic ending the whole zev-billing process.
//
//	defer logPanic("Zaptec poll")
func logPanic(where string) {
	if r := recover(); r != nil {
		log.Printf("PANIC RECOVERED in %s: %v\n%s", where, r, debug.Stack())
	}
}
