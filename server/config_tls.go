package server

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"

	"github.com/kovey/kom"
)

func loadTLSConfig() (*tls.Config, error) {
	if !envBool(kom.SERV_TLS_OPEN, false) {
		return nil, nil
	}

	certPath := envStr(envTLSCert, "")
	keyPath := envStr(envTLSKey, "")
	if certPath == "" || keyPath == "" {
		return nil, fmt.Errorf("%s and %s are required when %s is enabled", envTLSCert, envTLSKey, kom.SERV_TLS_OPEN)
	}

	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, fmt.Errorf("load tls key pair: %w", err)
	}

	cfg := &tls.Config{
		Certificates: []tls.Certificate{pair},
		MinVersion:   tls.VersionTLS12,
	}

	clientAuth := envBool(envTLSClientAuth, false)
	caPath := envStr(envTLSCA, "")
	if clientAuth && caPath == "" {
		return nil, fmt.Errorf("%s is required when %s is enabled", envTLSCA, envTLSClientAuth)
	}
	if caPath != "" {
		pool, err := loadCertPool(caPath)
		if err != nil {
			return nil, err
		}
		cfg.ClientCAs = pool
	}
	if clientAuth {
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	}

	return cfg, nil
}

func loadCertPool(caPath string) (*x509.CertPool, error) {
	pemData, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read ca file[%s]: %w", caPath, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemData) {
		return nil, fmt.Errorf("append ca file[%s]: invalid PEM", caPath)
	}
	return pool, nil
}
