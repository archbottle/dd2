// Command compile rebuilds the embedded matcher from the pinned YAML rules.
package main

import (
	"bytes"
	"log"
	"os"

	"github.com/archbottle/dd2/pkg/detector"
)

func main() {
	var data bytes.Buffer
	if err := detector.CompileDatabase(&data); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("matcher.bin", data.Bytes(), 0644); err != nil {
		log.Fatal(err)
	}
}
