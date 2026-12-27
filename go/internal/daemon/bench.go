//go:build bench

package daemon

import (
	"net"
	"strings"

	"github.com/handline/handline/go/internal/benchaccount"
	"github.com/handline/handline/go/internal/benchnet"
	"github.com/handline/handline/go/internal/holepunch"
)

// The test bench runs several daemons on one machine, one of them as a device on another network, which reaches the others only through
// the relay. The runner's initial addresses seed the instance's network state; later changes are read from that state.
func init() {
	machineHosts = benchMachineHosts
	testAccountFault = benchaccount.Register
	testLoginFolder = benchaccount.RegisterLookup
}

func benchMachineHosts(Config) []netAddress {
	state := benchnet.Current()
	if state.Mode != "online" {
		return nil
	}
	return benchHosts(strings.Join(state.Addresses, ","))
}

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
func BenchPunch(string) holepunch.Settings {
	return holepunch.Settings{Live: func() holepunch.Settings {
		state := benchnet.Current()
		if state.Mode != "online" {
			return benchPunch("")
		}
		return benchPunch(strings.Join(state.Addresses, ","))
	}}
}

func benchPunch(list string) holepunch.Settings {
	var ips []net.IP
	loopback := true
	for _, host := range benchHosts(list) {
		ips = append(ips, host.IPs...)
		for _, ip := range host.IPs {
			loopback = loopback && ip.IsLoopback()
		}
	}
	if len(ips) > 0 && loopback {
		return holepunch.Settings{Loopback: true}
	}
	return holepunch.Settings{NoAddress: len(ips) == 0, OnlyIPs: ips}
}
