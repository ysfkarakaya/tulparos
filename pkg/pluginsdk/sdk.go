// Package pluginsdk provides the public Apache-2.0 SDK for writing external TulparOS plugins
// (Tier 2 isolated process-rpc plugins in Go, or reference schemas for Python/Node/Rust/C#).
package pluginsdk

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
)

// RPCRequest is sent by TulparOS Core to a Tier 2 plugin over stdin (NDJSON).
type RPCRequest struct {
	ID      string         `json:"id"`
	Method  string         `json:"method"` // ping | action | filter | lifecycle
	Name    string         `json:"name,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
	Value   any            `json:"value,omitempty"`
}

// RPCResponse is returned by a Tier 2 plugin over stdout (NDJSON).
type RPCResponse struct {
	ID    string `json:"id"`
	OK    bool   `json:"ok"`
	Value any    `json:"value,omitempty"`
	Error string `json:"error,omitempty"`
}

// Handler handles incoming RPC requests inside an external plugin process.
type Handler func(req RPCRequest) RPCResponse

// ServeStdio starts the NDJSON RPC loop on stdin/stdout for an isolated Tier 2 plugin.
func ServeStdio(h Handler) error {
	return ServeStreams(os.Stdin, os.Stdout, h)
}

// ServeStreams runs the NDJSON RPC loop on arbitrary streams (ideal for unit testing).
func ServeStreams(r io.Reader, w io.Writer, h Handler) error {
	scanner := bufio.NewScanner(r)
	enc := json.NewEncoder(w)
	for scanner.Scan() {
		var req RPCRequest
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			_ = enc.Encode(RPCResponse{OK: false, Error: err.Error()})
			continue
		}
		if req.Method == "ping" {
			_ = enc.Encode(RPCResponse{ID: req.ID, OK: true, Value: "pong"})
			continue
		}
		resp := h(req)
		resp.ID = req.ID
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}
