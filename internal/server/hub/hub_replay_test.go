package hub

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/inspector"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
	"github.com/qingzhou/qingzhou-tunnel/internal/transport"
)

type pipeStream struct {
	net.Conn
}

func (p *pipeStream) CloseWrite() error { return p.Close() }

type mockSession struct {
	stream transport.Stream
	done   chan struct{}
}

func newMockSession() (*mockSession, *pipeStream) {
	c1, c2 := net.Pipe()
	return &mockSession{
		stream: &pipeStream{Conn: c1},
		done:   make(chan struct{}),
	}, &pipeStream{Conn: c2}
}

func (m *mockSession) OpenStream(context.Context) (transport.Stream, error) {
	return nil, io.EOF
}

func (m *mockSession) AcceptStream(context.Context) (transport.Stream, error) {
	return m.stream, nil
}

func (m *mockSession) RemoteAddr() net.Addr        { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 50000} }
func (m *mockSession) LocalAddr() net.Addr         { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 7844} }
func (m *mockSession) Mode() protocol.TransportMode { return protocol.TransportTLSYamux }
func (m *mockSession) Close() error {
	select {
	case <-m.done:
	default:
		close(m.done)
	}
	return m.stream.Close()
}
func (m *mockSession) Done() <-chan struct{} { return m.done }

func TestHubAuthChallengeReplayProtection(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_, plainToken, err := st.CreateTunnel(context.Background(), "replay-test", "")
	if err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := New(st, inspector.New(st, 10), logger)

	runHandshake := func(buildReq func(challenge string) protocol.AuthRequest) protocol.AuthResponse {
		t.Helper()
		sess, client := newMockSession()
		defer client.Close()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go h.HandleSession(ctx, sess)

		if err := protocol.WriteFrame(client, protocol.StreamHeader{Kind: protocol.StreamKindControl}); err != nil {
			t.Fatal(err)
		}
		var chEnv protocol.Envelope
		if err := protocol.ReadFrame(client, &chEnv); err != nil {
			t.Fatal(err)
		}
		if chEnv.Type != protocol.MsgAuthChallenge || chEnv.AuthChallenge == nil {
			t.Fatalf("expected auth challenge, got %s", chEnv.Type)
		}

		req := buildReq(chEnv.AuthChallenge.Challenge)
		if err := protocol.WriteFrame(client, protocol.Envelope{
			Type:    protocol.MsgAuthReq,
			AuthReq: &req,
			SentAt:  time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}

		var respEnv protocol.Envelope
		if err := protocol.ReadFrame(client, &respEnv); err != nil {
			t.Fatal(err)
		}
		if respEnv.Type != protocol.MsgAuthResp || respEnv.AuthResp == nil {
			t.Fatalf("expected auth resp, got %s", respEnv.Type)
		}
		return *respEnv.AuthResp
	}

	// 1. Valid handshake succeeds.
	reusedNonce := "0123456789abcdef0123456789abcdef"
	nowMs := time.Now().UTC().UnixMilli()
	okResp := runHandshake(func(ch string) protocol.AuthRequest {
		return protocol.AuthRequest{
			ProtocolVersion: protocol.ProtocolVersion,
			Token:           plainToken,
			Challenge:       ch,
			Nonce:           reusedNonce,
			TimestampMs:     nowMs,
			Proof:           protocol.ComputeAuthProof(plainToken, ch, reusedNonce, nowMs),
		}
	})
	if !okResp.OK {
		t.Fatalf("expected valid handshake to succeed, got err=%s", okResp.Error)
	}

	// 2. Replaying the same client nonce on a new connection is rejected even with valid proof.
	replayNonceResp := runHandshake(func(ch string) protocol.AuthRequest {
		ts := time.Now().UTC().UnixMilli()
		return protocol.AuthRequest{
			ProtocolVersion: protocol.ProtocolVersion,
			Token:           plainToken,
			Challenge:       ch,
			Nonce:           reusedNonce,
			TimestampMs:     ts,
			Proof:           protocol.ComputeAuthProof(plainToken, ch, reusedNonce, ts),
		}
	})
	if replayNonceResp.OK {
		t.Fatal("replayed nonce must be rejected")
	}

	// 3. Replaying an old challenge on a fresh connection is rejected.
	wrongChallengeResp := runHandshake(func(_ string) protocol.AuthRequest {
		n, _ := protocol.RandomHex(16)
		ts := time.Now().UTC().UnixMilli()
		return protocol.AuthRequest{
			ProtocolVersion: protocol.ProtocolVersion,
			Token:           plainToken,
			Challenge:       "stale-challenge-from-previous-session",
			Nonce:           n,
			TimestampMs:     ts,
			Proof:           protocol.ComputeAuthProof(plainToken, "stale-challenge-from-previous-session", n, ts),
		}
	})
	if wrongChallengeResp.OK {
		t.Fatal("mismatched challenge must be rejected")
	}

	// 4. Stale timestamp is rejected.
	staleTSResp := runHandshake(func(ch string) protocol.AuthRequest {
		n, _ := protocol.RandomHex(16)
		ts := time.Now().UTC().Add(-5 * time.Minute).UnixMilli()
		return protocol.AuthRequest{
			ProtocolVersion: protocol.ProtocolVersion,
			Token:           plainToken,
			Challenge:       ch,
			Nonce:           n,
			TimestampMs:     ts,
			Proof:           protocol.ComputeAuthProof(plainToken, ch, n, ts),
		}
	})
	if staleTSResp.OK {
		t.Fatal("stale timestamp must be rejected")
	}
}
