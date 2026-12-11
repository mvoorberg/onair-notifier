package main

import (
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/mvoorberg/onair-notifier/internal/api"
)

// The pairing code has to stay in view while it's checked against the sign,
// and a tray menu closes as soon as Connect… is clicked. So the code gets its
// own small window, which closes by itself once the sign accepts it.

const pairTitle = "Connect to OnAir"

// pairDialogOpen stops a second code window stacking on the first.
var pairDialogOpen atomic.Bool

// showPairCode shows p's code until done closes, which takes the window away,
// or the person answers it: Hide just closes the window, Cancel calls stop.
// It blocks, so call it on its own goroutine.
func showPairCode(p api.Pairing, done <-chan struct{}, stop func()) {
	if !pairDialogOpen.CompareAndSwap(false, true) {
		return
	}
	defer pairDialogOpen.Store(false)
	cancelled, err := pairDialog(pairTitle, pairText(p.Code), time.Duration(p.ExpiresIn)*time.Second, done)
	select {
	case <-done:
		return // closed for us, whatever it reported
	default:
	}
	if err != nil {
		log.Printf("pairing window: %v", err)
		return
	}
	if cancelled {
		stop()
	}
}

func pairText(code string) string {
	return fmt.Sprintf("Check that your OnAir sign shows this code, then confirm it there:\n\n"+
		"%s\n\n"+
		"This window closes by itself once the sign accepts it.", code)
}
