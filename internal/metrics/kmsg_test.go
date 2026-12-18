package metrics

import (
	"testing"
	"time"
)

func TestParseKernelLine(t *testing.T) {
	cases := []struct{ rec, kind, subject string }{
		{"3,1234,5678,-;blk_update_request: I/O error, dev sda, sector 123 op 0x0:(READ) flags 0x0", HostEventIOError, "sda"},
		{"3,1,2,-;I/O error, dev nvme0n1, sector 2048 op 0x1:(WRITE) flags 0x800 phys_seg 1 prio class 2\n SUBSYSTEM=block", HostEventIOError, "nvme0n1"},
		{"3,1,2,-;Buffer I/O error on dev sda1, logical block 0, async page read", HostEventIOError, "sda1"},
		{"3,1,2,-;critical medium error, dev sdb, sector 9 op 0x0:(READ)", HostEventIOError, "sdb"},
		{"2,1,2,-;EXT4-fs error (device sda1): ext4_find_entry:1455: inode #2: comm ls: reading directory lblock 0", HostEventFSError, "sda1"},
		{"1,1,2,-;XFS (dm-0): Metadata corruption detected at xfs_dinode_verify+0x1a/0x60, inode 0x83", HostEventFSError, "dm-0"},
		{`3,1,2,-;XFS (sdb1): metadata I/O error in "xfs_trans_read_buf_map" at daddr 0x2 len 1 error 5`, HostEventFSError, "sdb1"},
		{"3,1,2,-;BTRFS error (device sdc1): bdev /dev/sdc1 errs: wr 1, rd 0, flush 0", HostEventFSError, "sdc1"},
		{"3,1,2,-;BTRFS error (device sdc1: state EA): Transaction aborted (error -5)", HostEventFSError, "sdc1"},
		{"3,1,2,-;INFO: task kworker/u8:2:123 blocked for more than 120 seconds.", HostEventHungTask, "kworker/u8:2"},
		{"3,1,2,-;INFO: task postgres:4567 blocked for more than 241 seconds.", HostEventHungTask, "postgres"},
		{"2,1,2,-;mce: [Hardware Error]: Machine check events logged", HostEventMCE, ""},
		{"6,1,2,-;nginx[4321]: segfault at 0 ip 000055d sp 00007ffd error 4 in nginx[55d+1000]", HostEventSegfault, "nginx"},
	}
	for _, c := range cases {
		h, ok := parseKernelLine(c.rec)
		if !ok || h.kind != c.kind || h.subject != c.subject {
			t.Errorf("%q: %+v %v", c.rec, h, ok)
		}
		if ok && (h.text == "" || len(h.text) > 0 && h.text[len(h.text)-1] == '\n') {
			t.Errorf("metin: %q", h.text)
		}
	}
	for _, rec := range []string{
		"6,1,2,-;usb 1-1: new high-speed USB device number 2",
		"3,1,2,-;Out of memory: Killed process 1234 (java)",
		"6,1,2,-;EXT4-fs (sda1): mounted filesystem with ordered data mode",
		"6,1,2,-;audit: type=1400 segfault",
	} {
		if h, ok := parseKernelLine(rec); ok {
			t.Errorf("eşleşmemeli %q: %+v", rec, h)
		}
	}
}

func TestKernelEvents(t *testing.T) {
	now := time.Unix(1000, 0)
	hits := []kernelHit{
		{HostEventIOError, "sda", "a"}, {HostEventIOError, "sda", "b"}, {HostEventIOError, "sdb", "c"}, {HostEventSegfault, "sda", "d"},
	}
	got := kernelEvents(hits, now)
	if len(got) != 3 || got[0].Count != 2 || got[0].Text != "a" || got[1].Subject != "sdb" || got[2].Kind != HostEventSegfault {
		t.Fatalf("%+v", got)
	}
}
