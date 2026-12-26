//go:build bench

package daemon

import (
	"net"
	"os"
	"strings"

	"github.com/handline/handline/go/internal/holepunch"
)

// The test bench runs several daemons on one machine, one of them as a device on another network, which reaches the others only through
// the relay. This file is built only with the bench tag: at start it replaces the machine's addresses with the ones the runner names in
// HANDLINE_BENCH_ADDRESSES, comma separated, so an unset or empty list advertises no direct address at all.
func init() { machineHosts = benchMachineHosts }

func benchMachineHosts(Config) []netAddress { return benchHosts(os.Getenv("HANDLINE_BENCH_ADDRESSES")) }

// benchHosts are the addresses of a comma-separated list of IPs; an entry that is not an IP is skipped.
func benchHosts(list string) []netAddress {
	var hosts []netAddress
	for _, entry := range strings.Split(list, ",") {
		if ip := net.ParseIP(strings.TrimSpace(entry)); ip != nil {
			hosts = append(hosts, netAddress{Host: ip.String(), Kind: kindLAN, Iface: "bench", IPs: []net.IP{ip}})
		}
	}
	return hosts
}

// BenchPunch lets the same list govern the direct path: an empty list offers no hole-punch address, so no direct path is found on either
// side, and a listed address is the only one offered.
func BenchPunch() holepunch.Settings { return benchPunch(os.Getenv("HANDLINE_BENCH_ADDRESSES")) }

func benchPunch(list string) holepunch.Settings {
	var ips []net.IP
	for _, host := range benchHosts(list) {
		ips = append(ips, host.IPs...)
	}
	return holepunch.Settings{NoAddress: len(ips) == 0, OnlyIPs: ips}
}
