// Command contractgen writes the Apifox test-case bundle and the .http request
// collection from testdata/contracts. Run from the server directory:
//
//	go run ./cmd/contractgen
//	go run ./cmd/contractgen -contracts testdata/contracts -out testdata/generated
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/contracts/gen"
)

func main() {
	contractsDir := flag.String("contracts", filepath.Join("testdata", "contracts"), "contract fixture directory")
	outDir := flag.String("out", filepath.Join("testdata", "generated"), "output directory")
	flag.Parse()

	files, err := gen.Generate(*contractsDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "contractgen:", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "contractgen:", err)
		os.Exit(1)
	}
	for name, body := range files {
		path := filepath.Join(*outDir, name)
		if err := os.WriteFile(path, body, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "contractgen:", err)
			os.Exit(1)
		}
		fmt.Printf("wrote %s (%d bytes)\n", path, len(body))
	}
}
