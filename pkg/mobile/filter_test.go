package mobile

import (
	"testing"

	"github.com/archbottle/dd2/pkg/common"
	"github.com/archbottle/dd2/regexes"
	"github.com/stretchr/testify/require"
)

// Compare the cost of filtering all models against only the matched brand.
// Neither path includes brand detection or final regex verification.
func BenchmarkModelScope(b *testing.B) {
	data, err := regexes.FS.ReadFile("device/mobiles.yml")
	require.NoError(b, err)
	entries, err := parseMobilesYAMLOrdered(data)
	require.NoError(b, err)
	var all, samsung []Model
	for _, entry := range entries {
		all = append(all, entry.Models...)
		if entry.Brand == "Samsung" {
			samsung = entry.Models
		}
	}
	require.NotEmpty(b, samsung)
	for _, scope := range []struct {
		name   string
		models []Model
	}{{"all", all}, {"brand", samsung}} {
		b.Run(scope.name, func(b *testing.B) {
			filter := common.NewModelFilter(len(scope.models), func(i int) string { return scope.models[i].Regex })
			const ua = "Mozilla/5.0 (Linux; Android 13; SM-G991B Build/TP1A.220624.014) AppleWebKit/537.36 Chrome/120.0.0.0 Mobile Safari/537.36"
			b.ReportAllocs()
			for b.Loop() {
				filter.Possible(ua)
			}
		})
	}
}
