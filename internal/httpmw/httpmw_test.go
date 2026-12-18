package httpmw

import "testing"

func TestClientAddress(t *testing.T) {
	cases := []struct {
		name   string
		peer   string
		header []string
		hops   int
		want   string
	}{
		{"no hops uses the peer", "10.0.0.9:4000", []string{"203.0.113.7"}, 0, "10.0.0.9"},
		{"one hop takes the last entry", "10.0.0.9:4000", []string{"198.51.100.1, 203.0.113.7"}, 1, "203.0.113.7"},
		{"client-supplied entries are ignored", "10.0.0.9:4000", []string{"1.1.1.1, 2.2.2.2, 203.0.113.7"}, 1, "203.0.113.7"},
		{"two hops takes the second from the right", "10.0.0.9:4000", []string{"203.0.113.7, 10.1.1.1"}, 2, "203.0.113.7"},
		{"entries across header lines count in order", "10.0.0.9:4000", []string{"198.51.100.1", "203.0.113.7"}, 1, "203.0.113.7"},
		{"too few entries fall back to the peer", "10.0.0.9:4000", []string{"203.0.113.7"}, 2, "10.0.0.9"},
		{"missing header falls back to the peer", "10.0.0.9:4000", nil, 1, "10.0.0.9"},
		{"invalid entry falls back to the peer", "10.0.0.9:4000", []string{"not-an-ip"}, 1, "10.0.0.9"},
		{"ipv6 entry", "10.0.0.9:4000", []string{"2001:db8::1"}, 1, "2001:db8::1"},
		{"peer without a port", "10.0.0.9", nil, 0, "10.0.0.9"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClientAddress(tc.peer, tc.header, tc.hops); got != tc.want {
				t.Fatalf("ClientAddress = %q, want %q", got, tc.want)
			}
		})
	}
}
