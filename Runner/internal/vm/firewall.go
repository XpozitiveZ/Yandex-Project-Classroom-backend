package vm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

type networkPolicy struct {
	table, pair, nat string
	attempted        bool
}

func (p *networkPolicy) apply(ctx context.Context, command commandFunc) error {
	var wan, local []string
	if p.nat != "" {
		defaults, err := readRoutes(ctx, command, "default")
		if err != nil {
			return err
		}
		for _, route := range defaults {
			if route.Device != "" && route.Device != p.pair && route.Device != p.nat {
				wan = append(wan, fmt.Sprintf("%q", route.Device))
			}
		}
		if len(wan) == 0 {
			return errors.New("NAT requires a host IPv4 default route")
		}
		connected, err := readRoutes(ctx, command, "scope", "link")
		if err != nil {
			return err
		}
		for _, route := range connected {
			if subnet, err := netip.ParsePrefix(route.Destination); err == nil && subnet.Bits() > 0 {
				local = append(local, subnet.Masked().String())
			}
		}
	}
	p.attempted = true
	_, err := command(ctx, strings.NewReader(p.rules(wan, local)), "nft", "-f", "-")
	return err
}

type ipRoute struct {
	Destination string `json:"dst"`
	Device      string `json:"dev"`
}

func readRoutes(ctx context.Context, command commandFunc, filter ...string) ([]ipRoute, error) {
	out, err := command(ctx, nil, "ip", append([]string{"-j", "-4", "route", "show"}, filter...)...)
	if err != nil {
		return nil, err
	}
	var routes []ipRoute
	err = json.Unmarshal([]byte(out), &routes)
	return routes, err
}

func (p *networkPolicy) rules(wan, local []string) string {
	var rules strings.Builder
	fmt.Fprintf(&rules, "table inet %s {\n chain input {\n  type filter hook input priority -5; policy accept;\n", p.table)
	for _, bridge := range []string{p.pair, p.nat} {
		if bridge == "" {
			continue
		}
		fmt.Fprintf(&rules, "  iifname %q ct state established,related accept\n", bridge)
		fmt.Fprintf(&rules, "  iifname %q ip protocol udp udp sport 68 udp dport 67 accept\n", bridge)
		if bridge == p.nat {
			fmt.Fprintf(&rules, "  iifname %q ip daddr 192.168.244.1 udp dport 53 accept\n", bridge)
			fmt.Fprintf(&rules, "  iifname %q ip daddr 192.168.244.1 tcp dport 53 accept\n", bridge)
		}
		fmt.Fprintf(&rules, "  iifname %q drop\n", bridge)
	}
	rules.WriteString(" }\n chain forward {\n  type filter hook forward priority -5; policy accept;\n")
	fmt.Fprintf(&rules, "  iifname %q oifname != %q drop\n  oifname %q iifname != %q drop\n", p.pair, p.pair, p.pair, p.pair)
	if p.nat != "" {
		fmt.Fprintf(&rules, "  iifname %q oifname %q drop\n", p.nat, p.nat)
		fmt.Fprintf(&rules, "  iifname %q meta nfproto != ipv4 drop\n", p.nat)
		fmt.Fprintf(&rules, "  iifname %q ip saddr != 192.168.244.0/24 drop\n", p.nat)
		blocked := []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/3"}
		for _, prefix := range append(blocked, local...) {
			fmt.Fprintf(&rules, "  iifname %q ip daddr %s drop\n", p.nat, prefix)
		}
		fmt.Fprintf(&rules, "  iifname %q oifname != { %s } drop\n", p.nat, strings.Join(wan, ", "))
		fmt.Fprintf(&rules, "  oifname %q ct state != { established, related } drop\n", p.nat)
	}
	rules.WriteString(" }\n}\n")
	return rules.String()
}

func (p *networkPolicy) remove(ctx context.Context, command commandFunc) error {
	if !p.attempted {
		return nil
	}
	tables, err := command(ctx, nil, "nft", "list", "tables")
	if err != nil || !containsLine(tables, "table inet "+p.table) {
		return err
	}
	_, err = command(ctx, nil, "nft", "delete", "table", "inet", p.table)
	return err
}
