package transport

import (
	"context"
	"io"
	"net"
	"sync"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
)

// Stream is a full-duplex multiplexed stream implementing net.Conn.
type Stream interface {
	net.Conn
	CloseWrite() error
}

// Session is a multiplexed long-lived tunnel connection (QUIC or TLS+yamux).
type Session interface {
	OpenStream(ctx context.Context) (Stream, error)
	AcceptStream(ctx context.Context) (Stream, error)
	RemoteAddr() net.Addr
	LocalAddr() net.Addr
	Mode() protocol.TransportMode
	Close() error
	Done() <-chan struct{}
}

// Listener accepts multiplexed tunnel sessions.
type Listener interface {
	Accept(ctx context.Context) (Session, error)
	Addr() net.Addr
	Mode() protocol.TransportMode
	Close() error
}

var copyBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 32*1024)
		return &b
	},
}

// Pipe copies bytes bidirectionally between a and b using pooled 32KB buffers.
// It returns bytes written from a->b and b->a.
func Pipe(a, b io.ReadWriteCloser) (writtenAB, writtenBA int64) {
	var wg sync.WaitGroup
	wg.Add(2)

	copyHalf := func(dst io.WriteCloser, src io.Reader, out *int64) {
		defer wg.Done()
		bufPtr := copyBufPool.Get().(*[]byte)
		defer copyBufPool.Put(bufPtr)
		n, _ := io.CopyBuffer(dst, src, *bufPtr)
		*out = n
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = dst.Close()
		}
	}

	go copyHalf(a, b, &writtenBA)
	go copyHalf(b, a, &writtenAB)
	wg.Wait()
	_ = a.Close()
	_ = b.Close()
	return writtenAB, writtenBA
}
