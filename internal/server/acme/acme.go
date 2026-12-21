package acme

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/caddyserver/certmagic"
)

type HostAllowFunc func(ctx context.Context, hostname string) (bool, error)

// Manager wraps CertMagic for automated On-Demand HTTPS certificate provisioning.
type Manager struct {
	cfg *certmagic.Config
	am  *certmagic.ACMEIssuer
}

func New(dataDir, email string, allowFn HostAllowFunc) *Manager {
	certmagic.Default.Storage = &certmagic.FileStorage{Path: filepath.Join(dataDir, "acme")}
	certmagic.DefaultACME.Email = strings.TrimSpace(email)
	certmagic.DefaultACME.Agreed = true

	cache := certmagic.NewCache(certmagic.CacheOptions{
		GetConfigForCert: func(_ certmagic.Certificate) (*certmagic.Config, error) {
			return certmagic.NewDefault(), nil
		},
	})
	cfg := certmagic.New(cache, certmagic.Config{
		Storage: certmagic.Default.Storage,
		OnDemand: &certmagic.OnDemandConfig{
			DecisionFunc: func(ctx context.Context, name string) error {
				allowed, err := allowFn(ctx, name)
				if err != nil {
					return err
				}
				if !allowed {
					return fmt.Errorf("hostname %q is not registered on any active route", name)
				}
				return nil
			},
		},
	})
	am := certmagic.NewACMEIssuer(cfg, certmagic.ACMEIssuer{
		CA:     certmagic.LetsEncryptProductionCA,
		Email:  strings.TrimSpace(email),
		Agreed: true,
	})
	cfg.Issuers = []certmagic.Issuer{am}
	return &Manager{cfg: cfg, am: am}
}

func (m *Manager) TLSConfig() *tls.Config {
	tlsCfg := m.cfg.TLSConfig()
	tlsCfg.MinVersion = tls.VersionTLS13
	tlsCfg.NextProtos = []string{"h2", "http/1.1", "acme-tls/1"}
	return tlsCfg
}

func (m *Manager) HTTPChallengeHandler(fallback http.Handler) http.Handler {
	return m.am.HTTPChallengeHandler(fallback)
}
