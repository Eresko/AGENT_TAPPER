//go:build windows

package plugin_logs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"tapper-agent/services/config"
)

const (
	th32csSnapProcess       = 0x00000002
	processQueryLimitedInfo = 0x00001000
	tokenQuery              = 0x00000008
	tokenUser               = 1
	genericRead             = 0x80000000
	fileShareRead           = 0x00000001
	fileShareWrite          = 0x00000002
	openExisting            = 3
	fileAttributeNormal     = 0x00000080
	invalidHandleValue      = ^uintptr(0)
	maxPath                 = 260
	defaultTailLines        = 100
	readChunkSize           = 4096
)

type processEntry32 struct {
	Size            uint32
	CntUsage        uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	CntThreads      uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [maxPath]uint16
}

type tokenUserData struct {
	SID *byte
}

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	advapi32                 = syscall.NewLazyDLL("advapi32.dll")
	createToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	process32First           = kernel32.NewProc("Process32FirstW")
	process32Next            = kernel32.NewProc("Process32NextW")
	openProcess              = kernel32.NewProc("OpenProcess")
	closeHandle              = kernel32.NewProc("CloseHandle")
	openProcessToken         = advapi32.NewProc("OpenProcessToken")
	getTokenInformation      = advapi32.NewProc("GetTokenInformation")
	lookupAccountSID         = advapi32.NewProc("LookupAccountSidW")
	createFile               = kernel32.NewProc("CreateFileW")
	setFilePointerEx         = kernel32.NewProc("SetFilePointerEx")
	readFile                 = kernel32.NewProc("ReadFile")
)

func Discover(logsConfig config.PluginLogsConfig) Status {
	status := Status{ProcessName: logsConfig.ProcessName}
	if status.ProcessName == "" {
		status.ProcessName = "iikoFront.exe"
	}

	user, running, processErr := findProcessUser(status.ProcessName)
	status.User = user
	status.ProcessRunning = running
	if processErr != nil {
		status.Error = processErr.Error()
	}

	var selected string
	if user != "" {
		ownerDir := filepath.Join(`C:\Users`, user, `AppData\Roaming\iiko\CashServer\Logs`)
		selected = newestMatchingFile(ownerDir, logsConfig.FilePrefix)
	}
	if selected == "" {
		selected = newestMatchingFileAcrossProfiles(logsConfig, logsConfig.FilePrefix)
	}
	if selected == "" {
		if status.Error == "" {
			status.Error = "no matching plugin log found"
		}
		return status
	}

	status.LogPath = selected
	if info, err := os.Stat(selected); err == nil {
		status.LogModTime = info.ModTime()
		status.FoundLogToday = sameDate(status.LogModTime, time.Now())
	}
	lines, err := readTail(selected, defaultTailLines)
	if err != nil {
		status.Error = fmt.Sprintf("read log tail: %v", err)
		return status
	}
	status.TailLines = lines
	status.HasCriticalErrors = containsCriticalError(lines)
	return status
}

func findProcessUser(processName string) (string, bool, error) {
	snapshot, _, err := createToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snapshot == invalidHandleValue {
		return "", false, fmt.Errorf("CreateToolhelp32Snapshot: %w", err)
	}
	defer closeHandle.Call(snapshot)

	entry := processEntry32{Size: uint32(unsafe.Sizeof(processEntry32{}))}
	ret, _, firstErr := process32First.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	if ret == 0 {
		return "", false, fmt.Errorf("Process32FirstW: %w", firstErr)
	}
	for {
		name := syscall.UTF16ToString(entry.ExeFile[:])
		if strings.EqualFold(name, processName) {
			user, err := processOwner(entry.ProcessID)
			if err != nil {
				return "", true, err
			}
			return user, true, nil
		}
		ret, _, _ = process32Next.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
		if ret == 0 {
			break
		}
	}
	return "", false, nil
}

func processOwner(pid uint32) (string, error) {
	process, _, err := openProcess.Call(processQueryLimitedInfo, 0, uintptr(pid))
	if process == 0 {
		return "", fmt.Errorf("OpenProcess(%d): %w", pid, err)
	}
	defer closeHandle.Call(process)

	var token uintptr
	ret, _, err := openProcessToken.Call(process, tokenQuery, uintptr(unsafe.Pointer(&token)))
	if ret == 0 {
		return "", fmt.Errorf("OpenProcessToken(%d): %w", pid, err)
	}
	defer closeHandle.Call(token)

	var needed uint32
	getTokenInformation.Call(token, tokenUser, 0, 0, uintptr(unsafe.Pointer(&needed)))
	if needed == 0 {
		return "", fmt.Errorf("GetTokenInformation size for %d: %w", pid, syscall.GetLastError())
	}
	buffer := make([]byte, needed)
	ret, _, err = getTokenInformation.Call(token, tokenUser, uintptr(unsafe.Pointer(&buffer[0])), uintptr(needed), uintptr(unsafe.Pointer(&needed)))
	if ret == 0 {
		return "", fmt.Errorf("GetTokenInformation(%d): %w", pid, err)
	}
	user := (*tokenUserData)(unsafe.Pointer(&buffer[0]))
	return lookupAccount(user.SID)
}

func lookupAccount(sid *byte) (string, error) {
	nameSize, domainSize := uint32(256), uint32(256)
	name := make([]uint16, nameSize)
	domain := make([]uint16, domainSize)
	var sidType uint32
	ret, _, err := lookupAccountSID.Call(
		0,
		uintptr(unsafe.Pointer(sid)),
		uintptr(unsafe.Pointer(&name[0])),
		uintptr(unsafe.Pointer(&nameSize)),
		uintptr(unsafe.Pointer(&domain[0])),
		uintptr(unsafe.Pointer(&domainSize)),
		uintptr(unsafe.Pointer(&sidType)),
	)
	if ret == 0 {
		return "", fmt.Errorf("LookupAccountSidW: %w", err)
	}
	return syscall.UTF16ToString(name[:nameSize]), nil
}

func newestMatchingFile(directory, prefix string) string {
	if directory == "" || prefix == "" {
		return ""
	}
	matches, err := filepath.Glob(filepath.Join(directory, prefix+"*"))
	if err != nil {
		return ""
	}
	return newestFile(matches)
}

func newestMatchingFileAcrossProfiles(logsConfig config.PluginLogsConfig, prefix string) string {
	pattern := logsConfig.DirectoryPattern
	if pattern == "" {
		pattern = `C:\Users\*\AppData\Roaming\iiko\CashServer\Logs`
	}
	directories, err := filepath.Glob(pattern)
	if err != nil {
		return ""
	}
	var matches []string
	for _, directory := range directories {
		files, globErr := filepath.Glob(filepath.Join(directory, prefix+"*"))
		if globErr == nil {
			matches = append(matches, files...)
		}
	}
	return newestFile(matches)
}

func newestFile(paths []string) string {
	var selected string
	var selectedTime time.Time
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		if selected == "" || info.ModTime().After(selectedTime) {
			selected = path
			selectedTime = info.ModTime()
		}
	}
	return selected
}

func readTail(path string, wantedLines int) ([]string, error) {
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, _, callErr := createFile.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		genericRead,
		fileShareRead|fileShareWrite,
		0,
		openExisting,
		fileAttributeNormal,
		0,
	)
	if handle == invalidHandleValue || handle == 0 {
		return nil, fmt.Errorf("CreateFileW(%q): %w", path, callErr)
	}
	file := osFileFromHandle(handle, path)
	if file == nil {
		closeHandle.Call(handle)
		return nil, fmt.Errorf("wrap log handle %q", path)
	}
	defer file.Close()

	if _, err := file.Seek(0, 2); err != nil {
		return nil, fmt.Errorf("seek end: %w", err)
	}
	position, err := file.Seek(0, 1)
	if err != nil {
		return nil, fmt.Errorf("get file size: %w", err)
	}
	var data []byte
	for position > 0 && countLines(data) <= wantedLines {
		step := int64(readChunkSize)
		if position < step {
			step = position
		}
		position -= step
		if _, err := file.Seek(position, 0); err != nil {
			return nil, fmt.Errorf("seek tail: %w", err)
		}
		chunk := make([]byte, step)
		read, err := file.Read(chunk)
		if err != nil && read == 0 {
			return nil, fmt.Errorf("read tail: %w", err)
		}
		data = append(chunk[:read], data...)
	}
	return lastLines(string(data), wantedLines), nil
}

func osFileFromHandle(handle uintptr, name string) *os.File {
	return os.NewFile(handle, name)
}

func countLines(data []byte) int {
	count := 0
	for _, value := range data {
		if value == '\n' {
			count++
		}
	}
	return count
}

func lastLines(data string, wanted int) []string {
	data = strings.ReplaceAll(data, "\r\n", "\n")
	data = strings.TrimRight(data, "\n")
	if data == "" {
		return nil
	}
	lines := strings.Split(data, "\n")
	if len(lines) > wanted {
		lines = lines[len(lines)-wanted:]
	}
	return lines
}

func containsCriticalError(lines []string) bool {
	for _, line := range lines {
		upper := strings.ToUpper(line)
		if strings.Contains(upper, "EXCEPTION") || strings.Contains(upper, "FATAL") || strings.Contains(upper, "ERROR") {
			return true
		}
	}
	return false
}

func sameDate(left, right time.Time) bool {
	y1, m1, d1 := left.Date()
	y2, m2, d2 := right.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}
