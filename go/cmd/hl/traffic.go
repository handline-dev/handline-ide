package main

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
)

// trafficCmd is hl traffic [--days N]: what the network doors carried per kind of device and kind of traffic, from traffic.get.
func trafficCmd(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--days"}, nil, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	params := map[string]any{}
	if v, has := p.opt("--days"); has {
		var n int
		if _, err := fmt.Sscan(v, &n); err != nil {
			return 0, false
		}
		params["days"] = n
	}
	got, err := c.Call("traffic.get", params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hl traffic: %v\n", err)
		return 1, true
	}
	fmt.Print(trafficText(got, time.Now()))
	return 0, true
}

// byteSize is n bytes in the largest unit that keeps it at 1 or more.
func byteSize(n float64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for n >= 1024 && i < len(units)-1 {
		n /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%.0f B", n)
	}
	return fmt.Sprintf("%.1f %s", n, units[i])
}

// trafficText is the read as text: the window, then one line per kind of device and kind of traffic, each with its bytes per day
// over the time counted.
func trafficText(got obj, now time.Time) string {
	since, err := time.Parse(time.RFC3339, str(got, "since"))
	if err != nil {
		return fmt.Sprintf("Nothing was counted in the last %d days.\n", num(got, "days"))
	}
	days := max(now.Sub(since).Hours()/24, 1.0/24)
	var b strings.Builder
	fmt.Fprintf(&b, "counted since %s (%.1f days); screen is live screens and agents' web pages, rest is everything else; "+
		"a page from another machine counts on both legs\n",
		since.Local().Format("2006-01-02 15:04"), days)
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "DEVICE\tTRAFFIC\tMSGS IN\tMSGS OUT\tIN\tOUT\tPER DAY\tPEAK/S")
	for _, r := range list(got, "rows") {
		in, out := num(r, "bytes_in"), num(r, "bytes_out")
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%s\t%s\t%s\t%s\n", str(r, "device"), str(r, "traffic"), num(r, "msgs_in"), num(r, "msgs_out"),
			byteSize(float64(in)), byteSize(float64(out)), byteSize(float64(in+out)/days), byteSize(float64(num(r, "peak_bps"))))
	}
	tw.Flush()
	return b.String()
}
