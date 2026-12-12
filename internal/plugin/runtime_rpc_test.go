package plugin

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// TestHelperRPCProcess acts as a real child process speaking NDJSON when invoked by TestProcessRPCRuntime.
func TestHelperRPCProcess(t *testing.T) {
	if os.Getenv("TULPAR_RPC_HELPER") != "1" {
		return
	}
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var req RPCRequest
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			continue
		}
		resp := RPCResponse{ID: req.ID, Result: map[string]any{"echo": req.Method, "ok": true}}
		b, _ := json.Marshal(resp)
		_, _ = fmt.Fprintln(os.Stdout, string(b))
	}
	os.Exit(0)
}

func TestProcessRPCRuntime(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TULPAR_RPC_HELPER", "1")
	rt, err := StartProcessRPC(context.Background(), "demo-rpc", exe, "-test.run=TestHelperRPCProcess")
	if err != nil {
		t.Fatalf("start rpc: %v", err)
	}
	defer func() { _ = rt.Close() }()

	resp, err := rt.Call(context.Background(), "health", map[string]string{"ping": "pong"})
	if err != nil {
		t.Fatalf("rpc call failed: %v", err)
	}
	m, ok := resp.Result.(map[string]any)
	if !ok || m["echo"] != "health" {
		t.Fatalf("unexpected rpc result: %+v", resp.Result)
	}
}
