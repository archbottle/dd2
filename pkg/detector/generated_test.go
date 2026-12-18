package detector

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/archbottle/dd2/pkg/common"
	"github.com/stretchr/testify/require"
)

var matcherSampleUAs = []string{
	"Mozilla/5.0 (Linux; Android 10) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/106.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (Web0S; Linux/SmartTV) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/87.0.4280.88 Safari/537.36 HbbTV/1.6.1 (+DRM; LGE/SILICONPLAYER/ZIMMER; ZM-U4377; WEBOS22 04.41.53; W22_K8AP; DTV_C22L;)",
	"Googlebot/2.1 (+http://www.google.com/bot.html)",
	"Goodpods/1 CFNetwork/1329 Darwin/21.3.0",
}

func requireSameDetections(t *testing.T, want, got *DeviceDetector) {
	t.Helper()
	for _, ua := range matcherSampleUAs {
		a, b := want.Parse(ua, nil), got.Parse(ua, nil)
		require.Equal(t, a.IsBot(), b.IsBot(), ua)
		require.Equal(t, a.GetFullInfo(), b.GetFullInfo(), ua)
	}
}

func staleMatcherDatabase(t *testing.T) []byte {
	t.Helper()
	db := new(common.Database)
	require.NoError(t, (&common.SharedMatcher{Database: db}).Build())
	var buf bytes.Buffer
	require.NoError(t, db.Write(&buf))
	return buf.Bytes()
}

func TestMatcherDatabaseSources(t *testing.T) {
	data, err := compileMatcher()
	require.NoError(t, err)
	again, err := compileMatcher()
	require.NoError(t, err)
	require.Equal(t, data, again, "compilation must be deterministic")

	runtime, err := New(WithGeneratedMatcher())
	require.NoError(t, err)
	fromBytes, err := New(WithMatcherDatabase(data))
	require.NoError(t, err)
	requireSameDetections(t, runtime, fromBytes)

	_, err = New(WithMatcherDatabase(staleMatcherDatabase(t)))
	require.ErrorIs(t, err, common.ErrStaleDatabase)
	_, err = New(WithMatcherDatabase([]byte("not a database")))
	require.Error(t, err)
}

func TestMatcherFile(t *testing.T) {
	want, err := compileMatcher()
	require.NoError(t, err)
	reference, err := New(WithMatcherDatabase(want))
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "cache", "matcher.bin")

	for _, tc := range []struct {
		name  string
		setup func()
	}{
		{"missing", func() {}},
		{"corrupt", func() { require.NoError(t, os.WriteFile(path, []byte("garbage"), 0o644)) }},
		{"stale", func() { require.NoError(t, os.WriteFile(path, staleMatcherDatabase(t), 0o644)) }},
		{"valid", func() {}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup()
			before, _ := os.Stat(path)
			dd, err := New(WithMatcherFile(path))
			require.NoError(t, err)
			got, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, want, got)
			requireSameDetections(t, reference, dd)
			if tc.name == "valid" {
				after, err := os.Stat(path)
				require.NoError(t, err)
				require.True(t, os.SameFile(before, after), "a valid cache must not be rewritten")
			}
		})
	}

	// Explicit bytes win over the cache file.
	require.NoError(t, os.WriteFile(path, []byte("garbage"), 0o644))
	_, err = New(WithMatcherFile(path), WithMatcherDatabase(want))
	require.NoError(t, err)
}
