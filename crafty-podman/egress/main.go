// egress is a transparent HTTPS egress relay for a shared network namespace.
//
// entrypoint.sh redirects outbound TCP 443 and UDP 53 from every process in the
// namespace to this program. The DNS stub answers every A query with 127.0.0.1,
// so applications connect to 127.0.0.1:443, and the relay reads the SNI from the
// TLS ClientHello. It then sends HTTP CONNECT <sni>:443 to squid, so the squid
// dstdomain allowlist applies to real hostnames. Applications never see a proxy.
package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	relayListen  = "127.0.0.1:15001"
	dnsListen    = "127.0.0.1:5353"
	squidAddr    = "10.1.1.65:3128"
	dialTimeout  = 10 * time.Second
	helloTimeout = 10 * time.Second
	answerTTL    = 60
)

// blockedDomains are refused in the relay before any CONNECT reaches squid,
// even if squid's allowlist would permit them. Subdomains are blocked too.
var blockedDomains = []string{
	"craftycontrol.com",
	"google.com",
	"ntp.org",
	"modrinth.com",
	"viaversion.com",
	"papermc.ai",
	"jitpack.io",
	"gitlab.com",
}

func isBlocked(host string) bool {
	for _, d := range blockedDomains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func main() {
	go func() { log.Fatal(serveDNS()) }()
	log.Fatal(serveRelay())
}

func serveRelay() error {
	ln, err := net.Listen("tcp", relayListen)
	if err != nil {
		return err
	}
	log.Printf("relay on %s, squid at %s", relayListen, squidAddr)
	for {
		c, err := ln.Accept()
		if err != nil {
			return err
		}
		go handleConn(c)
	}
}

func handleConn(client net.Conn) {
	defer client.Close()

	client.SetReadDeadline(time.Now().Add(helloTimeout))
	hello, host, err := readClientHello(client)
	if err != nil {
		log.Printf("reject %s: %v", client.RemoteAddr(), err)
		return
	}
	client.SetReadDeadline(time.Time{})

	if isBlocked(host) {
		log.Printf("block %s: explicit denylist", host)
		return
	}

	upstream, err := connectViaSquid(host)
	if err != nil {
		log.Printf("deny %s: %v", host, err)
		return
	}
	defer upstream.Close()

	if _, err := upstream.Write(hello); err != nil {
		log.Printf("write %s: %v", host, err)
		return
	}
	pipe(client, upstream)
}

// readClientHello returns the raw first TLS record (so it can be replayed to
// the upstream) and the SNI host name from it.
func readClientHello(r io.Reader) ([]byte, string, error) {
	header := make([]byte, 5)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, "", err
	}
	if header[0] != 0x16 {
		return nil, "", errors.New("not a TLS handshake record")
	}
	n := int(binary.BigEndian.Uint16(header[3:5]))
	if n > 16384 {
		return nil, "", errors.New("TLS record too large")
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, "", err
	}
	host, err := parseSNI(body)
	if err != nil {
		return nil, "", err
	}
	return append(header, body...), host, nil
}

var errNoSNI = errors.New("ClientHello has no valid SNI")

// parseSNI reads the server_name extension from a handshake record body.
func parseSNI(rec []byte) (string, error) {
	if len(rec) < 4 || rec[0] != 0x01 {
		return "", errors.New("not a ClientHello")
	}
	p := rec[4:]
	// legacy_version(2) + random(32), then session_id, cipher_suites, compression_methods
	if len(p) < 34 {
		return "", errNoSNI
	}
	p = p[34:]
	var ok bool
	for _, lenBytes := range []int{1, 2, 1} {
		if p, ok = skipVector(p, lenBytes); !ok {
			return "", errNoSNI
		}
	}
	if len(p) < 2 {
		return "", errNoSNI
	}
	exts := p[2:]
	for len(exts) >= 4 {
		typ := binary.BigEndian.Uint16(exts[0:2])
		l := int(binary.BigEndian.Uint16(exts[2:4]))
		if len(exts) < 4+l {
			return "", errNoSNI
		}
		data := exts[4 : 4+l]
		exts = exts[4+l:]
		if typ != 0 {
			continue
		}
		// server_name_list: list_length(2), then name_type(1), name_length(2), name
		if len(data) < 5 {
			return "", errNoSNI
		}
		list := data[2:]
		if list[0] != 0 {
			return "", errNoSNI
		}
		nl := int(binary.BigEndian.Uint16(list[1:3]))
		if len(list) < 3+nl {
			return "", errNoSNI
		}
		return validHost(string(list[3 : 3+nl]))
	}
	return "", errNoSNI
}

func skipVector(p []byte, lenBytes int) ([]byte, bool) {
	if len(p) < lenBytes {
		return nil, false
	}
	n := int(p[0])
	if lenBytes == 2 {
		n = int(binary.BigEndian.Uint16(p[:2]))
	}
	p = p[lenBytes:]
	if len(p) < n {
		return nil, false
	}
	return p[n:], true
}

func validHost(h string) (string, error) {
	h = strings.ToLower(h)
	if h == "" || len(h) > 253 || strings.HasPrefix(h, ".") || strings.HasSuffix(h, ".") {
		return "", errNoSNI
	}
	for _, c := range h {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-') {
			return "", fmt.Errorf("invalid SNI %q", h)
		}
	}
	return h, nil
}

// connectViaSquid opens a CONNECT tunnel to host:443. The connection is returned
// only after squid replies 200, so nothing is sent before the allowlist decides.
func connectViaSquid(host string) (net.Conn, error) {
	c, err := net.DialTimeout("tcp", squidAddr, dialTimeout)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(c, "CONNECT %s:443 HTTP/1.1\r\nHost: %s:443\r\n\r\n", host, host)

	br := bufio.NewReader(c)
	status, err := br.ReadString('\n')
	if err != nil {
		c.Close()
		return nil, err
	}
	fields := strings.Fields(status)
	if len(fields) < 2 || fields[1] != "200" {
		c.Close()
		return nil, fmt.Errorf("squid replied %q", strings.TrimSpace(status))
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			c.Close()
			return nil, err
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	if br.Buffered() > 0 {
		c.Close()
		return nil, errors.New("unexpected data after CONNECT response")
	}
	return c, nil
}

func pipe(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		io.Copy(b, a)
		closeWrite(b)
	}()
	go func() {
		defer wg.Done()
		io.Copy(a, b)
		closeWrite(a)
	}()
	wg.Wait()
}

func closeWrite(c net.Conn) {
	if tc, ok := c.(*net.TCPConn); ok {
		tc.CloseWrite()
	}
}

func serveDNS() error {
	pc, err := net.ListenPacket("udp", dnsListen)
	if err != nil {
		return err
	}
	log.Printf("dns stub on %s", dnsListen)
	buf := make([]byte, 512)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			return err
		}
		resp, name, err := answerQuery(buf[:n])
		if err != nil {
			continue
		}
		log.Printf("dns %s", name)
		pc.WriteTo(resp, addr)
	}
}

// answerQuery answers A queries with 127.0.0.1 and everything else with NODATA.
func answerQuery(q []byte) ([]byte, string, error) {
	if len(q) < 17 {
		return nil, "", errors.New("short query")
	}
	flags := binary.BigEndian.Uint16(q[2:4])
	if flags&0x8000 != 0 || (flags>>11)&0xf != 0 {
		return nil, "", errors.New("not a standard query")
	}
	if binary.BigEndian.Uint16(q[4:6]) != 1 {
		return nil, "", errors.New("expected one question")
	}

	var labels []string
	p := 12
	for {
		if p >= len(q) || q[p]&0xc0 != 0 {
			return nil, "", errors.New("bad question name")
		}
		l := int(q[p])
		p++
		if l == 0 {
			break
		}
		if p+l > len(q) {
			return nil, "", errors.New("bad question label")
		}
		labels = append(labels, string(q[p:p+l]))
		p += l
	}
	if p+4 > len(q) {
		return nil, "", errors.New("short question")
	}
	qtype := binary.BigEndian.Uint16(q[p : p+2])
	end := p + 4
	name := strings.Join(labels, ".")

	resp := make([]byte, 0, end+16)
	resp = append(resp, q[0:2]...)
	resp = binary.BigEndian.AppendUint16(resp, 0x8000|(flags&0x0100)|0x0080)
	resp = binary.BigEndian.AppendUint16(resp, 1)
	if qtype == 1 {
		resp = binary.BigEndian.AppendUint16(resp, 1)
	} else {
		resp = binary.BigEndian.AppendUint16(resp, 0)
	}
	resp = append(resp, 0, 0, 0, 0)
	resp = append(resp, q[12:end]...)
	if qtype == 1 {
		resp = append(resp, 0xc0, 0x0c)
		resp = binary.BigEndian.AppendUint16(resp, 1)
		resp = binary.BigEndian.AppendUint16(resp, 1)
		resp = binary.BigEndian.AppendUint32(resp, answerTTL)
		resp = binary.BigEndian.AppendUint16(resp, 4)
		resp = append(resp, 127, 0, 0, 1)
	}
	return resp, name, nil
}
