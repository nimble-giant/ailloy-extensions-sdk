// Package host is the API the ailloy main binary uses to manage its
// extensions: install, update, exec, list, and resolve the right
// version for the running ailloy.
//
// Network calls hit GitHub's anonymous releases API — no auth required
// for public repos. The host is intentionally tolerant of failures:
// any error during install/update is recoverable (the caller can fall
// back to in-binary functionality), and bad checksums always abort.
package host

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/nimble-giant/ailloy-extensions-sdk/pkg/manifest"
	"github.com/nimble-giant/ailloy-extensions-sdk/pkg/protocol"
	"github.com/nimble-giant/ailloy-extensions-sdk/pkg/registry"
)

// Host bundles everything the ailloy CLI needs to manage extensions.
// Construct with New(); the zero value is not useful.
type Host struct {
	// ConfigDir is the parent of `extensions/` and the manifest. Must be
	// absolute. Defaults to ~/.ailloy when New is called.
	ConfigDir string
	// AilloyVersion is the running host's version (e.g. "v0.43.0").
	// Passed to extensions via the protocol environment so they can
	// adapt or warn on mismatch.
	AilloyVersion string
	// HTTPClient lets tests inject a stubbed transport. Defaults to
	// http.DefaultClient.
	HTTPClient *http.Client
	// UpdateTTL throttles how often background update checks hit the
	// network. Defaults to 24h.
	UpdateTTL time.Duration
	// ReleaseFetcher is the abstraction used to look up release info.
	// Defaults to GitHubReleases when nil. Tests inject fakes.
	ReleaseFetcher ReleaseFetcher
}

// New constructs a Host with sensible defaults. ailloyVersion should be
// the cli's --version output (e.g. "v0.43.0"). configDir may be empty
// to default to ~/.ailloy.
func New(ailloyVersion, configDir string) (*Host, error) {
	if configDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("resolve home dir: %w", err)
		}
		configDir = filepath.Join(home, ".ailloy")
	}
	abs, err := filepath.Abs(configDir)
	if err != nil {
		return nil, fmt.Errorf("absolute config dir: %w", err)
	}
	return &Host{
		ConfigDir:      abs,
		AilloyVersion:  ailloyVersion,
		HTTPClient:     http.DefaultClient,
		UpdateTTL:      24 * time.Hour,
		ReleaseFetcher: GitHubReleases{Client: http.DefaultClient},
	}, nil
}

// ManifestPath returns the path to the manifest yaml.
func (h *Host) ManifestPath() string {
	return filepath.Join(h.ConfigDir, "extensions", "manifest.yaml")
}

// ExtensionsDir is where binaries are kept, one subdirectory per name.
func (h *Host) ExtensionsDir() string {
	return filepath.Join(h.ConfigDir, "extensions")
}

// LoadManifest reads the on-disk manifest, defaulting to an empty one.
func (h *Host) LoadManifest() (*manifest.Manifest, error) {
	return manifest.Load(h.ManifestPath())
}

// SaveManifest writes the manifest atomically.
func (h *Host) SaveManifest(m *manifest.Manifest) error {
	return m.Save(h.ManifestPath())
}

// ----- Resolve / Install / Update / Exec -----

// ResolvedSource describes a registry-or-URL extension reference after
// it has been validated.
type ResolvedSource struct {
	Name        string // friendly name (e.g. "docs")
	Source      string // github.com/owner/repo
	BinaryName  string // executable name
	FromRegistry bool
}

// Resolve turns a user-supplied extension reference into a ResolvedSource.
// Accepts either a registry name ("docs") or a full repo
// ("github.com/owner/repo[/binary]").
func Resolve(ref string) (ResolvedSource, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ResolvedSource{}, errors.New("empty extension reference")
	}
	if e, ok := registry.Lookup(ref); ok {
		return ResolvedSource{
			Name:         e.Name,
			Source:       e.Source,
			BinaryName:   e.BinaryName,
			FromRegistry: true,
		}, nil
	}
	if !strings.HasPrefix(ref, "github.com/") {
		return ResolvedSource{}, fmt.Errorf("unknown extension %q (try a registry name like 'docs' or a full github.com/owner/repo)", ref)
	}
	parts := strings.Split(ref, "/")
	if len(parts) < 3 {
		return ResolvedSource{}, fmt.Errorf("malformed source %q; expected github.com/owner/repo", ref)
	}
	owner, repo := parts[1], parts[2]
	binary := repo
	if len(parts) >= 4 {
		binary = parts[3]
	}
	return ResolvedSource{
		Name:       repo,
		Source:     "github.com/" + owner + "/" + repo,
		BinaryName: binary,
	}, nil
}

// Install downloads the release that best matches the host's ailloy
// version, verifies its checksum, lays down the binary, and updates the
// manifest. The returned Extension is ready to exec.
//
// If the matched release's recorded ailloy_docs_version differs from
// the host's AilloyVersion, Install returns no error but the warning
// channel passed via opts.WarnFn is invoked once.
func (h *Host) Install(src ResolvedSource, opts InstallOptions) (manifest.Extension, error) {
	owner, repo := splitRepo(src.Source)
	if owner == "" {
		return manifest.Extension{}, fmt.Errorf("malformed source %q", src.Source)
	}
	rel, err := h.ReleaseFetcher.LatestMatching(owner, repo, h.AilloyVersion)
	if err != nil {
		return manifest.Extension{}, fmt.Errorf("find release: %w", err)
	}

	if opts.WarnFn != nil {
		switch compareDocsVersion(h.AilloyVersion, rel.AilloyDocsVersion) {
		case docsBehind:
			opts.WarnFn(fmt.Sprintf(
				"%s extension is based on ailloy %s; you're on %s — some new commands may not yet be documented",
				src.Name, rel.AilloyDocsVersion, h.AilloyVersion,
			))
		case docsAhead:
			opts.WarnFn(fmt.Sprintf(
				"%s extension references ailloy %s; you're on %s — some content may describe features your binary doesn't have",
				src.Name, rel.AilloyDocsVersion, h.AilloyVersion,
			))
		}
	}

	asset, err := chooseAsset(rel, src.BinaryName)
	if err != nil {
		return manifest.Extension{}, err
	}
	checksum, err := h.ReleaseFetcher.Checksum(rel, asset.Name)
	if err != nil {
		return manifest.Extension{}, fmt.Errorf("fetch checksum for %s: %w", asset.Name, err)
	}

	dest := filepath.Join(h.ExtensionsDir(), src.Name, rel.Tag)
	if err := os.MkdirAll(dest, 0o750); err != nil {
		return manifest.Extension{}, fmt.Errorf("create extension dir: %w", err)
	}
	binPath := filepath.Join(dest, src.BinaryName)
	if runtime.GOOS == "windows" {
		binPath += ".exe"
	}

	if err := h.downloadAndVerify(asset.URL, binPath, checksum); err != nil {
		return manifest.Extension{}, err
	}
	//nolint:gosec // executable permission required
	if err := os.Chmod(binPath, 0o755); err != nil {
		return manifest.Extension{}, fmt.Errorf("chmod extension binary: %w", err)
	}

	now := time.Now().UTC()
	ext := manifest.Extension{
		Name:              src.Name,
		Source:            src.Source,
		InstalledVersion:  rel.Tag,
		AilloyDocsVersion: rel.AilloyDocsVersion,
		BinaryPath:        binPath,
		SHA256:            checksum,
		InstalledAt:       now,
		ConsentGranted:    true,
		AutoUpdate:        true,
		LastUpdateCheck:   now,
	}
	m, err := h.LoadManifest()
	if err != nil {
		return manifest.Extension{}, err
	}
	m.Set(ext)
	m.LastUpdateCheck = now
	if err := h.SaveManifest(m); err != nil {
		return manifest.Extension{}, err
	}
	return ext, nil
}

// InstallOptions tunes the behavior of Install.
type InstallOptions struct {
	// WarnFn is invoked at most once with a human-readable message when
	// the picked release's ailloy_docs_version differs from the host's.
	WarnFn func(string)
}

// Update checks if a newer release is available and installs it. Returns
// the previous and new versions; equal strings mean "already up to date".
func (h *Host) Update(name string, opts InstallOptions) (oldVersion, newVersion string, err error) {
	m, err := h.LoadManifest()
	if err != nil {
		return "", "", err
	}
	cur, ok := m.Get(name)
	if !ok {
		return "", "", fmt.Errorf("extension %q is not installed", name)
	}
	src, err := Resolve(cur.Source)
	if err != nil {
		// Fall back to the recorded source even if it's not in the registry.
		src = ResolvedSource{Name: cur.Name, Source: cur.Source, BinaryName: name}
	}
	owner, repo := splitRepo(src.Source)
	rel, err := h.ReleaseFetcher.LatestMatching(owner, repo, h.AilloyVersion)
	if err != nil {
		return cur.InstalledVersion, cur.InstalledVersion, fmt.Errorf("check for updates: %w", err)
	}
	if rel.Tag == cur.InstalledVersion {
		return cur.InstalledVersion, cur.InstalledVersion, nil
	}
	newExt, err := h.Install(src, opts)
	if err != nil {
		return cur.InstalledVersion, cur.InstalledVersion, err
	}
	return cur.InstalledVersion, newExt.InstalledVersion, nil
}

// Remove deletes the extension from disk and removes its manifest entry.
func (h *Host) Remove(name string) error {
	m, err := h.LoadManifest()
	if err != nil {
		return err
	}
	if _, ok := m.Get(name); !ok {
		return fmt.Errorf("extension %q is not installed", name)
	}
	dir := filepath.Join(h.ExtensionsDir(), name)
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove extension dir: %w", err)
	}
	m.Remove(name)
	return h.SaveManifest(m)
}

// Reset wipes every installed extension, optionally preserving consent
// records (so the user isn't re-prompted every time).
func (h *Host) Reset(consentOnly bool) error {
	m, err := h.LoadManifest()
	if err != nil {
		return err
	}
	if consentOnly {
		for name, e := range m.Extensions {
			e.ConsentGranted = false
			e.Declined = false
			m.Extensions[name] = e
		}
		return h.SaveManifest(m)
	}
	if err := os.RemoveAll(h.ExtensionsDir()); err != nil {
		return fmt.Errorf("remove extensions dir: %w", err)
	}
	*m = manifest.Manifest{
		SchemaVersion: manifest.CurrentSchemaVersion,
		Extensions:    map[string]manifest.Extension{},
	}
	return h.SaveManifest(m)
}

// Run execs the named extension with the given args. Stdin/stdout/stderr
// are inherited from the calling process. Returns the extension's exit
// code (0 for success).
func (h *Host) Run(name string, args []string, env []string) (int, error) {
	m, err := h.LoadManifest()
	if err != nil {
		return protocol.ExitGenericError, err
	}
	e, ok := m.Get(name)
	if !ok {
		return protocol.ExitGenericError, fmt.Errorf("extension %q is not installed", name)
	}
	if e.BinaryPath == "" {
		return protocol.ExitGenericError, fmt.Errorf("extension %q has no recorded binary path", name)
	}

	cmd := exec.Command(e.BinaryPath, args...) //nolint:gosec // path comes from manifest written by us
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), env...)
	cmd.Env = append(cmd.Env,
		protocol.EnvAilloyVersion+"="+h.AilloyVersion,
		protocol.EnvConfigDir+"="+h.ConfigDir,
		fmt.Sprintf("%s=%d", protocol.EnvProtocolVersion, protocol.Version),
	)

	err = cmd.Run()
	if err == nil {
		return protocol.ExitOK, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return protocol.ExitGenericError, fmt.Errorf("run extension %q: %w", name, err)
}

// ShouldCheckForUpdates returns true if the per-extension TTL has elapsed.
// Hosts can use this to gate the async update check.
func (h *Host) ShouldCheckForUpdates(name string) bool {
	m, err := h.LoadManifest()
	if err != nil {
		return false
	}
	e, ok := m.Get(name)
	if !ok || !e.AutoUpdate {
		return false
	}
	return time.Since(e.LastUpdateCheck) > h.UpdateTTL
}

// ----- internals -----

func (h *Host) downloadAndVerify(downloadURL, dest, expectedSHA string) error {
	if _, err := url.Parse(downloadURL); err != nil {
		return fmt.Errorf("parse asset url: %w", err)
	}
	req, err := http.NewRequest(http.MethodGet, downloadURL, nil)
	if err != nil {
		return err
	}
	resp, err := h.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("download asset: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("download asset: unexpected status %d", resp.StatusCode)
	}

	tmp := dest + ".part"
	out, err := os.Create(tmp) //nolint:gosec // path is constructed under our config dir
	if err != nil {
		return err
	}
	hasher := sha256.New()
	mw := io.MultiWriter(out, hasher)
	if _, err := io.Copy(mw, resp.Body); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("write asset: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}

	gotSum := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(gotSum, expectedSHA) {
		_ = os.Remove(tmp)
		return fmt.Errorf("checksum mismatch: got %s, want %s", gotSum, expectedSHA)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	return nil
}

func splitRepo(source string) (owner, repo string) {
	parts := strings.Split(source, "/")
	if len(parts) < 3 {
		return "", ""
	}
	return parts[1], parts[2]
}

func chooseAsset(rel Release, binaryName string) (Asset, error) {
	want := fmt.Sprintf("%s_%s_%s", binaryName, runtime.GOOS, runtime.GOARCH)
	for _, a := range rel.Assets {
		if strings.EqualFold(a.Name, want) ||
			strings.EqualFold(a.Name, want+".exe") ||
			strings.EqualFold(a.Name, want+".tar.gz") ||
			strings.EqualFold(a.Name, want+".zip") {
			return a, nil
		}
	}
	return Asset{}, fmt.Errorf("no release asset matching %s/%s for %s", runtime.GOOS, runtime.GOARCH, binaryName)
}

// docsCmp captures the result of comparing the host's ailloy version
// to an extension's recorded ailloy_docs_version.
type docsCmp int

const (
	docsMatch docsCmp = iota
	docsAhead
	docsBehind
)

func compareDocsVersion(hostVersion, extDocsVersion string) docsCmp {
	if extDocsVersion == "" || hostVersion == "" {
		return docsMatch
	}
	hv, err1 := semver.NewVersion(strings.TrimPrefix(hostVersion, "v"))
	ev, err2 := semver.NewVersion(strings.TrimPrefix(extDocsVersion, "v"))
	if err1 != nil || err2 != nil {
		return docsMatch
	}
	switch {
	case hv.LessThan(ev):
		return docsAhead
	case hv.GreaterThan(ev):
		return docsBehind
	default:
		return docsMatch
	}
}
