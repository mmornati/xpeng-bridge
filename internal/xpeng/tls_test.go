package xpeng

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type ca struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func newCA(t *testing.T) ca {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test ca"}, NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return ca{c, key}
}

func (c ca) issue(t *testing.T, cn string, sans ...string) (certPEM, keyPEM []byte) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: cn}, DNSNames: sans, NotAfter: time.Now().Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, c.cert, &key.PublicKey, c.key)
	if err != nil {
		t.Fatal(err)
	}
	sec1, _ := x509.MarshalECPrivateKey(key) // SEC1, the format of the app's key
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: sec1})
}

func TestTLSConfig(t *testing.T) {
	good, evil := newCA(t), newCA(t)
	dir := t.TempDir()
	cert, key := good.issue(t, "app")
	for n, b := range map[string][]byte{"client-cert-0.pem": cert, "client-key.pem": key, "ca-chain.crt": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: good.cert.Raw})} {
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := TLSConfig(dir, "broker.test")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		by   ca
		cn   string
		sans []string
		ok   bool
	}{
		{"common name only", good, "broker.test", nil, true},
		{"san", good, "x", []string{"broker.test"}, true},
		{"san wins over common name", good, "broker.test", []string{"other.test"}, false},
		{"wrong host", good, "other.test", nil, false},
		{"unknown authority", evil, "broker.test", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, k := tc.by.issue(t, tc.cn, tc.sans...)
			pair, _ := tls.X509KeyPair(c, k)
			clients := x509.NewCertPool()
			clients.AddCert(good.cert)
			a, b := net.Pipe()
			defer a.Close()
			defer b.Close()
			srv := tls.Server(b, &tls.Config{Certificates: []tls.Certificate{pair}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: clients, MaxVersion: tls.VersionTLS12})
			done := make(chan error, 1)
			go func() { done <- srv.Handshake() }()
			err := tls.Client(a, cfg).Handshake()
			if (err == nil) != tc.ok {
				t.Fatalf("handshake error = %v, want ok = %v", err, tc.ok)
			}
			if tc.ok && <-done != nil {
				t.Fatal("server refused the client certificate")
			}
		})
	}
}
