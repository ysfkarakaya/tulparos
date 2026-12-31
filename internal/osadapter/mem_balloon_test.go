package osadapter

import (
	"strings"
	"testing"
)

func TestParseLinuxHypervisorMemoryVMware(t *testing.T) {
	vmmem := `
balloon capabilities  : 0x3e
target                : 1321415
current               : 1321415
`
	meminfo := `
MemTotal:        8131788 kB
MemFree:          501088 kB
Buffers:           39976 kB
Cached:          1491052 kB
AnonPages:        367456 kB
Shmem:               572 kB
Slab:             283264 kB
`
	info := parseLinuxHypervisorMemory(vmmem, meminfo, "vmw_balloon 28672 0\n", 4096, 6300000000)
	if info.BalloonSrc != "VMware Balloon" || info.BalloonEstimated {
		t.Fatalf("expected authoritative VMware Balloon, got %+v", info)
	}
	wantBalloon := uint64(1321415) * 4096
	if info.BalloonBytes != wantBalloon {
		t.Fatalf("expected balloon %d, got %d", wantBalloon, info.BalloonBytes)
	}
	wantApp := uint64(367456+572) * 1024
	if info.AppBytes != wantApp {
		t.Fatalf("expected app bytes %d, got %d", wantApp, info.AppBytes)
	}
}

func TestParseLinuxHypervisorMemoryAuthoritativeZeroNotOverridden(t *testing.T) {
	vmmem := "target : 0\ncurrent : 0\n"
	meminfo := `
MemTotal:        8131788 kB
MemFree:          501088 kB
Buffers:           39976 kB
Cached:          1491052 kB
AnonPages:        367456 kB
Slab:             283264 kB
`
	info := parseLinuxHypervisorMemory(vmmem, meminfo, "vmw_balloon 28672 0\n", 4096, 6300000000)
	if info.BalloonBytes != 0 {
		t.Fatalf("expected explicit VMware current=0 to stay 0, got %+v", info)
	}
}

func TestParseLinuxHypervisorMemoryHugePagesNotMisclassified(t *testing.T) {
	meminfo := `
MemTotal:        8388608 kB
MemFree:         2097152 kB
Buffers:           39976 kB
Cached:          1048576 kB
AnonPages:        367456 kB
Slab:             283264 kB
HugePages_Total:    2048
Hugepagesize:       2048 kB
`
	info := parseLinuxHypervisorMemory("", meminfo, "virtio_balloon 24576 0\n", 4096, 6300000000)
	if info.BalloonBytes != 0 {
		t.Fatalf("expected 4GB HugePages NOT to be misclassified as balloon, got %+v", info)
	}
}

func TestParseLinuxHypervisorMemoryVirtioFallback(t *testing.T) {
	meminfo := `
MemTotal:        8131788 kB
MemFree:          501088 kB
Buffers:           39976 kB
Cached:          1491052 kB
AnonPages:        367456 kB
Slab:             283264 kB
KernelStack:        4308 kB
PageTables:         5060 kB
Percpu:             3008 kB
`
	info := parseLinuxHypervisorMemory("", meminfo, "virtio_balloon 24576 0\n", 4096, 6300000000)
	if !strings.HasPrefix(info.BalloonSrc, "KVM/Virtio Balloon") || !info.BalloonEstimated {
		t.Fatalf("expected estimated KVM/Virtio Balloon, got %+v", info)
	}
	if info.BalloonBytes < 4*1024*1024*1024 {
		t.Fatalf("expected >4GB inferred balloon, got %d", info.BalloonBytes)
	}
}

func TestComputeIPv4ComplementRanges(t *testing.T) {
	got := ComputeIPv4ComplementRanges([]string{"95.70.151.19"})
	want := "0.0.0.0-95.70.151.18,95.70.151.20-255.255.255.255"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	got2 := ComputeIPv4ComplementRanges([]string{"10.0.0.0/24", "95.70.151.19"})
	want2 := "0.0.0.0-9.255.255.255,10.0.1.0-95.70.151.18,95.70.151.20-255.255.255.255"
	if got2 != want2 {
		t.Fatalf("expected %q, got %q", want2, got2)
	}
}
