package transport

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/quic-go/quic-go"
)

func defaultQUICConfig() *quic.Config {
	return &quic.Config{
		KeepAlivePeriod:      15 * time.Second,
		MaxIdleTimeout:       45 * time.Second,
		HandshakeIdleTimeout: 10 * time.Second,
		MaxIncomingStreams:   4096,
	}
}

type quicStream struct {
	*quic.Stream
	localAddr  net.Addr
	remoteAddr net.Addr
}

func (s *quicStream) LocalAddr() net.Addr  { return s.localAddr }
func (s *quicStream) RemoteAddr() net.Addr { return s.remoteAddr }

func (s *quicStream) CloseWrite() error {
	return s.Stream.Close()
}

func (s *quicStream) Close() error {
	s.Stream.CancelRead(0)
	return s.Stream.Close()
}

type quicSession struct {
	conn *quic.Conn
}

func (s *quicSession) OpenStream(ctx context.Context) (Stream, error) {
	st, err := s.conn.OpenStreamSync(ctx)
	if err != nil {
		return nil, err
	}
	return &quicStream{Stream: st, localAddr: s.conn.LocalAddr(), remoteAddr: s.conn.RemoteAddr()}, nil
}

func (s *quicSession) AcceptStream(ctx context.Context) (Stream, error) {
	st, err := s.conn.AcceptStream(ctx)
	if err != nil {
		return nil, err
	}
	return &quicStream{Stream: st, localAddr: s.conn.LocalAddr(), remoteAddr: s.conn.RemoteAddr()}, nil
}

func (s *quicSession) RemoteAddr() net.Addr          { return s.conn.RemoteAddr() }
func (s *quicSession) LocalAddr() net.Addr           { return s.conn.LocalAddr() }
func (s *quicSession) Mode() protocol.TransportMode  { return protocol.TransportQUIC }
func (s *quicSession) Close() error                  { return s.conn.CloseWithError(0, "closed") }
func (s *quicSession) Done() <-chan struct{}         { return s.conn.Context().Done() }

type quicListener struct {
	ln *quic.Listener
}

// ListenQUIC starts a QUIC tunnel listener on the given UDP address.
func ListenQUIC(addr string, tlsCfg *tls.Config) (Listener, error) {
	cfg := cloneTLSConfigWithALPN(tlsCfg)
	ln, err := quic.ListenAddr(addr, cfg, defaultQUICConfig())
	if err != nil {
		return nil, fmt.Errorf("listen quic %s: %w", addr, err)
	}
	return &quicListener{ln: ln}, nil
}

func (l *quicListener) Accept(ctx context.Context) (Session, error) {
	conn, err := l.ln.Accept(ctx)
	if err != nil {
		return nil, err
	}
	return &quicSession{conn: conn}, nil
}

func (l *quicListener) Addr() net.Addr                 { return l.ln.Addr() }
func (l *quicListener) Mode() protocol.TransportMode   { return protocol.TransportQUIC }
func (l *quicListener) Close() error                   { return l.ln.Close() }

// DialQUIC opens a QUIC tunnel session to the server.
func DialQUIC(ctx context.Context, addr string, tlsCfg *tls.Config) (Session, error) {
	cfg := cloneTLSConfigWithALPN(tlsCfg)
	conn, err := quic.DialAddr(ctx, addr, cfg, defaultQUICConfig())
	if err != nil {
		return nil, fmt.Errorf("dial quic %s: %w", addr, err)
	}
	return &quicSession{conn: conn}, nil
}
