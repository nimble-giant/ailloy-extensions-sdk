# Ailloy Extensions SDK

Go module that defines the contract between the [`ailloy`](https://github.com/nimble-giant/ailloy)
host CLI and its extensions. Both ailloy and any extension binary import
this module so the manifest format, environment protocol, and
discovery/install/exec flow stay consistent.

## What's an Ailloy extension?

A separate binary that implements one or more `ailloy` subcommands.
Extensions are downloaded on demand by the host CLI, stored under
`~/.ailloy/extensions/<name>/<version>/`, and exec'd with full argv +
stdio passthrough. They're not Go plugins — there's no in-process
loading — which keeps the contract trivial and host/extension upgrades
independent.

The first extension is [`ailloy-embedded-docs`](https://github.com/nimble-giant/ailloy-embedded-docs),
which ships the in-CLI documentation TUI with pre-rendered glamour
output across multiple widths and themes.

## Layout

```
pkg/
  manifest/   YAML schema + Go types for ~/.ailloy/extensions/manifest.yaml
  protocol/   Env-var names, exit codes, and argv conventions
  registry/   Hardcoded list of "official" extensions and their source repos
  host/       Used by ailloy: install, update, exec, list, version resolution
  extension/  Used by extension authors: bootstrap helpers, --version output
examples/
  hello/      Minimal extension demonstrating the contract
```

## Quick reference

**Implementing an extension** — see `examples/hello` and `pkg/extension`.

**Embedding the host into a CLI** — `pkg/host` exposes `Install`,
`Update`, `Run`, `List`, and `Resolve` for the host application.

## Versioning

This SDK follows semantic versioning. The host and extensions negotiate
via the protocol version constant (`pkg/protocol.Version`). Bumping it
requires coordination across the SDK, ailloy, and every published
extension.

Releases are managed by [release-please](https://github.com/googleapis/release-please)
on the `main` branch using conventional commits.

## License

Apache-2.0.
