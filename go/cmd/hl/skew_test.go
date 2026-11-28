package main

import (
	"bufio"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/version"
)

func TestAnHlOfAnotherBuildSaysSoOnceADayAndNeverRefuses(t *testing.T) {
	old := version.Sha
	version.Sha = "aaaaaaa1111"
	t.Cleanup(func() { version.Sha = old })
	// A daemon of another build that answers every call.
	c := &hlclient.Client{Home: t.TempDir(), Dial: func() (net.Conn, error) {
		here, there := net.Pipe()
		go func() {
			defer there.Close()
			in := bufio.NewReader(there)
			for range 2 {
				if _, err := in.ReadString('\n'); err != nil {
					return
				}
			}
			io.WriteString(there, `{"id":1,"result":{"daemon":"0.1.270+bbbbbbb2222"}}`+"\n"+`{"id":2,"result":{}}`+"\n")
		}()
		return here, nil
	}}
	var said strings.Builder
	watchSkew(c, "team", &said)
	for range 2 {
		if _, err := c.Call("people.list", nil); err != nil {
			t.Fatal(err)
		}
	}
	line := said.String()
	if strings.Count(line, "\n") != 1 || !strings.Contains(line, "aaaaaaa1111") || !strings.Contains(line, "0.1.270+bbbbbbb2222") || !strings.Contains(line, "app links") {
		t.Fatalf("said %q", line)
	}
}

func TestOneCommitUnderTwoVersionNamesIsNoSkew(t *testing.T) {
	for _, same := range [][2]string{{"abc123456", "0.1.270+abc123456789"}, {"abc1234-dirty", "abc1234"}, {"unknown", "abc1234"}, {"abc1234", ""}} {
		if !sameBuild(same[0], same[1]) {
			t.Errorf("%q and %q read as two builds", same[0], same[1])
		}
	}
	if sameBuild("abc1234", "def5678") || sameBuild("0.1.270+abc1234", "0.1.270+def5678") {
		t.Error("two commits read as one build")
	}
}
