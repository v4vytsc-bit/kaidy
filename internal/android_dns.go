//go:build android

package internal

import (
	"context"
	"net"
	"time"
)

// On Android, CGO_ENABLED=0 binaries cannot read /etc/resolv.conf (it does not exist),
// so Go's pure-Go DNS resolver would otherwise try 127.0.0.1:53 and fail.
// Configure public recursive resolvers as fallback so AniList, Jikan, and providers resolve cleanly.
func init() {
	dnsServers := []string{"1.1.1.1:53", "8.8.8.8:53", "9.9.9.9:53"}
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var lastErr error
			for _, srv := range dnsServers {
				conn, err := dialer.DialContext(ctx, network, srv)
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
}
