package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// certificateYears is short enough that a lost key is not valid forever.
const certificateYears = 2

var errCertificateUsage = errors.New("use: certificate FOLDER NAME [NAME ...]. It writes web.pem and web.key for these host names")

// certificateCommand creates a self-signed certificate for the web interface.
// Files that exist already get a time stamp in their name and stay.
func certificateCommand(output io.Writer, arguments []string, now time.Time) error {
	if len(arguments) < 2 {
		return errCertificateUsage
	}
	folder, names := arguments[0], arguments[1:]
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return err
	}
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: names[0]}, DNSNames: names,
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(certificateYears, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true} // not a certification authority: whoever trusts it only trusts these names
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	for _, file := range []struct {
		name, label string
		content     []byte
	}{{"web.key", "PRIVATE KEY", private}, {"web.pem", "CERTIFICATE", certificate}} {
		path := filepath.Join(folder, file.name)
		if err := os.Rename(path, path+"."+now.Format("20060102-150405")+".bak"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: file.label, Bytes: file.content}), 0o600); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(output, "%s, valid until %s, SHA-256 %x\n", filepath.Join(folder, "web.pem"), template.NotAfter.Format(time.DateOnly), sha256.Sum256(certificate))
	return err
}
