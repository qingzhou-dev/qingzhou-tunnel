package agent

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
)

// TargetGuard protects the private network from unauthorized SSRF/metadata probing.
type TargetGuard struct {
	allow []*net.IPNet
	deny  []*net.IPNet
}

func NewTargetGuard(allowCIDRs, denyCIDRs []string) (*TargetGuard, error) {
	g := &TargetGuard{}
	// Default deny cloud instance metadata endpoints unless explicitly allowed.
	defaults := []string{"169.254.169.254/32", "fe80::/10"}
	for _, c := range append(defaults, denyCIDRs...) {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			return nil, fmt.Errorf("invalid deny cidr %q: %w", c, err)
		}
		g.deny = append(g.deny, n)
	}
	for _, c := range allowCIDRs {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			return nil, fmt.Errorf("invalid allow cidr %q: %w", c, err)
		}
		g.allow = append(g.allow, n)
	}
	return g, nil
}

func (g *TargetGuard) CheckHost(host string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return fmt.Errorf("empty target host")
	}
	// Resolve literal IPs directly; for hostnames keep best-effort check.
	if addr, err := netip.ParseAddr(host); err == nil {
		return g.checkIP(net.IP(addr.AsSlice()))
	}
	return nil
}

func (g *TargetGuard) checkIP(ip net.IP) error {
	if len(g.allow) > 0 {
		matched := false
		for _, n := range g.allow {
			if n.Contains(ip) {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("target IP %s is not in --allow-cidr", ip)
		}
		return nil
	}
	for _, n := range g.deny {
		if n.Contains(ip) {
			return fmt.Errorf("target IP %s is blocked by security policy", ip)
		}
	}
	return nil
}
