// Hello is the minimal Ailloy extension. It demonstrates the protocol:
// handle introspection flags first, read the host environment second,
// then do whatever the extension wants with the rest of os.Args.
//
// Build it with:
//
//	go build -o ailloy-hello ./examples/hello
//
// Run it standalone (no host):
//
//	./ailloy-hello --ailloy-protocol-version
//	./ailloy-hello --ailloy-extension-info
package main

import (
	"fmt"
	"os"

	"github.com/nimble-giant/ailloy-extensions-sdk/pkg/extension"
)

// These are typically populated via -ldflags at build time:
//
//	go build -ldflags "-X main.version=v0.1.0 -X main.ailloyDocsVersion=v0.43.0"
var (
	version           = "v0.0.0-dev"
	ailloyDocsVersion = ""
)

func main() {
	info := extension.Info{
		Name:              "hello",
		Version:           version,
		AilloyDocsVersion: ailloyDocsVersion,
	}
	extension.HandleVersionFlags(info)

	env := extension.ReadHostEnv()
	if env.AilloyVersion == "" {
		fmt.Fprintln(os.Stderr, "running standalone (no ailloy host detected)")
	} else {
		fmt.Fprintf(os.Stderr, "running under ailloy %s (protocol %d)\n",
			env.AilloyVersion, env.ProtocolVersion)
	}

	fmt.Println("hello from the ailloy hello extension!")
	if len(os.Args) > 1 {
		fmt.Println("you passed args:", os.Args[1:])
	}
}
