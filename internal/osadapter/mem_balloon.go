package osadapter

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// HypervisorMemoryInfo breaks down guest application RAM vs hypervisor-reclaimed balloon RAM.
type HypervisorMemoryInfo struct {
	AppBytes         uint64
	BalloonBytes     uint64
	BalloonSrc       string
	BalloonEstimated bool
}

// DetectHypervisorMemory inspects Linux /sys/kernel/debug/vmmemctl, /proc/meminfo, and /proc/modules
// to separate real guest application memory from hypervisor ballooning (VMware, KVM, Hyper-V, Xen).
func DetectHypervisorMemory(totalUsed uint64) HypervisorMemoryInfo {
	if runtime.GOOS != "linux" {
		return HypervisorMemoryInfo{AppBytes: totalUsed}
	}
	vmmemBytes, _ := os.ReadFile("/sys/kernel/debug/vmmemctl")
	meminfoBytes, _ := os.ReadFile("/proc/meminfo")
	modulesBytes, _ := os.ReadFile("/proc/modules")
	return parseLinuxHypervisorMemory(string(vmmemBytes), string(meminfoBytes), string(modulesBytes), uint64(os.Getpagesize()), totalUsed)
}

func parseLinuxHypervisorMemory(vmmemctl, meminfo, modules string, pageSize, fallbackUsed uint64) HypervisorMemoryInfo {
	if pageSize == 0 {
		pageSize = 4096
	}
	var info HypervisorMemoryInfo

	// 1. Exact VMware ESXi/vSphere balloon count from /sys/kernel/debug/vmmemctl ("current : <pages>").
	// Track vmwareAuthoritative so an explicit "current : 0" is respected and NEVER overridden by heuristics!
	vmwareAuthoritative := false
	if vmmemctl != "" {
		sc := bufio.NewScanner(strings.NewReader(vmmemctl))
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "current") && strings.Contains(line, ":") {
				parts := strings.SplitN(line, ":", 2)
				if pages, err := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 64); err == nil {
					vmwareAuthoritative = true
					if pages > 0 {
						info.BalloonBytes = pages * pageSize
						info.BalloonSrc = "VMware Balloon"
					}
				}
				break
			}
		}
	}

	// 2. Parse /proc/meminfo for actual guest application pages, explicit kernel Balloon: counter, and HugePages
	vals := map[string]uint64{}
	var hugeTotalPages uint64
	var hugePageSize uint64 = 2048 * 1024
	if meminfo != "" {
		sc := bufio.NewScanner(strings.NewReader(meminfo))
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 2 {
				continue
			}
			key := strings.TrimSuffix(fields[0], ":")
			v, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil {
				continue
			}
			switch key {
			case "HugePages_Total":
				hugeTotalPages = v
			case "Hugepagesize":
				hugePageSize = v * 1024
			default:
				vals[key] = v * 1024
			}
		}
	}

	if anon := vals["AnonPages"]; anon > 0 {
		info.AppBytes = anon + vals["Shmem"]
	}

	// 2b. Prefer explicit kernel /proc/meminfo "Balloon:" field if exposed
	if !vmwareAuthoritative && info.BalloonBytes == 0 {
		if b, ok := vals["Balloon"]; ok {
			if b > 0 {
				info.BalloonBytes = b
				info.BalloonSrc = "Kernel Balloon"
			}
			vmwareAuthoritative = true
		}
	}

	// 3. Fallback heuristic ONLY when no authoritative source reported and a balloon module is loaded
	if !vmwareAuthoritative && info.BalloonBytes == 0 && vals["MemTotal"] > 0 {
		hugeBytes := vals["Hugetlb"]
		if hugeBytes == 0 {
			hugeBytes = hugeTotalPages * hugePageSize
		}
		accounted := vals["MemFree"] + vals["Buffers"] + vals["Cached"] + vals["Slab"] +
			vals["AnonPages"] + vals["KernelStack"] + vals["PageTables"] + vals["Percpu"] +
			vals["Unevictable"] + hugeBytes
		if vals["MemTotal"] > accounted {
			unaccounted := vals["MemTotal"] - accounted
			if unaccounted >= 256*1024*1024 && unaccounted*10 >= vals["MemTotal"] {
				if src := detectBalloonModuleName(modules); src != "" {
					info.BalloonBytes = unaccounted
					info.BalloonSrc = src + " (tahmini)"
					info.BalloonEstimated = true
				}
			}
		}
	}

	if info.AppBytes == 0 {
		if fallbackUsed > info.BalloonBytes {
			info.AppBytes = fallbackUsed - info.BalloonBytes
		} else {
			info.AppBytes = fallbackUsed
		}
	}
	return info
}

func detectBalloonModuleName(modules string) string {
	lower := strings.ToLower(modules)
	switch {
	case strings.Contains(lower, "vmw_balloon"):
		return "VMware Balloon"
	case strings.Contains(lower, "virtio_balloon"):
		return "KVM/Virtio Balloon"
	case strings.Contains(lower, "hv_balloon"):
		return "Hyper-V Balloon"
	case strings.Contains(lower, "xen_balloon"):
		return "Xen Balloon"
	default:
		return ""
	}
}
