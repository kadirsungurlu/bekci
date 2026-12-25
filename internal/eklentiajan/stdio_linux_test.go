package eklentiajan

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Soket çifti systemd olmadan: büyük gövde, ayrı stdout/stderr, çıktıyı açık
// tutan çocuk süre sınırında bırakılır.
func TestSocketStdio(t *testing.T) {
	run := func(script, body string, d time.Duration) (string, string, time.Duration) {
		t.Helper()
		out, errb := &headBuf{limit: 4 << 20}, &headBuf{limit: maxStderr}
		cmd := exec.Command("/bin/sh", "-c", script)
		started, drain, err := socketStdio(cmd, []byte(body), out, errb)
		if err != nil {
			t.Fatal(err)
		}
		err = cmd.Start()
		started()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
		at := time.Now()
		drain(d)
		return string(out.b), string(errb.b), time.Since(at)
	}
	big := strings.Repeat("x", 1<<20)
	if got, e, _ := run("cat; echo hata >&2", big, 5*time.Second); got != big || e != "hata\n" {
		t.Fatalf("%d bayt, stderr %q", len(got), e)
	}
	if got, _, _ := run("exit 0", big, 5*time.Second); got != "" { // gövde okunmadı
		t.Fatalf("%q", got)
	}
	got, _, took := run("sleep 3 & echo bitti", "", 300*time.Millisecond)
	if got != "bitti\n" || took > 2*time.Second {
		t.Fatalf("%q %s", got, took)
	}
}

// runWait soket yolu: çıkış kodu ve ayrı akışlar boru yoluyla aynı.
func TestRunWaitSocket(t *testing.T) {
	for _, sock := range []bool{false, true} {
		cmd := exec.Command("/bin/sh", "-c", "read x; echo \"[$x]\"; echo uyari >&2; exit 3")
		o := runWait(t.Context(), cmd, Spec{Body: []byte("girdi\n"), Timeout: 10 * time.Second}, sock, nil)
		if o.Err != nil || o.ExitCode != 3 || string(o.Stdout) != "[girdi]\n" || string(o.Stderr) != "uyari\n" {
			t.Fatalf("sock=%v: %+v", sock, o)
		}
	}
}
