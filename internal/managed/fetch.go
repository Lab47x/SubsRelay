package managed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	metaLimit     = 4 << 20 // release records, manifests, signatures, checksum lists
	downloadLimit = 1 << 30 // a program or package
	metaTimeout   = 30 * time.Second
	userAgent     = "SubsRelay-agid"
)

// get fetches a small document, such as a release record.
func (in *Installer) get(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, metaTimeout)
	defer cancel()
	resp, err := in.do(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, metaLimit+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	if len(b) > metaLimit {
		return nil, fmt.Errorf("%s: larger than expected", url)
	}
	return b, nil
}

// download saves url to path and checks it against the SHA-256 digest
// want (hex) and, when size > 0, its size.
func (in *Installer) download(ctx context.Context, url, path, want string, size int64) error {
	resp, err := in.do(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, downloadLimit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("%s: %w", url, err)
	}
	if n > downloadLimit || (size > 0 && n != size) {
		return fmt.Errorf("%s: got %d bytes, expected %d", url, n, size)
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, want) {
		return fmt.Errorf("%s: checksum %s does not match the published %s", url, got, want)
	}
	return nil
}

func (in *Installer) do(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	client := in.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return resp, nil
}

// isSHA256 reports whether s is a hex SHA-256 digest.
func isSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// mib formats a size for progress lines.
func mib(n int64) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprintf(" (%d MB)", (n+(1<<20)-1)>>20)
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
