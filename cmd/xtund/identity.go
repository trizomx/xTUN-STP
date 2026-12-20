package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Publish a complete certificate and key together, without replacing another
// process's identity. An unreadable or malformed file must never rotate the pin.
func createIdentity(path string) error {
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return e
	}
	now := time.Now()
	cert := &x509.Certificate{
		Subject:   pkix.Name{CommonName: "xtund.invalid"},
		DNSNames:  []string{"xtund.invalid"},
		NotBefore: now.Add(-10 * time.Minute), NotAfter: now.AddDate(3, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if e != nil {
		return e
	}
	private, e := x509.MarshalPKCS8PrivateKey(key)
	if e != nil {
		return e
	}
	dir := filepath.Dir(path)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".xtund-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	for _, block := range []*pem.Block{{Type: "CERTIFICATE", Bytes: der}, {Type: "PRIVATE KEY", Bytes: private}} {
		if e = pem.Encode(f, block); e != nil {
			return e
		}
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	e = os.Link(f.Name(), path)
	if errors.Is(e, os.ErrExist) {
		return nil
	}
	return e
}
func identity(path string) (tls.Certificate, error) {
	var zero tls.Certificate
	info, e := os.Lstat(path)
	if errors.Is(e, os.ErrNotExist) {
		if e = createIdentity(path); e != nil {
			return zero, e
		}
		info, e = os.Lstat(path)
	}
	if e != nil {
		return zero, e
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return zero, errors.New("identity must be a private regular file (0600)")
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return zero, e
	}
	pair, e := tls.X509KeyPair(data, data)
	if e != nil {
		return zero, e
	}
	leaf, e := x509.ParseCertificate(pair.Certificate[0])
	if e != nil {
		return zero, e
	}
	if time.Now().Before(leaf.NotBefore) || time.Now().After(leaf.NotAfter) {
		return zero, errors.New("identity outside validity period; check clock or rotate certificate and pin")
	}
	return pair, nil
}
