package eklentiajan

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const selinuxEnforce = "/sys/fs/selinux/enforce"

// selinuxEnforcing her yürütmede okunur: kip çalışırken değişebilir.
func selinuxEnforcing() bool {
	b, err := os.ReadFile(selinuxEnforce)
	return err == nil && strings.TrimSpace(string(b)) == "1"
}

// socketStdio systemd-run'ın girdi ve çıktılarını boru yerine soket çiftiyle verir.
//
// systemd-run --pipe bu dosyaları D-Bus iletisiyle PID 1'e taşır. SELinux
// Enforcing iken hedefli politika (EL10) ajanın alanındaki (unconfined_service_t)
// boruyu ne dbus-broker'a ne PID 1'e okutur: aracı bağlantıyı keser, birim hiç
// başlamaz ("Failed to start transient service unit: Connection reset by peer").
// Aynı politika unix soketine izin verir. Pro betik ajanındaki çözümle aynı
// (bekci-pro betikajan/stdio_linux.go); burada stdout ve stderr ayrı kalır.
//
// Bedeli: soket yeniden açılamaz, eklentide `> /dev/stderr` ENXIO verir (`>&2`
// çalışır). Bu yüzden yalnız Enforcing iken kullanılır.
//
// started, Start'tan hemen sonra (hata olsa da) çağrılır; drain, Wait'ten sonra
// çıktıların kalanını en çok d kadar bekler.
func socketStdio(cmd *exec.Cmd, body []byte, stdout, stderr io.Writer) (started func(), drain func(d time.Duration), err error) {
	var ours, theirs [3]*os.File
	closeAll := func() {
		for i := range ours {
			if ours[i] != nil {
				ours[i].Close()
				theirs[i].Close()
			}
		}
	}
	for i := range ours {
		if ours[i], theirs[i], err = socketPair(); err != nil {
			closeAll()
			return nil, nil, err
		}
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = theirs[0], theirs[1], theirs[2]
	var outDone, errDone = make(chan struct{}), make(chan struct{})
	started = func() {
		for _, f := range theirs {
			f.Close()
		}
		go func() {
			io.Copy(ours[0], bytes.NewReader(body))
			ours[0].Close()
		}()
		go func() {
			defer close(outDone)
			io.Copy(stdout, ours[1])
		}()
		go func() {
			defer close(errDone)
			io.Copy(stderr, ours[2])
		}()
	}
	drain = func(d time.Duration) {
		at := time.Now().Add(d)
		ours[1].SetReadDeadline(at)
		ours[2].SetReadDeadline(at)
		<-outDone
		<-errDone
		ours[1].Close()
		ours[2].Close()
		ours[0].Close()
	}
	return started, drain, nil
}

// socketPair bizim uç engellemesiz (süre sınırı çalışsın), karşı uç olağan.
func socketPair() (ours, theirs *os.File, err error) {
	fd, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, os.NewSyscallError("socketpair", err)
	}
	if err := syscall.SetNonblock(fd[0], true); err != nil {
		syscall.Close(fd[0])
		syscall.Close(fd[1])
		return nil, nil, os.NewSyscallError("setnonblock", err)
	}
	return os.NewFile(uintptr(fd[0]), "eklenti-ajan"), os.NewFile(uintptr(fd[1]), "eklenti-birim"), nil
}
