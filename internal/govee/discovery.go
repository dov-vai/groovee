package govee

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"syscall"
	"time"
)

// settleFor is how long a scan keeps listening after the last reply before
// deciding every device that was going to answer has.
const settleFor = 700 * time.Millisecond

// Discover scans the LAN for Govee devices with LAN Control enabled.
//
// It binds a UDP socket, broadcasts a scan probe out every usable interface,
// and collects replies until the context deadline elapses. Devices are
// de-duplicated by MAC. A device must be on the same network and have "LAN
// Control" enabled in the Govee Home app to respond.
func Discover(ctx context.Context) ([]Device, error) {
	return scan(ctx, scanTargetAddrs())
}

// Identify asks the device at ip what it is, by sending the scan probe straight
// to it instead of broadcasting. This is how a typed-in address gets its model
// and MAC: the reply is the same one discovery collects. It fails when nothing
// at that address answers, e.g. LAN Control is off or a firewall drops the
// reply.
func Identify(ctx context.Context, ip string) (Device, error) {
	addr := net.ParseIP(ip).To4()
	if addr == nil {
		return Device{}, fmt.Errorf("invalid IPv4 address %q", ip)
	}
	found, err := scan(ctx, []net.IP{addr})
	for _, d := range found {
		// Port 4002 is shared, so another tool's scan can bring in replies
		// from other devices; only this address's own answer counts.
		if net.ParseIP(d.IP).Equal(addr) {
			return d, nil
		}
	}
	if err != nil {
		return Device{}, err
	}
	return Device{}, fmt.Errorf("no Govee device answered at %s", ip)
}

// scan sends the scan probe to each target and collects the devices that
// answer, until the context deadline or a short lull after the last reply.
func scan(ctx context.Context, targets []net.IP) ([]Device, error) {
	// SO_BROADCAST is required to send to broadcast addresses. Setting
	// SO_REUSEADDR lets us share port 4002 with other Govee tools.
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var serr error
		if err := c.Control(func(fd uintptr) {
			serr = setSocketOptions(int(fd))
		}); err != nil {
			return err
		}
		return serr
	}}

	pc, err := lc.ListenPacket(ctx, "udp4", fmt.Sprintf(":%d", ListenPort))
	if err != nil {
		return nil, fmt.Errorf("binding UDP port %d (is Govee Desktop running?): %w", ListenPort, err)
	}
	defer pc.Close()
	conn := pc.(*net.UDPConn)

	probe, err := json.Marshal(scanCommand())
	if err != nil {
		return nil, err
	}
	for _, target := range targets {
		// Non-fatal: an interface may be down or filtered while others work.
		conn.WriteToUDP(probe, &net.UDPAddr{IP: target, Port: ScanPort})
	}

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(3 * time.Second)
	}

	found := make(map[string]Device)
	buf := make([]byte, 4096)
	for {
		if err := ctx.Err(); err != nil {
			break
		}
		// Devices on the same LAN answer within milliseconds, and within
		// milliseconds of each other. Waiting out the full deadline once replies
		// have started just stalls the caller, so settle after a short lull
		// instead; the deadline stays the ceiling for a silent network.
		readBy := deadline
		if len(found) > 0 {
			if lull := time.Now().Add(settleFor); lull.Before(readBy) {
				readBy = lull
			}
		}
		conn.SetReadDeadline(readBy)
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				break
			}
			return devices(found), err
		}

		var reply scanReply
		if err := json.Unmarshal(buf[:n], &reply); err != nil {
			continue // ignore unrelated traffic
		}
		if reply.Msg.Cmd != "scan" || reply.Msg.Data.Device == "" {
			continue
		}

		d := Device{
			MAC:   reply.Msg.Data.Device,
			Model: reply.Msg.Data.SKU,
			IP:    reply.Msg.Data.IP,
			Port:  reply.Msg.Data.DevicePort,
		}
		found[d.MAC] = d
	}

	return devices(found), nil
}

// scanTargetAddrs returns every address a scan probe should be sent to: the
// directed broadcast of each up, non-loopback IPv4 interface, plus the
// well-known multicast and limited-broadcast addresses as a fallback.
//
// Per-interface directed broadcasts (e.g. 192.168.1.255) are what make
// discovery survive VPNs: 255.255.255.255 and multicast follow the default
// route, which a VPN often owns, so they never reach the LAN the device is on.
func scanTargetAddrs() []net.IP {
	var targets []net.IP
	seen := make(map[string]bool)
	add := func(ip net.IP) {
		if ip != nil && !seen[ip.String()] {
			seen[ip.String()] = true
			targets = append(targets, ip)
		}
	}

	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}
			add(directedBroadcast(ipnet))
		}
	}

	for _, s := range scanTargets {
		add(net.ParseIP(s))
	}
	return targets
}

// directedBroadcast computes the broadcast address for an IPv4 network,
// e.g. 192.168.1.207/24 -> 192.168.1.255.
func directedBroadcast(n *net.IPNet) net.IP {
	ip := n.IP.To4()
	if ip == nil {
		return nil
	}
	bcast := make(net.IP, 4)
	for i := 0; i < 4; i++ {
		bcast[i] = ip[i] | ^n.Mask[i]
	}
	return bcast
}

func devices(m map[string]Device) []Device {
	out := make([]Device, 0, len(m))
	for _, d := range m {
		out = append(out, d)
	}
	return out
}
