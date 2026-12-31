package main

import (
	"crypto/tls"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCertificateCommand(t *testing.T) {
	folder := t.TempDir()
	now := time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	for range 2 {
		if err := certificateCommand(io.Discard, []string{folder, "srv01.surrwerk.local", "localhost"}, now); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Minute)
	}
	pair, err := tls.LoadX509KeyPair(filepath.Join(folder, "web.pem"), filepath.Join(folder, "web.key"))
	if err != nil {
		t.Fatal(err)
	}
	if err := pair.Leaf.VerifyHostname("localhost"); err != nil {
		t.Error(err)
	}
	if pair.Leaf.IsCA || !pair.Leaf.NotAfter.After(now.AddDate(1, 11, 0)) {
		t.Errorf("wrong properties: CA %v, until %v", pair.Leaf.IsCA, pair.Leaf.NotAfter)
	}
	if files, err := os.ReadDir(folder); err != nil || len(files) != 4 {
		t.Errorf("the earlier files were not kept: %v, %v", files, err)
	}
	if err := certificateCommand(io.Discard, []string{folder}, now); err == nil {
		t.Error("a certificate without a name was accepted")
	}
}
