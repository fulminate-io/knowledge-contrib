// SPDX-License-Identifier: Apache-2.0

package cdpattach

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"

	"github.com/gobwas/ws"
)

// harness_proxy_test.go — a recording proxy for the DevTools connection.

// recordingProxy forwards one TCP port to another and keeps every byte the
// client sent.
type recordingProxy struct {
	ln   net.Listener
	mu   sync.Mutex
	sent bytes.Buffer
	wg   sync.WaitGroup
}

func newRecordingProxy(t *testing.T, to int) *recordingProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &recordingProxy{ln: ln}
	p.wg.Go(func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", to))
			if err != nil {
				_ = client.Close()
				continue
			}
			p.wg.Go(func() {
				_, _ = io.Copy(io.MultiWriter(server, p), client)
				_ = server.Close()
			})
			p.wg.Go(func() {
				_, _ = io.Copy(client, server)
				_ = client.Close()
			})
		}
	})
	t.Cleanup(func() { _ = ln.Close(); p.wg.Wait() })
	return p
}

func (p *recordingProxy) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sent.Write(b)
}

func (p *recordingProxy) port() int { return p.ln.Addr().(*net.TCPAddr).Port }

// clientText decodes the recorded client stream: the HTTP upgrade request,
// then every masked websocket frame, unmasked, concatenated.
func (p *recordingProxy) clientText(t *testing.T) string {
	t.Helper()
	p.mu.Lock()
	raw := bytes.Clone(p.sent.Bytes())
	p.mu.Unlock()
	_, frames, found := bytes.Cut(raw, []byte("\r\n\r\n"))
	if !found {
		t.Fatalf("the recorded client stream holds no upgrade request")
	}
	r := bufio.NewReader(bytes.NewReader(frames))
	var out bytes.Buffer
	for {
		h, err := ws.ReadHeader(r)
		if err != nil {
			break
		}
		payload := make([]byte, h.Length)
		if _, err := io.ReadFull(r, payload); err != nil {
			break
		}
		if h.Masked {
			ws.Cipher(payload, h.Mask, 0)
		}
		out.Write(payload)
		out.WriteByte('\n')
	}
	return out.String()
}
