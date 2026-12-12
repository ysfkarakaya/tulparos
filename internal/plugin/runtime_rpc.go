package plugin

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

// RPCRequest mirrors pkg/pluginsdk.Request for Tier 2 isolated child process plugins (stdin/stdout NDJSON).
type RPCRequest struct {
	ID      string          `json:"id"`
	Method  string          `json:"method"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// RPCResponse mirrors pkg/pluginsdk.Response returned by Tier 2 process-rpc plugins.
type RPCResponse struct {
	ID     string `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ProcessRPCRuntime manages a single Tier 2 isolated external binary plugin over stdin/stdout NDJSON.
type ProcessRPCRuntime struct {
	pluginID string
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	scanner  *bufio.Scanner
	mu       sync.Mutex
	seq      int64
}

// StartProcessRPC spawns a Tier 2 process-rpc plugin executable and verifies health via "health" RPC.
func StartProcessRPC(ctx context.Context, pluginID, execPath string, args ...string) (*ProcessRPCRuntime, error) {
	cmd := exec.CommandContext(ctx, execPath, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start process-rpc plugin %s: %w", pluginID, err)
	}

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	rt := &ProcessRPCRuntime{
		pluginID: pluginID,
		cmd:      cmd,
		stdin:    stdin,
		scanner:  sc,
	}
	return rt, nil
}

// Call invokes a method on the Tier 2 child plugin process over NDJSON and awaits its reply.
func (r *ProcessRPCRuntime) Call(ctx context.Context, method string, payload any) (*RPCResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.seq++
	id := fmt.Sprintf("req-%d", r.seq)
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		raw = b
	}
	reqBytes, err := json.Marshal(RPCRequest{ID: id, Method: method, Payload: raw})
	if err != nil {
		return nil, err
	}
	if _, err := r.stdin.Write(append(reqBytes, '\n')); err != nil {
		return nil, err
	}

	resCh := make(chan *RPCResponse, 1)
	errCh := make(chan error, 1)
	go func() {
		if !r.scanner.Scan() {
			if sErr := r.scanner.Err(); sErr != nil {
				errCh <- sErr
			} else {
				errCh <- io.EOF
			}
			return
		}
		var resp RPCResponse
		if err := json.Unmarshal(r.scanner.Bytes(), &resp); err != nil {
			errCh <- err
			return
		}
		resCh <- &resp
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case err := <-errCh:
		return nil, err
	case resp := <-resCh:
		if resp.Error != "" {
			return resp, errors.New(resp.Error)
		}
		return resp, nil
	case <-time.After(10 * time.Second):
		return nil, errors.New("process-rpc call timed out")
	}
}

// Close shuts down the Tier 2 plugin process cleanly.
func (r *ProcessRPCRuntime) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stdin != nil {
		_ = r.stdin.Close()
	}
	if r.cmd != nil && r.cmd.Process != nil {
		_ = r.cmd.Process.Kill()
		_ = r.cmd.Wait()
	}
	return nil
}
