package metrics

import (
	"context"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var _ failedUnitsSource = (*systemSource)(nil)

// failedUnits Windows'ta başlangıç türü otomatik olduğu hâlde durmuş
// hizmetleri döndürür (ÜRÜN-125); Linux'taki başarısız systemd birimleriyle
// aynı alana yazılır, failed_units kuralı ortak çalışır. Tetiklemeli
// (trigger-start) hizmetler ve kendiliğinden duran bilinen hizmetler atlanır
// (winStoppedAuto). Gecikmeli otomatik başlatma da otomatik sayılır.
func (s *systemSource) failedUnits(context.Context) ([]string, error) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_ENUMERATE_SERVICE|windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, err
	}
	defer windows.CloseServiceHandle(m)

	var buf []byte
	var need, count, resume uint32
	for n := uint32(64 * 1024); ; {
		buf = make([]byte, n)
		err = windows.EnumServicesStatusEx(m, windows.SC_ENUM_PROCESS_INFO, windows.SERVICE_WIN32,
			windows.SERVICE_INACTIVE, &buf[0], n, &need, &count, &resume, nil)
		if err == nil {
			break
		}
		if err != syscall.ERROR_MORE_DATA || need <= n || n > 4<<20 {
			return nil, err
		}
		n, resume = need+1024, 0
	}
	var list []winSvc
	if count > 0 {
		ents := unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buf[0])), count)
		for _, e := range ents {
			if e.ServiceStatusProcess.CurrentState != windows.SERVICE_STOPPED {
				continue
			}
			name := windows.UTF16PtrToString(e.ServiceName)
			start, trig, ok := winSvcStart(m, e.ServiceName)
			if !ok {
				continue
			}
			list = append(list, winSvc{Name: name, Stopped: true, Auto: start == windows.SERVICE_AUTO_START, Trigger: trig})
		}
	}
	return winStoppedAuto(list), nil
}

// winSvcStart hizmetin başlangıç türü ve tetikleyicisi olup olmadığı.
func winSvcStart(m windows.Handle, name *uint16) (start uint32, trigger, ok bool) {
	h, err := windows.OpenService(m, name, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return 0, false, false
	}
	defer windows.CloseServiceHandle(h)
	var need uint32
	b := make([]byte, 1024)
	for {
		err = windows.QueryServiceConfig(h, (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&b[0])), uint32(len(b)), &need)
		if err == nil {
			break
		}
		if err != syscall.ERROR_INSUFFICIENT_BUFFER || need <= uint32(len(b)) || need > 1<<20 {
			return 0, false, false
		}
		b = make([]byte, need)
	}
	start = (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&b[0])).StartType
	if start != windows.SERVICE_AUTO_START {
		return start, false, true
	}
	// SERVICE_TRIGGER_INFO ilk alanı tetikleyici sayısı (DWORD).
	t := make([]byte, 256)
	for {
		err = windows.QueryServiceConfig2(h, windows.SERVICE_CONFIG_TRIGGER_INFO, &t[0], uint32(len(t)), &need)
		if err == nil {
			break
		}
		if err != syscall.ERROR_INSUFFICIENT_BUFFER || need <= uint32(len(t)) || need > 1<<20 {
			return start, false, true // okunamadı: tetikleyicisiz say
		}
		t = make([]byte, need)
	}
	return start, *(*uint32)(unsafe.Pointer(&t[0])) > 0, true
}
