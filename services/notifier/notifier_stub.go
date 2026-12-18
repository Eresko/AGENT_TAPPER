//go:build !windows

package notifier

import (
	"fmt"
	"sync"
	"time"
)

var (
	mu       sync.Mutex
	lastSent = make(map[string]time.Time)
)

func Notify(message string, cooldown time.Duration) error {
	mu.Lock()
	defer mu.Unlock()
	if last, ok := lastSent[message]; ok && time.Since(last) < cooldown {
		return nil
	}
	lastSent[message] = time.Now()
	return fmt.Errorf("Windows session notification is unavailable on this platform")
}
