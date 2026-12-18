package detector

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/archbottle/dd2/pkg/common"
)

// WithGeneratedMatcher enables the compiled matcher: a shared Aho–Corasick
// scan and bounded DFAs select candidates before regex verification.
//
// The matcher needs a database compiled from the embedded rules. Supply one
// with WithMatcherDatabase or WithMatcherFile; otherwise New compiles it in
// memory, which adds roughly a second to startup.
func WithGeneratedMatcher() Option {
	return func(d *DeviceDetector) {
		WithSharedMatcher()(d)
		d.generated = true
	}
}

// WithMatcherDatabase enables the compiled matcher with a database produced
// by CompileDatabase or cmd/compile, e.g. one embedded with go:embed. New
// fails with common.ErrStaleDatabase if the database was built by a dd2
// version with different rules. It takes precedence over WithMatcherFile.
func WithMatcherDatabase(data []byte) Option {
	return func(d *DeviceDetector) {
		WithGeneratedMatcher()(d)
		d.matcherData = data
	}
}

// WithMatcherFile enables the compiled matcher and uses path as a cache: the
// database is loaded from it, or compiled and written there when the file is
// missing, unreadable or was built from different rules.
func WithMatcherFile(path string) Option {
	return func(d *DeviceDetector) {
		WithGeneratedMatcher()(d)
		d.matcherPath = path
	}
}

// CompileDatabase writes the matcher database for the embedded rules, in the
// same filter order New uses. Its output is deterministic.
func CompileDatabase(w io.Writer) error {
	db := new(common.Database)
	_, err := New(WithSharedMatcher(), func(d *DeviceDetector) { d.shared.Database = db })
	if err != nil {
		return err
	}
	return db.Write(w)
}

func compileMatcher() ([]byte, error) {
	var buf bytes.Buffer
	if err := CompileDatabase(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// loadMatcherDatabase always goes through LoadDatabase, so a database
// compiled at startup behaves exactly like a precompiled one.
func (d *DeviceDetector) loadMatcherDatabase() (*common.Database, error) {
	switch {
	case d.matcherData != nil:
		return common.LoadDatabase(d.matcherData)
	case d.matcherPath != "":
		if data, err := os.ReadFile(d.matcherPath); err == nil {
			if db, err := common.LoadDatabase(data); err == nil {
				return db, nil
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("matcher file: %w", err)
		}
		data, err := writeMatcherFile(d.matcherPath)
		if err != nil {
			return nil, err
		}
		return common.LoadDatabase(data)
	default:
		data, err := compileMatcher()
		if err != nil {
			return nil, err
		}
		return common.LoadDatabase(data)
	}
}

// writeMatcherFile compiles the database and replaces path atomically, so
// concurrent processes sharing a cache never read a partial file.
func writeMatcherFile(path string) ([]byte, error) {
	data, err := compileMatcher()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("matcher file: %w", err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp*")
	if err != nil {
		return nil, fmt.Errorf("matcher file: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("matcher file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("matcher file: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return nil, fmt.Errorf("matcher file: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return nil, fmt.Errorf("matcher file: %w", err)
	}
	return data, nil
}
