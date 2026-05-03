// Package extension provides bootstrap helpers for binaries that
// implement an Ailloy CLI extension. Extension authors call
// HandleVersionFlags as the first thing in main(); after that they're
// free to do whatever they like with the rest of os.Args.
package extension

import (
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/nimble-giant/ailloy-extensions-sdk/pkg/protocol"
)

// Info describes an extension's identity. Pass it to HandleVersionFlags
// so `--ailloy-protocol-version`, `--version`, and equivalent flags
// produce machine-parseable output the host can consume.
type Info struct {
	// Name is the extension identifier (e.g. "docs").
	Name string
	// Version is the extension's own semver tag (e.g. "v1.2.3").
	Version string
	// AilloyDocsVersion is the ailloy version whose docs/ this build
	// was produced from. Empty for extensions that don't mirror
	// ailloy content.
	AilloyDocsVersion string
}

// HandleVersionFlags processes the well-known introspection flags. If
// any are present, it writes the response and exits the process. Call
// this BEFORE your CLI argument parser so it never sees the protocol
// flags.
func HandleVersionFlags(info Info) {
	for _, arg := range os.Args[1:] {
		switch arg {
		case protocol.VersionFlag:
			fmt.Println(strconv.Itoa(protocol.Version))
			os.Exit(protocol.ExitOK)
		case "--ailloy-extension-info":
			writeInfo(os.Stdout, info)
			os.Exit(protocol.ExitOK)
		}
	}
}

// writeInfo prints the extension's metadata in a stable, line-oriented
// format the host can grep for if it needs to (and humans can read).
func writeInfo(w io.Writer, info Info) {
	_, _ = fmt.Fprintf(w, "name: %s\n", info.Name)
	_, _ = fmt.Fprintf(w, "version: %s\n", info.Version)
	if info.AilloyDocsVersion != "" {
		_, _ = fmt.Fprintf(w, "ailloy_docs_version: %s\n", info.AilloyDocsVersion)
	}
	_, _ = fmt.Fprintf(w, "protocol: %d\n", protocol.Version)
}

// HostEnv reports the protocol environment the host set when it
// invoked the extension. Values are empty when the extension is run
// standalone (e.g. during development).
type HostEnv struct {
	AilloyVersion   string
	ConfigDir       string
	DocsSource      string
	NoColor         bool
	ProtocolVersion int
}

// ReadHostEnv pulls the protocol environment from os.Getenv.
func ReadHostEnv() HostEnv {
	pv := 0
	if v := os.Getenv(protocol.EnvProtocolVersion); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			pv = n
		}
	}
	return HostEnv{
		AilloyVersion:   os.Getenv(protocol.EnvAilloyVersion),
		ConfigDir:       os.Getenv(protocol.EnvConfigDir),
		DocsSource:      os.Getenv(protocol.EnvDocsSource),
		NoColor:         os.Getenv(protocol.EnvNoColor) != "",
		ProtocolVersion: pv,
	}
}
