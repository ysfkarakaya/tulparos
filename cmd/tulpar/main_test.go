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

func TestInteractiveInstallWizardOneClickFastMode(t *testing.T) {
	input := "1\n"

	rootDir := ""
	profile := "core"
	host := "127.0.0.1"
	port := 8443
	expose := false
	enableTLS := false
	noFW := false
	openPorts := ""

	runInteractiveInstallWizard(bufio.NewReader(strings.NewReader(input)), &rootDir, "/opt/tulparos", &profile, &host, &port, &expose, &enableTLS, &noFW, &openPorts)

	if rootDir != "" || profile != "core" || host != "127.0.0.1" || port != 8443 || expose || enableTLS || noFW || openPorts != "" {
		t.Fatalf("fast mode mutated defaults unexpectedly: root=%q profile=%s host=%s port=%d expose=%v tls=%v", rootDir, profile, host, port, expose, enableTLS)
	}
}

func TestInteractiveInstallWizardCustomPublicAndTLS(t *testing.T) {
	input := strings.Join([]string{
		"2",              // customizable wizard
		"/srv/tulparos",  // custom root dir
		"3",              // web profile
		"9443",           // custom port
		"y",              // expose panel on 0.0.0.0 + firewall
		"y",              // enable HTTPS/TLS (--tls)
		"y",              // allow stack firewall
		"22,3306",        // extra ports
		"",
	}, "\n")

	rootDir := ""
	profile := "core"
	host := "127.0.0.1"
	port := 8443
	expose := false
	enableTLS := false
	noFW := false
	openPorts := ""

	runInteractiveInstallWizard(bufio.NewReader(strings.NewReader(input)), &rootDir, "/opt/tulparos", &profile, &host, &port, &expose, &enableTLS, &noFW, &openPorts)

	if rootDir != "/srv/tulparos" || profile != "web" || host != "0.0.0.0" || port != 9443 || !expose || !enableTLS || noFW || openPorts != "22,3306" {
		t.Fatalf("unexpected wizard output: root=%q profile=%s host=%s port=%d expose=%v tls=%v noFW=%v openPorts=%q", rootDir, profile, host, port, expose, enableTLS, noFW, openPorts)
	}
}
