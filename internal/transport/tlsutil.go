package transport

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
)

func cloneTLSConfigWithALPN(base *tls.Config) *tls.Config {
	var cfg *tls.Config
	if base != nil {
		cfg = base.Clone()
	} else {
		cfg = &tls.Config{}
	}
	cfg.MinVersion = tls.VersionTLS13
	cfg.NextProtos = []string{protocol.ALPN}
	return cfg
}

// LoadOrGenerateSelfSigned loads a persisted ECDSA certificate pair from dir,
// or creates a new 10-year self-signed certificate and returns its SHA-256 fingerprint.
func LoadOrGenerateSelfSigned(certPath, keyPath string, hosts ...string) (tls.Certificate, string, error) {
	if certPath != "" && keyPath != "" {
		if cert, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
			fp, err := CertFingerprint(cert)
			return cert, fp, err
		}
	}
	return RegenerateSelfSigned(certPath, keyPath, hosts...)
}

// RegenerateSelfSigned creates a fresh 10-year ECDSA self-signed certificate pair,
// persists it to certPath/keyPath when provided, and returns its SHA-256 fingerprint.
func RegenerateSelfSigned(certPath, keyPath string, hosts ...string) (tls.Certificate, string, error) {

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("generate ecdsa key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("generate serial: %w", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			Organization: []string{"Qingzhou Tunnel"},
			CommonName:   "qingzhou-tunnel",
		},
		NotBefore:             time.Now().Add(-1 * time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		DNSNames:              []string{"localhost", "qingzhou-tunnel"},
	}
	for _, h := range hosts {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("create certificate: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBytes, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("marshal key: %w", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})

	if certPath != "" && keyPath != "" {
		if err := os.MkdirAll(filepath.Dir(certPath), 0o700); err == nil {
			_ = os.WriteFile(certPath, certPEM, 0o600)
			_ = os.WriteFile(keyPath, keyPEM, 0o600)
		}
	}

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("parse generated keypair: %w", err)
	}
	fp, err := CertFingerprint(cert)
	return cert, fp, err
}

// CertFingerprint returns the lowercase hex SHA-256 fingerprint of the leaf certificate.
func CertFingerprint(cert tls.Certificate) (string, error) {
	if len(cert.Certificate) == 0 {
		return "", fmt.Errorf("empty certificate chain")
	}
	sum := sha256.Sum256(cert.Certificate[0])
	return hex.EncodeToString(sum[:]), nil
}

// ClientTLSConfig builds a client tls.Config supporting either system CAs,
// insecure skip-verify, or SHA-256 certificate fingerprint pinning.
func ClientTLSConfig(serverName string, insecure bool, pinnedFingerprint string) *tls.Config {
	pin := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(pinnedFingerprint), ":", ""))
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS13,
		ServerName: serverName,
		NextProtos: []string{protocol.ALPN},
	}
	if pin != "" {
		cfg.InsecureSkipVerify = true
		cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return fmt.Errorf("server presented no certificates")
			}
			sum := sha256.Sum256(rawCerts[0])
			got := hex.EncodeToString(sum[:])
			if got != pin {
				return fmt.Errorf("server fingerprint mismatch: got %s, want %s", got, pin)
			}
			return nil
		}
		return cfg
	}
	if insecure {
		cfg.InsecureSkipVerify = true
	}
	return cfg
}
