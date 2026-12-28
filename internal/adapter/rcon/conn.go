package rcon

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// Source RCON packet types.
const (
	typeAuth         = 3
	typeAuthResponse = 2
	typeExec         = 2
	typeResponse     = 0
	// maxPacket bounds a reply; Factorio sends a whole rcon.print result in one packet.
	maxPacket = 64 << 20
)

var ErrAuth = errors.New("rcon: authentication failed")

// Conn is a reconnecting, serialised Source RCON client. Unlike gorcon it has
// no 1000-character command cap and reads replies larger than 4 KiB.
type Conn struct {
	addr, password string
	timeout        time.Duration

	mu     sync.Mutex
	conn   net.Conn
	r      *bufio.Reader
	nextID int32
}

func Dial(addr, password string) *Conn {
	return &Conn{addr: addr, password: password, timeout: 30 * time.Second}
}

func (c *Conn) Execute(ctx context.Context, command string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if c.conn == nil {
			if err := c.connect(ctx); err != nil {
				return "", err
			}
		}
		out, err := c.roundTrip(ctx, typeExec, command)
		if err == nil {
			return out, nil
		}
		c.closeLocked()
		if attempt > 0 || errors.Is(err, ErrAuth) {
			return "", err
		}
	}
}

func (c *Conn) connect(ctx context.Context) error {
	d := net.Dialer{Timeout: c.timeout}
	conn, err := d.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return err
	}
	c.conn, c.r = conn, bufio.NewReader(conn)
	if _, err := c.roundTrip(ctx, typeAuth, c.password); err != nil {
		c.closeLocked()
		return err
	}
	return nil
}

func (c *Conn) roundTrip(ctx context.Context, typ int32, body string) (string, error) {
	c.nextID++
	id := c.nextID
	deadline := time.Now().Add(c.timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	c.conn.SetDeadline(deadline)
	if err := writePacket(c.conn, id, typ, body); err != nil {
		return "", err
	}
	for {
		rid, rtyp, rbody, err := readPacket(c.r)
		if err != nil {
			return "", err
		}
		if typ == typeAuth {
			if rtyp != typeAuthResponse {
				continue // some servers send an empty response first
			}
			if rid == -1 {
				return "", ErrAuth
			}
			return "", nil
		}
		if rid == id && rtyp == typeResponse {
			return rbody, nil
		}
	}
}

func writePacket(w io.Writer, id, typ int32, body string) error {
	buf := make([]byte, 14+len(body))
	binary.LittleEndian.PutUint32(buf[0:], uint32(10+len(body)))
	binary.LittleEndian.PutUint32(buf[4:], uint32(id))
	binary.LittleEndian.PutUint32(buf[8:], uint32(typ))
	copy(buf[12:], body)
	_, err := w.Write(buf)
	return err
}

func readPacket(r io.Reader) (id, typ int32, body string, err error) {
	var hdr [12]byte
	if _, err = io.ReadFull(r, hdr[:]); err != nil {
		return
	}
	size := int32(binary.LittleEndian.Uint32(hdr[0:]))
	if size < 10 || size > maxPacket {
		return 0, 0, "", fmt.Errorf("rcon: bad packet size %d", size)
	}
	id = int32(binary.LittleEndian.Uint32(hdr[4:]))
	typ = int32(binary.LittleEndian.Uint32(hdr[8:]))
	rest := make([]byte, size-8)
	if _, err = io.ReadFull(r, rest); err != nil {
		return
	}
	return id, typ, string(rest[:len(rest)-2]), nil
}

func (c *Conn) closeLocked() {
	if c.conn != nil {
		c.conn.Close()
	}
	c.conn, c.r = nil, nil
}

func (c *Conn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeLocked()
	return nil
}
