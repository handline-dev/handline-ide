package phone

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/portpipe"
	"github.com/handline/handline/go/kit/joined"
)

const (
	pageCookie      = "HandlinePage"
	pageErrorHeader = "Handline-Page-Error"
)

// PagePort is the loopback listener for one page view. Its cookie stays on the native side.
type PagePort struct {
	key    string
	end    func()
	closed <-chan struct{}
}

func (p *PagePort) CookieName() string  { return pageCookie }
func (p *PagePort) CookieValue() string { return p.key }
func (p *PagePort) Close()              { p.end() }

// OpenPagePort opens one agent port via the active phone connection. The newest page on the port owns both loopback listeners.
func (c *Client) OpenPagePort(conn int64, node string, port int) (*PagePort, error) {
	if port < 1 || port > 65535 || node == "" {
		return nil, errors.New("the page has no machine or port")
	}
	c.mu.Lock()
	link := c.links[conn]
	c.mu.Unlock()
	picked, err := c.picked()
	if err != nil || link == nil || !link.ready.Load() || picked != link.cluster {
		return nil, errors.New("the main computer is disconnected")
	}

	c.pageMu.Lock()
	defer c.pageMu.Unlock()
	if previous := c.pages[port]; previous != nil {
		previous.Close()
		delete(c.pages, port)
	}
	listeners, err := listenPagePort(port)
	if err != nil {
		return nil, errors.New("this port is already in use or unavailable on the iPhone")
	}
	page := servePagePort(listeners, port, func(ctx context.Context, _, _ string) (net.Conn, error) {
		return link.pageConn(ctx, node, port)
	})
	if c.pages == nil {
		c.pages = make(map[int]*PagePort)
	}
	c.pages[port] = page
	go func() {
		defer c.forgetPagePort(port, page)
		select {
		case <-link.over:
			page.Close()
		case <-page.closed:
		}
	}()
	return page, nil
}

func (c *Client) forgetPagePort(port int, page *PagePort) {
	c.pageMu.Lock()
	defer c.pageMu.Unlock()
	if c.pages[port] == page {
		delete(c.pages, port)
	}
}

func listenPagePort(port int) ([]net.Listener, error) {
	addr := strconv.Itoa(port)
	ctx := context.Background()
	var config net.ListenConfig
	ipv4, err := config.Listen(ctx, "tcp4", "127.0.0.1:"+addr)
	if err != nil {
		return nil, err
	}
	ipv6, err := config.Listen(ctx, "tcp6", "[::1]:"+addr)
	if err != nil {
		ipv4.Close()
		return nil, err
	}
	return []net.Listener{ipv4, ipv6}, nil
}

func servePagePort(listeners []net.Listener, port int, dial func(context.Context, string, string) (net.Conn, error)) *PagePort {
	ctx, cancel := context.WithCancel(context.Background())
	key := rand.Text()
	server := &http.Server{
		Handler: pageProxy(port, key, func(_ context.Context, network, address string) (net.Conn, error) {
			return dial(ctx, network, address)
		}),
		ReadHeaderTimeout: 5 * time.Second,
		MaxHeaderBytes:    64 << 10,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	server.SetKeepAlivesEnabled(false)
	closePage := sync.OnceFunc(func() {
		cancel()
		for _, listener := range listeners {
			listener.Close()
		}
		server.Close()
	})
	for _, listener := range listeners {
		go func() { _ = server.Serve(listener) }()
	}
	return &PagePort{key: key, end: closePage, closed: ctx.Done()}
}

func pageProxy(port int, key string, dial func(context.Context, string, string) (net.Conn, error)) http.Handler {
	proxy := &httputil.ReverseProxy{
		Transport: &http.Transport{DialContext: dial, DisableKeepAlives: true, DisableCompression: true},
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Host = r.In.Host
			r.Out.URL.Scheme = "http"
			r.Out.Host = r.In.Host
			r.Out.Header.Del("Cookie")
			for _, cookie := range r.In.Cookies() {
				if cookie.Name != pageCookie {
					r.Out.AddCookie(cookie)
				}
			}
		},
		ModifyResponse: func(response *http.Response) error {
			response.Header.Del(pageErrorHeader)
			cookies := response.Header.Values("Set-Cookie")
			response.Header.Del("Set-Cookie")
			for _, cookie := range cookies {
				name, _, _ := strings.Cut(cookie, "=")
				if strings.TrimSpace(name) != pageCookie {
					response.Header.Add("Set-Cookie", cookie)
				}
			}
			return nil
		},
		ErrorHandler: func(writer http.ResponseWriter, _ *http.Request, err error) {
			var refused *hlclient.DoorRefused
			writer.Header().Set(pageErrorHeader, "unavailable")
			if errors.As(err, &refused) {
				if refused.Status == http.StatusForbidden && strings.EqualFold(refused.Said, "same network only") {
					writer.Header().Set(pageErrorHeader, "direct")
				}
				writer.WriteHeader(refused.Status)
				return
			}
			writer.WriteHeader(http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		cookie, err := request.Cookie(pageCookie)
		if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(key)) != 1 ||
			!isPageHost(request.Host, port) || request.Method == http.MethodConnect || request.URL.IsAbs() {
			http.Error(writer, "Open this page in Handline", http.StatusForbidden)
			return
		}
		if upgrade := request.Header.Get("Upgrade"); upgrade != "" && !strings.EqualFold(upgrade, "websocket") {
			http.Error(writer, "Unsupported upgrade", http.StatusBadRequest)
			return
		}
		proxy.ServeHTTP(writer, request)
	})
}

func isPageHost(address string, port int) bool {
	host, got, err := net.SplitHostPort(address)
	if err != nil {
		return port == 80 && (strings.EqualFold(address, "localhost") || address == "127.0.0.1" || address == "[::1]")
	}
	return got == strconv.Itoa(port) && (strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1")
}

func (l *link) pageConn(ctx context.Context, node string, port int) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ws, err := l.dialPage(node, port)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		ws.Close()
		return nil, err
	}
	httpEnd, wsEnd := net.Pipe()
	closeBoth := portpipe.Closer(wsEnd, ws)
	stop := context.AfterFunc(ctx, closeBoth)
	go func() {
		defer stop()
		portpipe.Splice(ws, wsEnd, closeBoth, portpipe.Meter{})
	}()
	return httpEnd, nil
}

func (l *link) dialPage(node string, port int) (*websocket.Conn, error) {
	query := url.Values{"node": {node}, "port": {strconv.Itoa(port)}}
	path := "/port?" + query.Encode()
	headers := http.Header{"Authorization": {"Bearer " + l.token}}
	if l.way == relayed {
		return hlclient.DialRelayDoor(l.cluster, path, headers)
	}
	master, ok := joined.Of(l.cluster)
	if !ok || len(master.Addrs) == 0 {
		return nil, errors.New("the main computer is disconnected")
	}
	return hlclient.DialAnyWithin(directWait, master.Addrs, master.Fingerprint, master.Signer, path, headers)
}
