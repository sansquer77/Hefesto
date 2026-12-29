package notify

import (
	"fmt"
	"net"
	"os"
	"strings"
	"syscall"
)

// AllowLocalTargetsEnv explicitly permits SMTP relays on loopback or link-local
// addresses. These destinations are blocked by default.
const AllowLocalTargetsEnv = "ARTEX_NOTIFY_ALLOW_LOCAL"

func allowLocalTargets() bool {
	v := strings.TrimSpace(os.Getenv(AllowLocalTargetsEnv))
	return v == "1" || strings.EqualFold(v, "true")
}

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

// blockInternalDial is applied at connect time, including after DNS resolution,
// so SMTP cannot connect to loopback or link-local addresses by default.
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
		return fmt.Errorf("cannot parse SMTP target address %q", host)
	}
	if isBlockedDialIP(ip) {
		return fmt.Errorf("refusing SMTP delivery to loopback/link-local address %s (set %s=1 to explicitly allow local SMTP)", ip, AllowLocalTargetsEnv)
	}
	return nil
}
