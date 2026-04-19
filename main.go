// gopher-path is a zero-dependency Go web framework built on net/http (Go 1.22+).
//
// For the CLI scaffolding tool, use:
//
//	go install github.com/lsprdev/gopher-path/cmd/gopher-path@latest
//	gopher-path new my-project
//
// For the full example application, see the example/myapp directory.
//
// Framework packages:
//   - pkg/core      — routing, context, middleware
//   - pkg/database  — DB interface + Repository[T] pattern
//   - pkg/auth      — JWT generation and validation middleware
//   - pkg/storage   — multipart file upload utilities
//   - pkg/swagger   — OpenAPI 3.0 spec builder
//   - pkg/admin     — embedded admin dashboard
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "This is the gopher-path framework module.")
	fmt.Fprintln(os.Stderr, "To use the CLI: go install github.com/lsprdev/gopher-path/cmd/gopher-path@latest")
	fmt.Fprintln(os.Stderr, "To run the example: cd example/myapp && go run .")
	os.Exit(1)
}
