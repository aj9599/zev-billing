package services

import (
	"fmt"
	"log"
	"os"
)

// debugLogging turns on very chatty per-message / per-poll logs. They are off
// by default because they ran every few seconds and wore the Pi's SD card.
// Enable with ZEV_DEBUG=1 in the service environment when troubleshooting.
var debugLogging = os.Getenv("ZEV_DEBUG") == "1"

// debugf logs like log.Printf, but only when ZEV_DEBUG=1.
func debugf(format string, args ...interface{}) {
	if debugLogging {
		_ = log.Output(2, fmt.Sprintf(format, args...))
	}
}
