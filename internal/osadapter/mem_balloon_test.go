package osadapter

import "testing"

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
Slab:             283264 kB
`
	info := parseLinuxHypervisorMemory(vmmem, meminfo, "vmw_balloon 28672 0\n", 4096, 6300000000)
	if info.BalloonSrc != "VMware Balloon" {
		t.Fatalf("expected VMware Balloon, got %q", info.BalloonSrc)
	}
	wantBalloon := uint64(1321415) * 4096
	if info.BalloonBytes != wantBalloon {
		t.Fatalf("expected balloon %d, got %d", wantBalloon, info.BalloonBytes)
	}
	wantApp := uint64(367456) * 1024
	if info.AppBytes != wantApp {
		t.Fatalf("expected app bytes %d, got %d", wantApp, info.AppBytes)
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
	if info.BalloonSrc != "KVM/Virtio Balloon" {
		t.Fatalf("expected KVM/Virtio Balloon, got %q", info.BalloonSrc)
	}
	if info.BalloonBytes < 4*1024*1024*1024 {
		t.Fatalf("expected >4GB inferred balloon, got %d", info.BalloonBytes)
	}
}
