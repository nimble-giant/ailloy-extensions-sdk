// Package protocol defines the wire contract between the ailloy host and
// any extension binary. Extensions are exec'd as standalone processes —
// stdin/stdout/stderr inherited, full argv passthrough — and communicate
// out-of-band via a small set of well-known environment variables.
//
// Bumping Version is a breaking change and requires coordinated updates
// across the SDK, the ailloy host, and every published extension.
package protocol

// Version is the protocol revision the host and every SDK-built extension
// agree on. Use the `--ailloy-protocol-version` flag (handled by
// pkg/extension.HandleVersionFlags) to surface the value at runtime.
const Version = 1

// Environment variables the host sets before exec'ing an extension.
const (
	// EnvAilloyVersion is the semver of the ailloy host invoking the
	// extension (e.g. "v0.43.0").
	EnvAilloyVersion = "AILLOY_VERSION"
	// EnvConfigDir is the absolute path to ailloy's config directory
	// (typically ~/.ailloy). Extensions should write any persistent state
	// inside their own subdirectory under this root.
	EnvConfigDir = "AILLOY_CONFIG_DIR"
	// EnvDocsSource, when present, points at a docs/ directory on disk
	// that the extension may read from. The ailloy host sets it when
	// running from a development checkout so extensions can render live
	// markdown without consulting their embedded copy.
	EnvDocsSource = "AILLOY_DOCS_SOURCE"
	// EnvNoColor mirrors the user's NO_COLOR / --no-color setting so
	// extensions render uncolored output when asked.
	EnvNoColor = "AILLOY_NO_COLOR"
	// EnvProtocolVersion is the protocol version the host expects. An
	// extension that supports a different version must error early.
	EnvProtocolVersion = "AILLOY_PROTOCOL_VERSION"
)

// Exit codes extensions should use so the host can map outcomes to
// meaningful messages.
const (
	ExitOK              = 0
	ExitGenericError    = 1
	ExitProtocolMismatch = 2
	ExitConsentRequired = 3
)

// VersionFlag is the canonical flag every extension must implement. When
// set, the extension prints its version metadata and exits 0.
const VersionFlag = "--ailloy-protocol-version"
