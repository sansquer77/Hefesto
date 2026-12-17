package notify

import (
	"fmt"
	"net"
	"os"
	"strings"
	"syscall"
)

// AllowLocalTargetsEnv is an explicit opt-in for local SMTP relays. Delivery
// rejects loopback, link-local, unspecified and multicast addresses by default.
const AllowLocalTargetsEnv = "HEFESTO_NOTIFY_ALLOW_LOCAL"

func allowLocalTargets() bool {
	v := strings.TrimSpace(os.Getenv(AllowLocalTargetsEnv))
	return v == "1" || strings.EqualFold(v, "true")
}

// isBlockedDialIP identifies address classes that must not be contacted by a
// notification channel unless the operator explicitly opts in. RFC1918 ranges
// remain allowed for private SMTP relays.
func isBlockedDialIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	return ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

// blockInternalDial is the final egress check, applied when the SMTP socket is
// opened. It covers DNS resolution/rebinding and prevents direct access to
// loopback or cloud-metadata addresses.
func blockInternalDial(_, address string, _ syscall.RawConn) error {
	if allowLocalTargets() {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("cannot parse target address %q", host)
	}
	if isBlockedDialIP(ip) {
		return fmt.Errorf("refusing to deliver to loopback/link-local address %s (if you really need to deliver to a local service, set %s=1)", ip, AllowLocalTargetsEnv)
	}
	return nil
}
