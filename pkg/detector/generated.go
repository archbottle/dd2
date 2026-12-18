package detector

import (
	_ "embed"
	"io"

	"github.com/archbottle/dd2/pkg/common"
)

//go:generate go run ../../cmd/compile
//go:embed matcher.bin
var generatedRules []byte

// WithGeneratedMatcher uses the embedded, build-time compiled rule database.
func WithGeneratedMatcher() Option {
	return func(d *DeviceDetector) {
		WithSharedMatcher()(d)
		d.generated = true
	}
}

// CompileDatabase writes the filters in the same order used by New.
func CompileDatabase(w io.Writer) error {
	db := new(common.Database)
	_, err := New(WithSharedMatcher(), func(d *DeviceDetector) { d.shared.Database = db })
	if err != nil {
		return err
	}
	return db.Write(w)
}
