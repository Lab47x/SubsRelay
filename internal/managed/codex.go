package managed

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// codexRelease is a Codex release record from releases.openai.com or the
// GitHub API, which share a shape: a tag and assets with their digests.
type codexRelease struct {
	version string
	digests map[string]string // asset name -> hex SHA-256
}

const codexSums = "codex-package_SHA256SUMS"

// codexRelease fetches the record for version ("" for the latest) from
// releases.openai.com, or from GitHub when that fails.
func (in *Installer) codexRelease(ctx context.Context, version string) (*codexRelease, error) {
	var errs []error
	for _, src := range in.codexSources(version) {
		rel, err := in.codexRecord(ctx, src.metaURL, version)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		return rel, nil
	}
	return nil, fmt.Errorf("could not find Codex release information: %w", errors.Join(errs...))
}

type codexSource struct {
	name     string
	metaURL  string
	assetURL func(version string) func(asset string) string
}

func (in *Installer) codexSources(version string) []codexSource {
	openai := codexSource{name: "releases.openai.com", metaURL: in.CodexBase + "/channels/latest",
		assetURL: func(v string) func(string) string {
			return func(a string) string { return in.CodexBase + "/releases/" + v + "/" + a }
		}}
	github := codexSource{name: "GitHub", metaURL: in.CodexGitHubAPI + "/releases/latest",
		assetURL: func(v string) func(string) string {
			return func(a string) string { return in.CodexGitHubDownload + "/rust-v" + v + "/" + a }
		}}
	if version != "" {
		openai.metaURL = in.CodexBase + "/releases/" + version + "/release.json"
		github.metaURL = in.CodexGitHubAPI + "/releases/tags/rust-v" + version
	}
	return []codexSource{openai, github}
}

// codexRecord fetches and reads one release record.
func (in *Installer) codexRecord(ctx context.Context, url, want string) (*codexRelease, error) {
	b, err := in.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var rec struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name   string `json:"name"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	v, ok := strings.CutPrefix(rec.TagName, "rust-v")
	if !ok || !versionRe.MatchString(v) {
		return nil, fmt.Errorf("%s: unexpected release tag %q", url, rec.TagName)
	}
	if want != "" && v != want {
		return nil, fmt.Errorf("%s: record is for version %s", url, v)
	}
	rel := &codexRelease{version: v, digests: map[string]string{}}
	for _, a := range rec.Assets {
		if d, ok := strings.CutPrefix(a.Digest, "sha256:"); ok && isSHA256(d) {
			rel.digests[a.Name] = strings.ToLower(d)
		}
	}
	return rel, nil
}

// fetchCodex downloads the Codex package for version and unpacks it into
// dir. The package must match its digest in the release record and its line
// in the release's checksum list. Like Codex's own installer, it tries
// releases.openai.com first and GitHub second.
func (in *Installer) fetchCodex(ctx context.Context, version, dir string) error {
	target, err := codexTarget(in.GOOS, in.GOARCH)
	if err != nil {
		return err
	}
	var errs []error
	for _, src := range in.codexSources(version) {
		err := in.fetchCodexFrom(ctx, src, version, target, dir)
		if err == nil {
			return nil
		}
		if errors.Is(err, errUnsupported) {
			return err
		}
		errs = append(errs, fmt.Errorf("from %s: %w", src.name, err))
		if err := clearDir(dir); err != nil {
			return err
		}
	}
	return errors.Join(errs...)
}

func (in *Installer) fetchCodexFrom(ctx context.Context, src codexSource, version, target, dir string) error {
	rel, err := in.codexRecord(ctx, src.metaURL, version)
	if err != nil {
		return err
	}
	assetURL := src.assetURL(rel.version)
	asset := "codex-package-" + target + ".tar.gz"
	digest, sumsDigest := rel.digests[asset], rel.digests[codexSums]
	if digest == "" || sumsDigest == "" {
		return fmt.Errorf("%w (%s): the release has no %s", errUnsupported, target, asset)
	}
	sums, err := in.get(ctx, assetURL(codexSums))
	if err != nil {
		return err
	}
	if err := checkBytes(sums, sumsDigest); err != nil {
		return fmt.Errorf("%s: %w", codexSums, err)
	}
	if listed := sumFor(sums, asset); listed != digest {
		return fmt.Errorf("%s lists %q for %s, but the release record says %s", codexSums, listed, asset, digest)
	}
	in.say("Downloading Codex %s for %s from %s", version, target, src.name)
	tmp, err := os.CreateTemp(filepath.Dir(dir), ".download-")
	if err != nil {
		return err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	if err := in.download(ctx, assetURL(asset), tmp.Name(), digest, 0); err != nil {
		return err
	}
	if err := untar(tmp.Name(), dir); err != nil {
		return fmt.Errorf("unpacking %s: %w", asset, err)
	}
	if !isFile(filepath.Join(dir, programPath(Codex, in.GOOS))) {
		return fmt.Errorf("%s has no %s", asset, filepath.ToSlash(programPath(Codex, in.GOOS)))
	}
	return nil
}

// clearDir empties dir for another try.
func clearDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// checkBytes checks b against a hex SHA-256 digest.
func checkBytes(b []byte, want string) error {
	got := sha256Hex(b)
	if got != want {
		return fmt.Errorf("checksum %s does not match the published %s", got, want)
	}
	return nil
}

// sumFor finds asset's digest in a sha256sum-style list.
func sumFor(list []byte, asset string) string {
	sc := bufio.NewScanner(bytes.NewReader(list))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == asset && isSHA256(f[0]) {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

// untar unpacks a .tar.gz into dir. Only folders and regular files are
// accepted: a link could point a later entry outside dir. Codex packages hold
// none (its installer makes its own link after unpacking).
func untar(archive, dir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.FromSlash(strings.TrimPrefix(h.Name, "./"))
		if name == "" || name == "." {
			continue
		}
		if !filepath.IsLocal(name) {
			return fmt.Errorf("refusing path %q", h.Name)
		}
		path := filepath.Join(dir, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				mode = 0o755
			}
			out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, mode)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, io.LimitReader(tr, downloadLimit))
			if cerr := out.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("refusing %q (type %c)", h.Name, h.Typeflag)
		}
	}
}

// codexTarget is Codex's name for a build.
func codexTarget(goos, goarch string) (string, error) {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[goarch]
	if arch == "" {
		return "", fmt.Errorf("%w (%s/%s)", errUnsupported, goos, goarch)
	}
	switch goos {
	case "darwin":
		return arch + "-apple-darwin", nil
	case "linux":
		return arch + "-unknown-linux-musl", nil
	case "windows":
		return arch + "-pc-windows-msvc", nil
	}
	return "", fmt.Errorf("%w (%s/%s)", errUnsupported, goos, goarch)
}
