package managed

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ProtonMail/go-crypto/openpgp"
)

// claudeKey is Anthropic's Claude Code release signing key, fingerprint
// 31DD DE24 DDFA B679 F42D 7BD2 BAA9 29FF 1A7E CACE, published at
// https://downloads.claude.ai/keys/claude-code.asc.
//
//go:embed claude-code.asc
var claudeKey string

const claudeFingerprint = "31DDDE24DDFAB679F42D7BD2BAA929FF1A7ECACE"

// claudeKeys parses the embedded key and makes sure it is the one with the
// published fingerprint.
func claudeKeys() openpgp.EntityList {
	keys, err := openpgp.ReadArmoredKeyRing(strings.NewReader(claudeKey))
	if err != nil || len(keys) != 1 ||
		!strings.EqualFold(fmt.Sprintf("%X", keys[0].PrimaryKey.Fingerprint), claudeFingerprint) {
		panic("managed: the embedded Claude Code signing key is not the published one")
	}
	return keys
}

// claudeManifest is the part of a release's manifest.json SubsRelay reads.
type claudeManifest struct {
	Version   string `json:"version"`
	Platforms map[string]struct {
		Binary   string `json:"binary"`
		Checksum string `json:"checksum"`
		Size     int64  `json:"size"`
	} `json:"platforms"`
}

// claudeLatest reads the stable channel, which trails the newest release by
// about a week and skips releases with major regressions.
func (in *Installer) claudeLatest(ctx context.Context) (string, error) {
	b, err := in.get(ctx, in.ClaudeBase+"/stable")
	if err != nil {
		return "", fmt.Errorf("could not find the latest Claude Code: %w", err)
	}
	v := strings.TrimSpace(string(b))
	if !versionRe.MatchString(v) {
		return "", fmt.Errorf("could not find the latest Claude Code: unexpected answer %q", firstLine(v))
	}
	return v, nil
}

// fetchClaude downloads Claude Code version into dir after checking the
// manifest's signature, then the binary's size and checksum against it.
func (in *Installer) fetchClaude(ctx context.Context, version, dir string) error {
	platform, err := claudePlatform(in.GOOS, in.GOARCH, in.Musl)
	if err != nil {
		return err
	}
	base := in.ClaudeBase + "/" + version
	manifest, err := in.get(ctx, base+"/manifest.json")
	if err != nil {
		return err
	}
	sig, err := in.get(ctx, base+"/manifest.json.sig")
	if err != nil {
		return fmt.Errorf("no signature for the release manifest: %w", err)
	}
	if err := checkSignature(in.ClaudeKeys, manifest, sig); err != nil {
		return fmt.Errorf("the release manifest is not signed by Anthropic's Claude Code key: %w", err)
	}
	var m claudeManifest
	if err := json.Unmarshal(manifest, &m); err != nil {
		return fmt.Errorf("release manifest: %w", err)
	}
	if m.Version != version {
		return fmt.Errorf("the signed manifest is for version %q", m.Version)
	}
	p, ok := m.Platforms[platform]
	if !ok {
		return fmt.Errorf("%w (%s)", errUnsupported, platform)
	}
	if (p.Binary != "claude" && p.Binary != "claude.exe") || !isSHA256(p.Checksum) {
		return fmt.Errorf("unexpected manifest entry for %s", platform)
	}
	in.say("Downloading Claude Code %s for %s%s", version, platform, mib(p.Size))
	path := filepath.Join(dir, programPath(Claude, in.GOOS))
	if err := in.download(ctx, base+"/"+platform+"/"+p.Binary, path, p.Checksum, p.Size); err != nil {
		return err
	}
	return os.Chmod(path, 0o755)
}

// checkSignature checks a detached OpenPGP signature, armored or binary.
func checkSignature(keys openpgp.EntityList, signed, sig []byte) error {
	var err error
	if bytes.HasPrefix(bytes.TrimSpace(sig), []byte("-----BEGIN PGP SIGNATURE-----")) {
		_, err = openpgp.CheckArmoredDetachedSignature(keys, bytes.NewReader(signed), bytes.NewReader(sig), nil)
	} else {
		_, err = openpgp.CheckDetachedSignature(keys, bytes.NewReader(signed), bytes.NewReader(sig), nil)
	}
	return err
}

// claudePlatform is Claude Code's name for a build.
func claudePlatform(goos, goarch string, musl bool) (string, error) {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[goarch]
	if arch == "" {
		return "", fmt.Errorf("%w (%s/%s)", errUnsupported, goos, goarch)
	}
	switch goos {
	case "darwin":
		return "darwin-" + arch, nil
	case "linux":
		if musl {
			return "linux-" + arch + "-musl", nil
		}
		return "linux-" + arch, nil
	case "windows":
		return "win32-" + arch, nil
	}
	return "", fmt.Errorf("%w (%s/%s)", errUnsupported, goos, goarch)
}
