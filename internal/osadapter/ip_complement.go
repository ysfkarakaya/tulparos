package osadapter

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"sort"
	"strings"
)

type ipv4Range struct {
	start uint32
	end   uint32
}

// ComputeIPv4ComplementRanges returns comma-separated Windows netsh remoteip ranges
// covering all IPv4 addresses EXCEPT the given allowed IPv4 addresses / CIDRs.
// Returns "" if no valid IPv4 exclusions exist (caller should block all IPv4).
func ComputeIPv4ComplementRanges(allowedIPs []string) string {
	var excl []ipv4Range
	for _, raw := range allowedIPs {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			p, err := netip.ParsePrefix(s)
			if err != nil || !p.Addr().Is4() {
				continue
			}
			p = p.Masked()
			b := p.Addr().As4()
			start := binary.BigEndian.Uint32(b[:])
			bits := p.Bits()
			var mask uint32
			if bits == 0 {
				mask = 0
			} else {
				mask = ^uint32(0) << (32 - bits)
			}
			end := start | ^mask
			excl = append(excl, ipv4Range{start: start, end: end})
		} else {
			a, err := netip.ParseAddr(s)
			if err != nil || !a.Is4() {
				continue
			}
			b := a.As4()
			v := binary.BigEndian.Uint32(b[:])
			excl = append(excl, ipv4Range{start: v, end: v})
		}
	}
	if len(excl) == 0 {
		return ""
	}
	sort.Slice(excl, func(i, j int) bool {
		if excl[i].start == excl[j].start {
			return excl[i].end < excl[j].end
		}
		return excl[i].start < excl[j].start
	})
	// Merge overlapping/adjacent ranges
	merged := []ipv4Range{excl[0]}
	for _, r := range excl[1:] {
		last := &merged[len(merged)-1]
		if r.start <= last.end || (last.end < ^uint32(0) && r.start == last.end+1) {
			if r.end > last.end {
				last.end = r.end
			}
		} else {
			merged = append(merged, r)
		}
	}
	// Complement over [0, 0xFFFFFFFF]
	var comp []string
	var cur uint64 = 0
	const maxIPv4 uint64 = 0xFFFFFFFF
	for _, r := range merged {
		if uint64(r.start) > cur {
			comp = append(comp, formatIPv4Range(uint32(cur), uint32(uint64(r.start)-1)))
		}
		cur = uint64(r.end) + 1
	}
	if cur <= maxIPv4 {
		comp = append(comp, formatIPv4Range(uint32(cur), uint32(maxIPv4)))
	}
	return strings.Join(comp, ",")
}

func formatIPv4Range(start, end uint32) string {
	var sb, eb [4]byte
	binary.BigEndian.PutUint32(sb[:], start)
	binary.BigEndian.PutUint32(eb[:], end)
	sAddr := netip.AddrFrom4(sb).String()
	if start == end {
		return sAddr
	}
	eAddr := netip.AddrFrom4(eb).String()
	return fmt.Sprintf("%s-%s", sAddr, eAddr)
}
