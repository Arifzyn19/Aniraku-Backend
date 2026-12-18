package netguard

import (
	"context"
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"
)

// TestIsPublicIPRejectsReservedRanges covers the v4 ranges Go does not
// classify: an allowed proxy target here would be a non-routable or
// protocol-assignment address reachable only from inside a network.
func TestIsPublicIPRejectsReservedRanges(t *testing.T) {
	blocked := []string{
		"192.0.0.1",    // IETF protocol assignments
		"192.0.2.1",    // TEST-NET-1
		"198.51.100.9", // TEST-NET-2
		"203.0.113.5",  // TEST-NET-3
		"198.18.0.1",   // benchmarking
		"198.19.255.254",
		"192.88.99.1", // deprecated 6to4 relay anycast
	}
	for _, s := range blocked {
		if IsPublicIP(net.ParseIP(s)) {
			t.Errorf("IsPublicIP(%s) = true, want blocked", s)
		}
	}
	// Neighbours of the blocked ranges stay public: the guard is exact, not
	// a blanket first-octet rule.
	for _, s := range []string{"192.0.1.1", "198.20.0.1", "203.0.114.5", "198.17.0.1"} {
		if !IsPublicIP(net.ParseIP(s)) {
			t.Errorf("IsPublicIP(%s) = false, want public", s)
		}
	}
}

// TestIsPublicIPUnwrapsEmbeddedIPv4 covers the encodings that hide a private
// address inside a v6 literal.
func TestIsPublicIPUnwrapsEmbeddedIPv4(t *testing.T) {
	cases := []struct {
		ip     string
		public bool
	}{
		{"::127.0.0.1", false},        // deprecated IPv4-compatible ::/96
		{"::10.0.0.1", false},         // same, RFC1918
		{"::8.8.8.8", true},           // same, public
		{"2002:7f00:1::1", false},     // 6to4 wrapping 127.0.0.1
		{"2002:a00:1::1", false},      // 6to4 wrapping 10.0.0.1
		{"2002:808:808::1", true},     // 6to4 wrapping 8.8.8.8
		{"2001:0:db8::1", false},      // Teredo block
		{"64:ff9b::127.0.0.1", false}, // NAT64 wrapping loopback
	}
	for _, c := range cases {
		ip := net.ParseIP(c.ip)
		if ip == nil {
			t.Fatalf("ParseIP(%q) failed", c.ip)
		}
		if got := IsPublicIP(ip); got != c.public {
			t.Errorf("IsPublicIP(%s) = %v, want %v", c.ip, got, c.public)
		}
	}
}

// fakeDNSAnswer is the address the in-process DNS responder returns for every
// A query. Rebinding is exactly this shape: a public-looking name that
// resolves to a private address at dial time.
var fakeDNSAnswer = net.IPv4(127, 0, 0, 1)

// startFakeDNS serves a minimal UDP DNS responder on loopback. It answers A
// with fakeDNSAnswer and returns an empty NOERROR for AAAA, which is all the
// Go resolver needs to complete a lookup.
func startFakeDNS(t *testing.T) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("dns listen: %v", err)
	}
	t.Cleanup(func() { pc.Close() })

	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 12 {
				continue
			}
			// Header + question: copy through the end of the qtype/qclass.
			questionLen := 0
			for i := 12; i < n; i++ {
				if buf[i] == 0 {
					questionLen = i + 1 + 4
					break
				}
			}
			if questionLen == 0 || questionLen > n {
				continue
			}
			qtype := binary.BigEndian.Uint16(buf[questionLen-4 : questionLen-2])

			resp := make([]byte, questionLen)
			copy(resp, buf[:questionLen])
			resp[2] = 0x81                           // QR=1, RD=1
			resp[3] = 0x80                           // RA=1, RCODE=0
			binary.BigEndian.PutUint16(resp[6:8], 1) // ANCOUNT
			if qtype != 1 {
				binary.BigEndian.PutUint16(resp[6:8], 0) // no AAAA answers
			} else {
				answer := []byte{
					0xC0, 0x0C, // compression pointer to the question name
					0x00, 0x01, // A
					0x00, 0x01, // IN
					0x00, 0x00, 0x00, 0x3C, // TTL 60
					0x00, 0x04, // RDLENGTH
					0, 0, 0, 0,
				}
				copy(answer[12:], fakeDNSAnswer.To4())
				resp = append(resp, answer...)
			}
			_, _ = pc.WriteTo(resp, addr)
		}
	}()
	return pc.LocalAddr().String()
}

// TestGuardedDialerBlocksDNSRebinding proves the guard runs after DNS
// resolution: a name that answers with a private address is blocked even
// though the hostname itself carries no marker the pre-dial check could see.
func TestGuardedDialerBlocksDNSRebinding(t *testing.T) {
	dnsAddr := startFakeDNS(t)
	// A custom resolver must not be steered by the process env; the fake
	// server is the only source of answers here.
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "udp", dnsAddr)
		},
	}

	const name = "rebinding.example."

	// Control: the fake responder really does resolve the name to loopback.
	addrs, err := resolver.LookupHost(context.Background(), name)
	if err != nil {
		t.Fatalf("fake dns lookup: %v", err)
	}
	if len(addrs) == 0 || addrs[0] != fakeDNSAnswer.String() {
		t.Fatalf("fake dns returned %v, want %s", addrs, fakeDNSAnswer)
	}

	// Same resolver behind the guard: the dial must fail on the resolved IP.
	// Control is used directly (not the env-aware wrapper) so the test cannot
	// be neutered by ANIRAKU_ALLOW_PRIVATE_EGRESS.
	dialer := &net.Dialer{Resolver: resolver, Control: Control, Timeout: 2 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := dialer.DialContext(ctx, "tcp", name+":80")
	if err == nil {
		conn.Close()
		t.Fatal("dial through the guard succeeded, want a blocked non-public address")
	}
	if !strings.Contains(err.Error(), "blocked non-public address") {
		t.Fatalf("dial error = %v, want the SSRF guard refusal", err)
	}
}
