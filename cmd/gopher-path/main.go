// Command gopher-path is the CLI for scaffolding new gopher-path projects.
//
// Install:
//
//	go install github.com/lsprdev/gopher-path/cmd/gopher-path@latest
//
// Usage:
//
//	gopher-path new <project-name>   Create a new project
//	gopher-path version              Print the version
//	gopher-path help                 Show usage information
package main

import (
	"fmt"
	"os"

	"github.com/lsprdev/gopher-path/internal/scaffold"
)

const version = "v0.1.0"

func main() {
	if len(os.Args) < 2 {
		printHelp()
		os.Exit(0)
	}

	switch os.Args[1] {
	case "new":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "error: project name required\nusage: gopher-path new <name>")
			os.Exit(1)
		}
		name := os.Args[2]
		fmt.Printf("🐹 Creating project %q…\n", name)
		if err := scaffold.NewProject(name); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("\n✅ Project %q created!\n\n", name)
		fmt.Printf("Next steps:\n")
		fmt.Printf("  cd %s\n", name)
		fmt.Printf("  go mod tidy\n")
		fmt.Printf("  go run .\n\n")
		fmt.Printf("Then open:\n")
		fmt.Printf("  http://localhost:8080/admin/       Admin dashboard\n")
		fmt.Printf("  http://localhost:8080/swagger      Swagger UI\n")

	case "version", "-v", "--version":
		fmt.Printf("gopher-path %s\n", version)

	case "help", "-h", "--help":
		printHelp()

	default:
		fmt.Fprintf(os.Stderr, "unknown command: %q\n\n", os.Args[1])
		printHelp()
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Printf(`🐹 gopher-path %s — Zero-dependency Go web framework

Usage:
  gopher-path <command> [arguments]

Commands:
  new <name>   Scaffold a new gopher-path project in ./<name>
  version      Print the version number
  help         Show this help message

Examples:
  gopher-path new my-api
  gopher-path new saas-platform

The generated project includes:
  • MCS architecture (Model · Controller · Service)
  • SQLite database with repository pattern
  • JWT authentication middleware
  • Swagger / OpenAPI 3.0 documentation
  • Embedded admin panel at /admin/
  • Environment-based configuration

`, version)
}
