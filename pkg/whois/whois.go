// Package whois speaks RFC 3912 whois, including IANA bootstrap referrals.
package whois

import (
	"context"
	"fmt"
	"io"
	"net"
	"time"
)

// Dialer is the network seam; *net.Dialer satisfies it directly.
type Dialer interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

const (
	ianaServer   = "whois.iana.org"
	defaultPort  = "43"
	maxReferrals = 2
	perHopLimit  = 10 * time.Second
)

// Query asks server (host or host:port, default port 43) a raw question and
// returns the raw response text.
func Query(ctx context.Context, d Dialer, server, query string) (string, error) {
	host, port, err := net.SplitHostPort(server)
	if err != nil {
		host, port = server, defaultPort
	}
	c, cancel := context.WithTimeout(ctx, perHopLimit)
	defer cancel()
	conn, err := d.DialContext(c, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return "", fmt.Errorf("whois: dial %s: %w", server, err)
	}
	defer conn.Close() //nolint:errcheck // read-only session; close is best-effort
	if dl, ok := c.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	if _, err := io.WriteString(conn, query+"\r\n"); err != nil {
		return "", fmt.Errorf("whois: write %s: %w", server, err)
	}
	resp, err := io.ReadAll(conn)
	if err != nil {
		return "", fmt.Errorf("whois: read %s: %w", server, err)
	}
	return string(resp), nil
}
