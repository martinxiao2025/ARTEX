package sandbox

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"
)

// Socks5Refused is a CONNECT the proxy answered but did not grant. Reply is
// its RFC 1928 code; the egress proxy answers 0x02 for a destination its
// policy refuses, 0x04 for a name it could not resolve and 0x05 for an
// upstream failure.
type Socks5Refused struct{ Reply byte }

func (e *Socks5Refused) Error() string {
	return fmt.Sprintf("SOCKS5 CONNECT refused (reply %d)", e.Reply)
}

// DialSOCKS5 opens one SOCKS5 CONNECT (RFC 1928, no authentication) through
// proxyAddr to host:port. An address is sent as one; any other host is sent
// as a domain name and resolved by the proxy under its own policy, since the
// worker has no resolver of its own. The proxy decides whether the
// destination is allowed; a refusal closes the connection.
func DialSOCKS5(proxyAddr, host string, port uint16, timeout time.Duration) (net.Conn, error) {
	var atyp byte = 0x03
	var addr []byte
	if ip, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		ip = ip.Unmap().WithZone("")
		atyp = 0x04
		if ip.Is4() {
			atyp = 0x01
		}
		addr = ip.AsSlice()
	} else {
		if host == "" || len(host) > 255 || strings.ContainsAny(host, "\x00\r\n\t ") {
			return nil, errors.New("invalid SOCKS5 destination host")
		}
		addr = []byte(host)
	}
	c, err := net.DialTimeout("tcp", proxyAddr, timeout)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Now().Add(timeout))
	fail := func(err error) (net.Conn, error) {
		_ = c.Close()
		return nil, err
	}
	if _, err := c.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return fail(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(c, buf[:2]); err != nil {
		return fail(err)
	}
	if buf[0] != 0x05 || buf[1] != 0x00 {
		return fail(errors.New("proxy refused SOCKS5 no-auth method"))
	}
	req := []byte{0x05, 0x01, 0x00, atyp}
	if atyp == 0x03 {
		req = append(req, byte(len(addr)))
	}
	req = append(req, addr...)
	req = binary.BigEndian.AppendUint16(req, port)
	if _, err := c.Write(req); err != nil {
		return fail(err)
	}
	if _, err := io.ReadFull(c, buf); err != nil {
		return fail(err)
	}
	if buf[0] != 0x05 {
		return fail(errors.New("invalid SOCKS5 reply"))
	}
	if buf[1] != 0x00 {
		return fail(&Socks5Refused{Reply: buf[1]})
	}
	var addrLen int
	switch buf[3] {
	case 0x01:
		addrLen = 4
	case 0x04:
		addrLen = 16
	case 0x03:
		if _, err := io.ReadFull(c, buf[:1]); err != nil {
			return fail(err)
		}
		addrLen = int(buf[0])
	default:
		return fail(errors.New("invalid SOCKS5 reply address type"))
	}
	if _, err := io.ReadFull(c, make([]byte, addrLen+2)); err != nil {
		return fail(err)
	}
	_ = c.SetDeadline(time.Time{})
	return c, nil
}
