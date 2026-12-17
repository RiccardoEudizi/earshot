package models

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var zeroTime = time.Unix(0, 0)

func TestEnsureDownloadsAndResumes(t *testing.T) {
	body := bytes.Repeat([]byte("earshot "), 2000)
	sum := sha256.Sum256(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "blob", zeroTime, bytes.NewReader(body))
	}))
	defer srv.Close()

	dir := t.TempDir()
	// Half the file is already there, as a canceled earlier run left it.
	if err := os.WriteFile(filepath.Join(dir, "blob.bin.part"), body[:len(body)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	d := &Downloader{Root: dir, Client: srv.Client(), Files: []File{{
		Name: "blob.bin", URL: srv.URL, Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:]),
	}}}
	if d.Ready() {
		t.Fatal("ready before the download")
	}
	var lastDone, lastTotal int64
	if err := d.Ensure(context.Background(), func(_ string, done, total int64) {
		lastDone, lastTotal = done, total
	}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "blob.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded %d bytes, want %d", len(got), len(body))
	}
	if !d.Ready() {
		t.Fatal("not ready after the download")
	}
	if lastDone != lastTotal || lastTotal != int64(len(body)) {
		t.Fatalf("progress %d/%d, want %d/%d", lastDone, lastTotal, len(body), len(body))
	}
}

func TestEnsureRejectsBadChecksum(t *testing.T) {
	body := []byte("not the model you are looking for")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "blob", zeroTime, bytes.NewReader(body))
	}))
	defer srv.Close()
	dir := t.TempDir()
	d := &Downloader{Root: dir, Client: srv.Client(), Files: []File{{
		Name: "blob.bin", URL: srv.URL, Size: int64(len(body)),
		SHA256: "0000000000000000000000000000000000000000000000000000000000000000",
	}}}
	if err := d.Ensure(context.Background(), nil); err == nil {
		t.Fatal("accepted a bad checksum")
	}
	if _, err := os.Stat(filepath.Join(dir, "blob.bin")); !os.IsNotExist(err) {
		t.Fatal("kept a file that failed verification")
	}
}

func TestCancel(t *testing.T) {
	big := bytes.Repeat([]byte("x"), 1<<20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "blob", zeroTime, bytes.NewReader(big))
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	d := &Downloader{Root: t.TempDir(), Client: srv.Client(), Files: []File{{
		Name: "blob.bin", URL: srv.URL, Size: int64(len(big)), SHA256: "does-not-matter",
	}}}
	cancel()
	if err := d.Ensure(ctx, nil); err == nil {
		t.Fatal("finished after cancel")
	}
}
