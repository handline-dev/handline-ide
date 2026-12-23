package connectproxy

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestAllow(t *testing.T) {
	for _, test := range []struct {
		host string
		want bool
	}{
		{"example.org", true}, {"EXAMPLE.ORG", true}, {"a.example.net", true},
		{"example.net", false}, {"badexample.net", false}, {"example.org.evil", false},
	} {
		if got := allowed(test.host, []string{"example.org", "*.example.net"}); got != test.want {
			t.Errorf("%s: got %v", test.host, got)
		}
	}
}

func TestProxy(t *testing.T) {
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	go func() {
		conn, err := target.Accept()
		if err == nil {
			defer conn.Close()
			_, _ = io.Copy(conn, conn)
		}
	}()
	server, err := listen([]string{"127.0.0.1"}, loopbackToo)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	conn, err := net.Dial("tcp", server.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\nhello", target.Addr(), target.Addr())
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
	if err == nil {
		defer response.Body.Close()
	}
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("response %v, error %v", response, err)
	}
	defer response.Body.Close()
	data := make([]byte, 5)
	if _, err := io.ReadFull(reader, data); err != nil || string(data) != "hello" {
		t.Fatalf("echo %q, error %v", data, err)
	}
	for _, request := range []string{"CONNECT denied.example:443 HTTP/1.1\r\nHost: denied.example:443\r\n\r\n", "GET http://example.org/ HTTP/1.1\r\nHost: example.org\r\n\r\n"} {
		connection, err := net.Dial("tcp", server.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(connection, request)
		response, err := http.ReadResponse(bufio.NewReader(connection), nil)
		if err != nil || !strings.HasPrefix(response.Status, "4") {
			t.Errorf("response %v, error %v", response, err)
		}
		if response != nil {
			response.Body.Close()
		}
		connection.Close()
	}
}

func TestProxyRefusesLoopbackTargets(t *testing.T) {
	server, err := Listen([]string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	conn, err := net.Dial("tcp", server.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "CONNECT 127.0.0.1:%d HTTP/1.1\r\nHost: x\r\n\r\n", 443)
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadGateway {
		t.Fatalf("response %v", response)
	}
}

func TestNotPublic(t *testing.T) {
	for address, want := range map[string]bool{"100.100.1.1": true, "0.1.2.3": true, "240.0.0.1": true, "64:ff9b::1": true, "93.184.216.34": false} {
		if got := notPublic(net.ParseIP(address)); got != want {
			t.Errorf("%s: got %v", address, got)
		}
	}
}
