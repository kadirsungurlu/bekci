//go:build windows

package metrics

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modKernel32Procs            = windows.NewLazySystemDLL("kernel32.dll")
	procK32GetProcessMemoryInfo = modKernel32Procs.NewProc("K32GetProcessMemoryInfo")
)

// processMemoryCounters PROCESS_MEMORY_COUNTERS (psapi.h).
type processMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

// filetimeTicks 100 ns birimli FILETIME süresini clockTick birimine çevirir
// (Linux /proc ile aynı ölçek; topProcList ortak).
func filetimeTicks(ft windows.Filetime) uint64 {
	return (uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)) / (1e7 / clockTick)
}

// procTicks Windows'ta tüm süreçlerin CPU süresini (çekirdek + kullanıcı) ve
// çalışma kümesini (RSS karşılığı) okur. Açılamayan süreçler (Idle, korumalı
// süreçler, yetki yok) atlanır. Start süreç oluşturma zamanıdır: PID yeniden
// kullanılırsa fark atlanır.
func (s *systemSource) procTicks() (map[int32]procTick, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	if err := windows.Process32First(snap, &e); err != nil {
		return nil, err
	}
	out := make(map[int32]procTick, 256)
	for {
		if e.ProcessID != 0 {
			if t, ok := winProcTick(e.ProcessID, windows.UTF16ToString(e.ExeFile[:])); ok {
				out[int32(e.ProcessID)] = t
			}
		}
		if err := windows.Process32Next(snap, &e); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				break
			}
			return out, nil
		}
	}
	return out, nil
}

func winProcTick(pid uint32, name string) (procTick, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return procTick{}, false
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return procTick{}, false
	}
	t := procTick{
		Name:  name,
		Ticks: filetimeTicks(kernel) + filetimeTicks(user),
		Start: uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime),
	}
	var mc processMemoryCounters
	mc.CB = uint32(unsafe.Sizeof(mc))
	if r, _, _ := procK32GetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&mc)), uintptr(mc.CB)); r != 0 {
		t.RSS = uint64(mc.WorkingSetSize)
	}
	return t, true
}
