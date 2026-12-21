package main

import (
	"crypto/tls"
	"encoding/binary"
	"net"
	"strings"
	"testing"
)

func TestReadClientHelloSNI(t *testing.T) {
	cli, srv := net.Pipe()
	go func() {
		tls.Client(cli, &tls.Config{ServerName: "launcher.mojang.com", InsecureSkipVerify: true}).Handshake()
		cli.Close()
	}()
	defer srv.Close()

	raw, host, err := readClientHello(srv)
	if err != nil {
		t.Fatalf("readClientHello: %v", err)
	}
	if host != "launcher.mojang.com" {
		t.Fatalf("host = %q", host)
	}
	if raw[0] != 0x16 || len(raw) != 5+int(binary.BigEndian.Uint16(raw[3:5])) {
		t.Fatalf("raw record is not a complete TLS record")
	}
}

func TestReadClientHelloRejectsPlainHTTP(t *testing.T) {
	if _, _, err := readClientHello(strings.NewReader("GET / HTTP/1.1\r\n\r\n")); err == nil {
		t.Fatal("expected error for non-TLS input")
	}
}

func TestValidHost(t *testing.T) {
	for _, bad := range []string{"", ".", "a/b", "exa mple.com", "bad_name.com"} {
		if _, err := validHost(bad); err == nil {
			t.Errorf("validHost(%q) accepted", bad)
		}
	}
	if h, err := validHost("Example.ORG"); err != nil || h != "example.org" {
		t.Errorf("validHost = %q, %v", h, err)
	}
}

func TestIsBlocked(t *testing.T) {
	for _, h := range []string{"craftycontrol.com", "www.craftycontrol.com", "a.b.craftycontrol.com"} {
		if !isBlocked(h) {
			t.Errorf("isBlocked(%q) = false, want true", h)
		}
	}
	for _, h := range []string{"google.com", "www.google.com", "pool.ntp.org", "cdn.modrinth.com", "repo.viaversion.com", "api.papermc.ai", "jitpack.io", "gitlab.com", "registry.gitlab.com"} {
		if !isBlocked(h) {
			t.Errorf("isBlocked(%q) = false, want true", h)
		}
	}
	for _, h := range []string{"notcraftycontrol.com", "craftycontrol.com.evil.org", "launcher.mojang.com", "notgoogle.com"} {
		if isBlocked(h) {
			t.Errorf("isBlocked(%q) = true, want false", h)
		}
	}
}

func TestAnswerQueryA(t *testing.T) {
	q := buildQuery(0x1234, 1)
	resp, name, err := answerQuery(q)
	if err != nil {
		t.Fatal(err)
	}
	if name != "www.example.org" {
		t.Fatalf("name = %q", name)
	}
	if binary.BigEndian.Uint16(resp[0:2]) != 0x1234 {
		t.Fatal("id not echoed")
	}
	if an := binary.BigEndian.Uint16(resp[6:8]); an != 1 {
		t.Fatalf("ancount = %d", an)
	}
	if got := net.IP(resp[len(resp)-4:]).String(); got != "127.0.0.1" {
		t.Fatalf("answer = %s", got)
	}
}

func TestAnswerQueryAAAAIsNoData(t *testing.T) {
	resp, _, err := answerQuery(buildQuery(0x4321, 28))
	if err != nil {
		t.Fatal(err)
	}
	if an := binary.BigEndian.Uint16(resp[6:8]); an != 0 {
		t.Fatalf("ancount = %d, want 0", an)
	}
}

func buildQuery(id uint16, qtype uint16) []byte {
	q := binary.BigEndian.AppendUint16(nil, id)
	q = binary.BigEndian.AppendUint16(q, 0x0100)
	q = binary.BigEndian.AppendUint16(q, 1)
	q = append(q, 0, 0, 0, 0, 0, 0)
	q = append(q, 3, 'w', 'w', 'w', 7, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 3, 'o', 'r', 'g', 0)
	q = binary.BigEndian.AppendUint16(q, qtype)
	q = binary.BigEndian.AppendUint16(q, 1)
	return q
}
