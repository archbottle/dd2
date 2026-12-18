package detector

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/archbottle/dd2/pkg/common"
)

// The compiled matcher (a shared Aho–Corasick scan and bounded DFAs that
// select candidates before regex verification) needs a database built from
// the embedded rules. Without WithMatcherDatabase or WithMatcherFile, New
// compiles it once per process, adding roughly a second to the first call.

// WithMatcherDatabase uses a database produced by CompileDatabase or
// cmd/compile, e.g. one embedded with go:embed. New
// fails with common.ErrStaleDatabase if the database was built by a dd2
// version with different rules. It takes precedence over WithMatcherFile.
func WithMatcherDatabase(data []byte) Option {
	return func(d *DeviceDetector) {
		d.matcherData = data
	}
}

// WithMatcherFile uses path as a database cache: the
// database is loaded from it, or compiled and written there when the file is
// missing, unreadable or was built from different rules.
func WithMatcherFile(path string) Option {
	return func(d *DeviceDetector) {
		d.matcherPath = path
	}
}

// CompileDatabase writes the matcher database for the embedded rules, in the
// same filter order New uses. Its output is deterministic.
func CompileDatabase(w io.Writer) error {
	db := new(common.Database)
	_, err := newDetector([]Option{func(d *DeviceDetector) { d.compileInto = db }})
	if err != nil {
		return err
	}
	return db.Write(w)
}

// embeddedMatcher compiles the database at most once per process. It is
// assigned in init because compiling builds a detector, which refers back
// to it.
var embeddedMatcher func() ([]byte, error)

func init() { embeddedMatcher = sync.OnceValues(compileMatcher) }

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
		data, err := embeddedMatcher()
		if err != nil {
			return nil, err
		}
		return common.LoadDatabase(data)
	}
}

// writeMatcherFile compiles the database and replaces path atomically, so
// concurrent processes sharing a cache never read a partial file.
func writeMatcherFile(path string) ([]byte, error) {
	data, err := embeddedMatcher()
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
