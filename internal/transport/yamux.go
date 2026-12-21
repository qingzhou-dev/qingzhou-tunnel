package transport

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/hashicorp/yamux"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
)

func defaultYamuxConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.AcceptBacklog = 1024
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = 15 * time.Second
	cfg.ConnectionWriteTimeout = 10 * time.Second
	cfg.MaxStreamWindowSize = 1024 * 1024
	cfg.LogOutput = io.Discard
	return cfg
}

type yamuxStream struct {
	*yamux.Stream
}

func (s *yamuxStream) CloseWrite() error {
	return s.Stream.Close()
}

type yamuxSession struct {
	sess *yamux.Session
}

func (s *yamuxSession) OpenStream(ctx context.Context) (Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	st, err := s.sess.OpenStream()
	if err != nil {
		return nil, err
	}
	return &yamuxStream{Stream: st}, nil
}

func (s *yamuxSession) AcceptStream(ctx context.Context) (Stream, error) {
	type res struct {
		st  *yamux.Stream
		err error
	}
	ch := make(chan res, 1)
	go func() {
		st, err := s.sess.AcceptStream()
		ch <- res{st: st, err: err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-ch:
		if r.err != nil {
			return nil, r.err
		}
		return &yamuxStream{Stream: r.st}, nil
	}
}

func (s *yamuxSession) RemoteAddr() net.Addr         { return s.sess.RemoteAddr() }
func (s *yamuxSession) LocalAddr() net.Addr          { return s.sess.LocalAddr() }
func (s *yamuxSession) Mode() protocol.TransportMode { return protocol.TransportTLSYamux }
func (s *yamuxSession) Close() error                 { return s.sess.Close() }
func (s *yamuxSession) Done() <-chan struct{}        { return s.sess.CloseChan() }

type yamuxListener struct {
	ln net.Listener
}

// ListenTLSYamux starts a TLS 1.3 + yamux fallback listener on the given TCP address.
func ListenTLSYamux(addr string, tlsCfg *tls.Config) (Listener, error) {
	cfg := cloneTLSConfigWithALPN(tlsCfg)
	ln, err := tls.Listen("tcp", addr, cfg)
	if err != nil {
		return nil, fmt.Errorf("listen tls-yamux %s: %w", addr, err)
	}
	return &yamuxListener{ln: ln}, nil
}

func (l *yamuxListener) Accept(ctx context.Context) (Session, error) {
	type res struct {
		conn net.Conn
		err  error
	}
	ch := make(chan res, 1)
	go func() {
		conn, err := l.ln.Accept()
		ch <- res{conn: conn, err: err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-ch:
		if r.err != nil {
			return nil, r.err
		}
		// Ensure TLS handshake finishes promptly before starting yamux.
		if tc, ok := r.conn.(*tls.Conn); ok {
			hsCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := tc.HandshakeContext(hsCtx)
			cancel()
			if err != nil {
				_ = r.conn.Close()
				return nil, fmt.Errorf("tls handshake: %w", err)
			}
		}
		sess, err := yamux.Server(r.conn, defaultYamuxConfig())
		if err != nil {
			_ = r.conn.Close()
			return nil, fmt.Errorf("yamux server: %w", err)
		}
		return &yamuxSession{sess: sess}, nil
	}
}

func (l *yamuxListener) Addr() net.Addr               { return l.ln.Addr() }
func (l *yamuxListener) Mode() protocol.TransportMode { return protocol.TransportTLSYamux }
func (l *yamuxListener) Close() error                 { return l.ln.Close() }

// DialTLSYamux establishes a TLS 1.3 + yamux fallback session to the server.
func DialTLSYamux(ctx context.Context, addr string, tlsCfg *tls.Config) (Session, error) {
	cfg := cloneTLSConfigWithALPN(tlsCfg)
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 10 * time.Second},
		Config:    cfg,
	}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("dial tls-yamux %s: %w", addr, err)
	}
	sess, err := yamux.Client(conn, defaultYamuxConfig())
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("yamux client: %w", err)
	}
	return &yamuxSession{sess: sess}, nil
}
