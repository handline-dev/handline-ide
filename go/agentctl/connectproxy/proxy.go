// Package connectproxy provides an allowlisted CONNECT proxy for loopback use.
package connectproxy

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Proxy owns its listener and all active tunnels.
type Proxy struct {
	listener    net.Listener
	server      *http.Server
	mu          sync.Mutex
	closed      bool
	connections map[net.Conn]bool
	local       bool // tests only: tunnel to loopback too
}

type tunnelMode bool

const (
	publicOnly  tunnelMode = false
	loopbackToo tunnelMode = true // tests only
)

// Listen starts a proxy bound to an ephemeral IPv4 loopback port.
// It tunnels only to public addresses.
func Listen(allow []string) (*Proxy, error) { return listen(allow, publicOnly) }

func listen(allow []string, mode tunnelMode) (*Proxy, error) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	proxy := &Proxy{listener: listener, connections: make(map[net.Conn]bool), local: mode == loopbackToo}
	proxy.server = &http.Server{Handler: proxy.handler(allow)}
	go func() { _ = proxy.server.Serve(listener) }()
	return proxy, nil
}

// Addr returns the loopback listener address.
func (proxy *Proxy) Addr() net.Addr { return proxy.listener.Addr() }

// Close stops the listener and closes all active tunnels.
func (proxy *Proxy) Close() error {
	proxy.mu.Lock()
	proxy.closed = true
	for conn := range proxy.connections {
		conn.Close()
	}
	proxy.mu.Unlock()
	return proxy.server.Close()
}

func (proxy *Proxy) handler(allow []string) http.Handler {
	patterns := append([]string(nil), allow...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "CONNECT required", http.StatusMethodNotAllowed)
			return
		}
		host, port, err := net.SplitHostPort(r.Host)
		if err != nil || port == "" || (!proxy.local && port != "443") || !allowed(host, patterns) {
			http.Error(w, "destination denied", http.StatusForbidden)
			return
		}
		upstream, err := proxy.dial(host, port)
		if err != nil {
			http.Error(w, "connection failed", http.StatusBadGateway)
			return
		}
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			upstream.Close()
			http.Error(w, "tunnelling unavailable", http.StatusInternalServerError)
			return
		}
		client, buffer, err := hijacker.Hijack()
		if err != nil {
			upstream.Close()
			return
		}
		proxy.mu.Lock()
		if proxy.closed {
			proxy.mu.Unlock()
			client.Close()
			upstream.Close()
			return
		}
		proxy.connections[client] = true
		proxy.connections[upstream] = true
		proxy.mu.Unlock()
		cleanup := func() {
			client.Close()
			upstream.Close()
			proxy.mu.Lock()
			delete(proxy.connections, client)
			delete(proxy.connections, upstream)
			proxy.mu.Unlock()
		}
		if _, err = buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err == nil {
			err = buffer.Flush()
		}
		if err != nil {
			cleanup()
			return
		}
		go func() {
			defer cleanup()
			done := make(chan struct{})
			go func() { _, _ = io.Copy(upstream, buffer); _ = upstream.(*net.TCPConn).CloseWrite(); close(done) }()
			_, _ = io.Copy(client, upstream)
			_ = client.(*net.TCPConn).CloseWrite()
			<-done
		}()
	})
}

func allowed(host string, patterns []string) bool {
	host = strings.ToLower(host)
	for _, pattern := range patterns {
		pattern = strings.ToLower(pattern)
		if strings.HasPrefix(pattern, "*.") {
			suffix := pattern[1:]
			if len(host) > len(suffix) && strings.HasSuffix(host, suffix) {
				return true
			}
		} else if host == pattern {
			return true
		}
	}
	return false
}

// dial connects to a vetted address of host: the proxy runs outside the sandbox, so a name that resolves to this machine or its
// network must not become a way to the services the sandbox denies.
func (proxy *Proxy) dial(host, port string) (net.Conn, error) {
	if proxy.local {
		return (&net.Dialer{}).DialContext(context.Background(), "tcp", net.JoinHostPort(host, port))
	}
	addresses, err := net.DefaultResolver.LookupIP(context.Background(), "ip", host)
	if err != nil {
		return nil, err
	}
	last := errors.New("no address")
	for _, address := range addresses {
		if notPublic(address) || address.IsLoopback() || address.IsPrivate() || address.IsLinkLocalUnicast() || address.IsUnspecified() || address.IsMulticast() {
			last = errors.New("address not public")
			continue
		}
		conn, err := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(context.Background(), "tcp", net.JoinHostPort(address.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

var nonPublicRanges = func() []*net.IPNet {
	var out []*net.IPNet
	for _, cidr := range []string{"0.0.0.0/8", "100.64.0.0/10", "240.0.0.0/4", "64:ff9b::/96"} {
		_, network, _ := net.ParseCIDR(cidr)
		out = append(out, network)
	}
	return out
}()

// notPublic reports an address the standard predicates miss: carrier-grade NAT (a tailnet), reserved and NAT64 ranges.
func notPublic(address net.IP) bool {
	for _, network := range nonPublicRanges {
		if network.Contains(address) {
			return true
		}
	}
	return false
}
