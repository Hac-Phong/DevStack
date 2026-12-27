package stack

import (
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

var queryMemory = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
var tcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

func processStats(pid int) (float64, uint64) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
	if err != nil {
		return 0, 0
	}
	defer windows.CloseHandle(h)
	var a, b, k, u windows.Filetime
	if windows.GetProcessTimes(h, &a, &b, &k, &u) != nil {
		return 0, 0
	}
	var info struct {
		Size, Faults  uint32
		Peak, Working uintptr
		Other         [6]uintptr
	}
	info.Size = uint32(unsafe.Sizeof(info))
	queryMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&info)), uintptr(info.Size))
	ticks := func(f windows.Filetime) float64 {
		return float64(uint64(f.HighDateTime)<<32|uint64(f.LowDateTime)) / 1e7
	}
	return ticks(k) + ticks(u), uint64(info.Working)
}
func portOwner(port int) string {
	var size uint32
	tcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, 2, 3, 0)
	if size < 4 || size > 16<<20 {
		return ""
	}
	buf := make([]uint32, (size+3)/4)
	r, _, _ := tcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, 2, 3, 0)
	if r != 0 {
		return ""
	}
	for i := 1; i+5 < len(buf) && i <= int(buf[0])*6; i += 6 {
		v := buf[i+2]
		if int((v&255)<<8|(v>>8)&255) != port {
			continue
		}
		pid := buf[i+5]
		name := ""
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
			var b [1024]uint16
			n := uint32(len(b))
			if windows.QueryFullProcessImageName(h, 0, &b[0], &n) == nil {
				name = filepath.Base(windows.UTF16ToString(b[:]))
			}
			windows.CloseHandle(h)
		}
		return fmt.Sprintf("%s · PID %d", name, pid)
	}
	return ""
}
func Startup(home, mode string) (string, error) {
	exe := filepath.Join(home, "DevStack.exe")
	if _, err := os.Stat(exe); err != nil {
		return "", err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	want := "\"" + exe + "\""
	old, _, err := k.GetStringValue("DevStack")
	if err != nil && err != registry.ErrNotExist {
		return "", err
	}
	if old != "" && !strings.EqualFold(old, want) {
		return "", fmt.Errorf("Mục khởi động thuộc bản DevStack khác")
	}
	switch mode {
	case "on":
		return "on", k.SetStringValue("DevStack", want)
	case "off":
		if old != "" {
			return "off", k.DeleteValue("DevStack")
		}
	case "status":
		if old != "" {
			return "on", nil
		}
	default:
		return "", fmt.Errorf("on | off | status")
	}
	return "off", nil
}
