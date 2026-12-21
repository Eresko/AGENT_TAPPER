//go:build windows

package notifier

import (
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	notificationCooldown = 30 * time.Minute
	wtsActive = 0
	mbOK      = 0x00000000
)

type wtsSessionInfo struct {
	SessionID      uint32
	WinStationName *uint16
	State          uint32
}

var (
	wtsapi         = syscall.NewLazyDLL("wtsapi32.dll")
	wtsEnumerate   = wtsapi.NewProc("WTSEnumerateSessionsW")
	wtsFreeMemory  = wtsapi.NewProc("WTSFreeMemory")
	wtsSendMessage = wtsapi.NewProc("WTSSendMessageW")
	mu             sync.Mutex
	lastSent       = make(map[string]time.Time)
)

func Notify(message string, cooldown time.Duration) error {
	if message == "" {
		return nil
	}
	if cooldown < notificationCooldown {
		cooldown = notificationCooldown
	}
	mu.Lock()
	if last, ok := lastSent[message]; ok && time.Since(last) < cooldown {
		mu.Unlock()
		return nil
	}
	lastSent[message] = time.Now()
	mu.Unlock()

	go func() {
		if err := sendToActiveSession(message); err != nil {
			mu.Lock()
			delete(lastSent, message)
			mu.Unlock()
		}
	}()
	return nil
}

func sendToActiveSession(message string) error {
	var info *wtsSessionInfo
	var count uint32
	ret, _, err := wtsEnumerate.Call(0, 0, 1, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&count)))
	if ret == 0 {
		return fmt.Errorf("WTSEnumerateSessionsW: %w", err)
	}
	defer wtsFreeMemory.Call(uintptr(unsafe.Pointer(info)))
	for i := uint32(0); i < count; i++ {
		current := (*wtsSessionInfo)(unsafe.Add(unsafe.Pointer(info), uintptr(i)*unsafe.Sizeof(*info)))
		if current.State != wtsActive {
			continue
		}
		title, _ := syscall.UTF16PtrFromString("HostPulse Tapper")
		body, _ := syscall.UTF16PtrFromString(message)
		var response uint32
		ret, _, err = wtsSendMessage.Call(
			0,
			uintptr(current.SessionID),
			uintptr(unsafe.Pointer(title)),
			uintptr((len("HostPulse Tapper")+1)*2),
			uintptr(unsafe.Pointer(body)),
			uintptr((len(message)+1)*2),
			mbOK,
			0,
			uintptr(unsafe.Pointer(&response)),
		)
		if ret == 0 {
			return fmt.Errorf("WTSSendMessageW: %w", err)
		}
		return nil
	}
	return fmt.Errorf("no active terminal session found")
}
