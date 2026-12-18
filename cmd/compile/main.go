// Command compile writes the matcher database for the rules embedded in the
// dd2 version it is built from. Run it from a program that depends on dd2:
//
//	//go:generate go run github.com/archbottle/dd2/cmd/compile -o dd2matcher.bin
//	//go:embed dd2matcher.bin
//	var matcherDB []byte
//	...
//	dd, err := detector.New(detector.WithMatcherDatabase(matcherDB))
//
// The version comes from the caller's go.mod, so the database always
// matches the library it is embedded next to.
package main

import (
	"bytes"
	"flag"
	"log"
	"os"

	"github.com/archbottle/dd2/pkg/detector"
)

func main() {
	out := flag.String("o", "matcher.bin", "output file")
	flag.Parse()
	var data bytes.Buffer
	if err := detector.CompileDatabase(&data); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, data.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}
