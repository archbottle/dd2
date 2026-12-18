package detector

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/archbottle/dd2/pkg/clienthints"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

type sample struct {
	name, ua string
	hints    *clienthints.ClientHints
}

var samples = []sample{
	{"desktop", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", nil},
	{"android", "Mozilla/5.0 (Linux; Android 13; SM-G991B Build/TP1A.220624.014) AppleWebKit/537.36 Chrome/120.0.0.0 Mobile Safari/537.36", nil},
	{"ios", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.2 Mobile/15E148 Safari/604.1", nil},
	{"hints", "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 Chrome/131.0.0.0 Mobile Safari/537.36", clienthints.New(http.Header{
		"Sec-Ch-Ua-Model": {`"Pixel 8"`}, "Sec-Ch-Ua-Platform": {`"Android"`}, "Sec-Ch-Ua-Mobile": {"?1"},
	})},
	{"unknown", "Unlisted-Client/42.1", nil},
	{"bot", "Googlebot/2.1 (+http://www.google.com/bot.html)", nil},
}

var variants = []struct {
	name string
	opts []Option
}{{"default", nil}}

func BenchmarkUncached(b *testing.B) {
	for _, v := range variants {
		b.Run(v.name, func(b *testing.B) {
			d, err := New(v.opts...)
			require.NoError(b, err)
			for _, s := range samples {
				d.Parse(s.ua, s.hints)
			}
			for _, s := range samples {
				b.Run(s.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						d.Parse(s.ua, s.hints).GetFullInfo()
					}
				})
			}
			b.Run("corpus", func(b *testing.B) {
				inputs := corpus(b, "../*/fixtures/*.yml")
				for _, s := range inputs {
					d.Parse(s.ua, s.hints)
				}
				b.ReportAllocs()
				for b.Loop() {
					for _, s := range inputs {
						d.Parse(s.ua, s.hints).GetFullInfo()
					}
				}
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(inputs)), "ns/UA")
			})
		})
	}
}

// Use -cpu=1,4,8 to compare throughput at different levels of contention.
func BenchmarkParallelDetection(b *testing.B) {
	for _, v := range variants {
		b.Run(v.name, func(b *testing.B) {
			d, err := New(v.opts...)
			require.NoError(b, err)
			for _, s := range samples {
				d.Parse(s.ua, s.hints)
			}
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				i := 0
				for pb.Next() {
					s := samples[i%len(samples)]
					d.Parse(s.ua, s.hints).GetFullInfo()
					i++
				}
			})
		})
	}
}

// Use -benchtime=1x. Include first use so lazy and eager construction
// account for the same sample workload. Retained heap is approximate.
func BenchmarkDetectorStartup(b *testing.B) {
	for _, v := range variants {
		b.Run(v.name, func(b *testing.B) {
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			var d *DeviceDetector
			for b.Loop() {
				var err error
				d, err = New(v.opts...)
				require.NoError(b, err)
				for _, s := range samples {
					d.Parse(s.ua, s.hints)
				}
			}
			runtime.GC()
			runtime.ReadMemStats(&after)
			runtime.KeepAlive(d)
			b.ReportMetric(float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))/(1<<20), "MiB-retained")
		})
	}
}

func corpus(t testing.TB, glob string) []sample {
	out := append([]sample(nil), samples...)
	files, err := filepath.Glob(glob)
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, path := range files {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		var rows []fullParseFixture
		require.NoError(t, yaml.Unmarshal(data, &rows), path)
		for _, row := range rows {
			if row.UserAgent != "" || row.Headers != nil {
				var hints *clienthints.ClientHints
				if h, ok := row.Headers.(map[string]any); ok {
					hints = clienthints.Factory(h)
				}
				out = append(out, sample{path, row.UserAgent, hints})
			}
		}
	}
	return out
}
