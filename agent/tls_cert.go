package main

import (
	"crypto/tls"
	"log"
	"os"
	"sync"
)

// reloadingCert serves the TLS certificate chain from disk and transparently
// picks up replacements, so an external ACME renewal (which overwrites the PEM
// files) takes effect on the next handshake without restarting the agent.
//
// The first load must succeed. If a later reload fails (e.g. the renewal wrote
// only one of the two files yet), the previous certificate keeps being served
// and the reload is retried on a following handshake.
type reloadingCert struct {
	certFile string
	keyFile  string

	mu      sync.Mutex
	cert    *tls.Certificate
	certMod int64
	keyMod  int64
}

func newReloadingCert(certFile, keyFile string) (*reloadingCert, error) {
	rc := &reloadingCert{certFile: certFile, keyFile: keyFile}
	if err := rc.reload(true); err != nil {
		return nil, err
	}
	return rc, nil
}

// fileStamp is a cheap change detector built from mtime and size.
func fileStamp(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.ModTime().UnixNano() + st.Size()
}

func (rc *reloadingCert) reload(force bool) error {
	certStamp := fileStamp(rc.certFile)
	keyStamp := fileStamp(rc.keyFile)
	if !force && rc.cert != nil && certStamp == rc.certMod && keyStamp == rc.keyMod {
		return nil
	}
	pair, err := tls.LoadX509KeyPair(rc.certFile, rc.keyFile)
	if err != nil {
		return err
	}
	rc.cert = &pair
	rc.certMod = certStamp
	rc.keyMod = keyStamp
	return nil
}

// GetCertificate implements tls.Config.GetCertificate.
func (rc *reloadingCert) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if err := rc.reload(false); err != nil {
		if rc.cert == nil {
			return nil, err
		}
		log.Printf("tls: keeping previous certificate, reload failed: %v", err)
	}
	return rc.cert, nil
}
