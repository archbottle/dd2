# dd2

Go port of [Matomo Device Detector](https://github.com/matomo-org/device-detector). Detects bots, clients, operating systems, device types, brands and models from a User-Agent and optional Client Hints.

## Usage

```sh
go get github.com/archbottle/dd2/pkg/detector
```

```go
package main

import (
	"fmt"

	"github.com/archbottle/dd2/pkg/detector"
)

func main() {
	dd, err := detector.New(detector.WithGeneratedMatcher())
	if err != nil {
		panic(err)
	}

	result := dd.Parse("Googlebot/2.1 (+http://www.google.com/bot.html)", nil)
	if result.IsBot() {
		fmt.Println(result.GetBot().Name)
		return
	}
	fmt.Println(result.GetFullInfo().Device.Type)
}
```

Reuse the detector across requests. For HTTP Client Hints, use `dd.Parse(r.UserAgent(), clienthints.New(r.Header))` with `github.com/archbottle/dd2/pkg/clienthints`. For structured hints, use `clienthints.Factory(map[string]any{...})`.

`WithGeneratedMatcher()` opts into an embedded rule database. A shared scan and bounded state machines filter candidates before Go's regexp engine or regexp2 verifies them. Some regexes compile on first use. Neither matcher caches results.

`detector.New()` uses the default matcher. Both modes now use exact app-ID shortcuts without heuristic parser skipping. `detector.WithClientParserGating(detector.ClientParserGatingFull)` restores the old skipping heuristic, which can miss clients.

## Compatibility and performance

| Detector | Matches with Matomo PHP | CPU per detection |
|---|---:|---:|
| Matomo PHP 8.4.29 | Reference | 5,289 µs |
| dd2 v1.2.0 | 35,647 / 37,628 (94.74%) | 5,762 µs |
| dd2 generated | 37,628 / 37,628 (100%) | 225 µs |

Compatibility compares all detection fields on the [pinned Matomo fixtures](https://github.com/matomo-org/device-detector/tree/c6a7670a6af64945b37707b88cf81ae6d3fb9b61/Tests/fixtures), treating missing and empty values alike. CPU figures are medians of three warmed, uncached runs on one Linux ARM64 core, using the same 1,200 distinct user agents with Client Hints prepared beforehand.

In [d8a OSS](https://github.com/d8a-tech/d8a) v1.9.0, replacing v1.2.0 with the generated matcher reduced **whole-tracker CPU per event** by 10% at 99% cache hits, 62% at 90% hits and 91% with no hits. At 100% hits, CPU was roughly unchanged. This local GA4 replay used the tracker's 30-second cache and console warehouse.

## Development

```sh
git submodule update --init php
go test ./...
go run ./cmd -full -format html                 # Compatibility report
go run ./cmd sample-full -n 250                 # Deterministic sample
go run ./cmd serve                              # HTTP endpoint at :8080/detect
DD2_MATOMO=1 go test ./pkg/detector -run '^TestMatomoParity$' -timeout 30m
go test ./pkg/detector -run '^$' -bench '^BenchmarkUncached$' -benchmem
```

`BenchmarkUncached` compares Go matchers in this checkout. The table above uses separate release and PHP builds.

After updating Matomo rules, run `go run ./cmd resources sync` and `go run ./cmd resources check`. After rule or compiler changes, run `go generate ./pkg/detector` and commit `pkg/detector/matcher.bin` with the changes.

[LGPLv3](LICENSE)
