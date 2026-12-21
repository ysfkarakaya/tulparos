package main

import (
	"bufio"
	"slices"
	"strings"
	"testing"
)

func TestParsePortList(t *testing.T) {
	ports, err := parsePortList("80, 443, 80, 22")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(ports, []int{80, 443, 22}) {
		t.Fatalf("got %v, want [80 443 22]", ports)
	}
	if _, err := parsePortList("80,99999"); err == nil {
		t.Fatal("expected out-of-range port error")
	}
}

func TestInteractiveInstallWizardPublicChoice(t *testing.T) {
	input := strings.Join([]string{
		"3",       // web profile
		"9443",    // custom port
		"y",       // expose panel on 0.0.0.0 + firewall
		"y",       // allow stack firewall
		"22,3306", // extra ports
		"",
	}, "\n")

	profile := "core"
	host := "127.0.0.1"
	port := 8443
	expose := false
	noFW := false
	openPorts := ""

	runInteractiveInstallWizard(bufio.NewReader(strings.NewReader(input)), &profile, &host, &port, &expose, &noFW, &openPorts)

	if profile != "web" || host != "0.0.0.0" || port != 9443 || !expose || noFW || openPorts != "22,3306" {
		t.Fatalf("unexpected wizard output: profile=%s host=%s port=%d expose=%v noFW=%v openPorts=%q", profile, host, port, expose, noFW, openPorts)
	}
}
