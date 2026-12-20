package adapter

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"strings"
)

func parsePin(value any) ([sha256.Size]byte, bool) {
	var pin [sha256.Size]byte
	s, ok := value.(string)
	if !ok {
		return pin, false
	}
	s = strings.ReplaceAll(strings.TrimSpace(s), ":", "")
	if len(s) != hex.EncodedLen(len(pin)) {
		return pin, false
	}
	_, err := hex.Decode(pin[:], []byte(s))
	return pin, err == nil
}

// Trust is scoped to this relay connection. Never add a root to the system.
func (s *splitProxy) relayTLS() *tls.Config {
	cfg := &tls.Config{ServerName: s.sni, MinVersion: tls.VersionTLS13}
	if !s.pinned {
		return cfg
	}
	// The built-in leaf name is only a local verification name. Sending it
	// as SNI can cause a sniffing proxy to replace the loopback destination.
	if s.sni == "xtund.invalid" {
		cfg.ServerName = ""
	}
	// VerifyConnection replaces the public CA check with an exact DER pin,
	// then checks validity, name and server usage against the pinned leaf.
	cfg.InsecureSkipVerify = true
	cfg.VerifyConnection = func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errIdentity
		}
		leaf := cs.PeerCertificates[0]
		if sha256.Sum256(leaf.Raw) != s.pin {
			return errIdentity
		}
		roots := x509.NewCertPool()
		roots.AddCert(leaf)
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: s.sni, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err != nil {
			return errIdentity
		}
		return nil
	}
	return cfg
}
