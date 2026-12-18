# dd2

Go implementation of Matomo Device Detector, pinned in the `php/` submodule. Parses a User-Agent and optional Client Hints into bot, client, OS, device, brand and model information.

### How does it work?

For high throughput, create one detector with `detector.New(detector.WithGeneratedMatcher())` and reuse it. The generated matcher filters rules in a shared scan before verifying candidates with Go's regexp engine or regexp2. It does not cache detection results.

The generated matcher agreed with the pinned PHP library on all 37,628 integration fixtures (v1.2.0: 35,647). This compares detection fields, treating missing and empty values alike. It measures compatibility on that corpus, not accuracy on arbitrary traffic.

On a Linux ARM64 benchmark pinned to one CPU, mean CPU time per detection was 225 µs with the generated matcher versus 5,762 µs with v1.2.0. These are medians of three warmed, uncached passes over the same 1,200 distinct user agents sampled from the integration fixtures. Client Hints were prepared outside the timed loop.

### License

It's LGPLv3 like the original library.

### Install

```bash
go get github.com/archbottle/dd2@latest
```

Import path for the main API: `github.com/archbottle/dd2/pkg/detector`.

### High-level library API (what you probably want)

- **Create a detector**: `detector.New(opts...)`
- **Parse a UA**: `dd.Parse(userAgent, clientHints)`
- **Read results**:
  - `result.IsBot()`, `result.IsMobile()`, `result.IsDesktop()`, `result.IsTablet()`, `result.IsTV()`, `result.IsWearable()`
  - `result.GetBot()`, `result.GetClient()`, `result.GetOS()`
  - `result.GetDevice()`, `result.GetBrand()`, `result.GetModel()`
  - `result.GetFullInfo()` (matches the PHP `getInfoFromUserAgent()` structure)

Example:

```go
package main

import (
	"fmt"
	"net/http"

	"github.com/archbottle/dd2/pkg/clienthints"
	"github.com/archbottle/dd2/pkg/detector"
)

func main() {
	// It compiles all the regexes at startup, so make sure to reuse the detector instance.
	dd, err := detector.New()
	if err != nil {
		panic(err)
	}

	ua := "Mozilla/5.0 (...)"

	// Optional: build client hints from HTTP request headers.
	var hdr http.Header = http.Header{}
	hdr.Set("Sec-CH-UA", `"Chromium";v="120"`)
	hdr.Set("Sec-CH-UA-Mobile", "?0")
	hdr.Set("Sec-CH-UA-Platform", `"Linux"`)
	ch := clienthints.New(hdr)

	r := dd.Parse(ua, ch)

	if r.IsBot() {
		fmt.Printf("bot=%q\n", r.GetBot().Name)
		return
	}

	if c := r.GetClient(); c != nil {
		fmt.Printf("client=%s %s %s\n", c.Type, c.Name, c.Version)
	}
	if os := r.GetOS(); os != nil {
		fmt.Printf("os=%s %s (%s)\n", os.Name, os.Version, os.Platform)
	}

	fmt.Printf("device=%v brand=%q model=%q\n", r.GetDevice(), r.GetBrand(), r.GetModel())

	// PHP-shaped output:
	info := r.GetFullInfo()
	fmt.Printf("os_family=%q browser_family=%q\n", info.OSFamily, info.BrowserFamily)
}
```

### Detector options (behavior knobs)

Passed to `detector.New(...)`:

- **`detector.WithSkipBotDetection()`**: do not run bot detection.
- **`detector.WithDiscardBotInformation()`**: bot detection becomes a boolean check; detailed bot info is dropped.
- **`detector.WithRe2Only()`**: only use RE2-compatible patterns. For experimenting only, drops coverage to 5%.
- **`detector.WithIndexOnly()`**: use keyword-only candidate selection where supported. This can miss matches.
- **`detector.WithClientParserGating(...)`**: defaults to `ClientParserGatingExactOnly`. `ClientParserGatingFull` also skips parsers based on keywords and can miss clients.
- **`detector.WithFactoryOptions(...)`**: pass `pkg/common` factory options through to all parser factories.

### Experimental generated matcher

Use `detector.New(detector.WithGeneratedMatcher())` to load the embedded rule database. It shares a literal scan across parsers, checks candidates with bounded state machines and delegates ambiguous matches to the original regex engines. Some verification regexes are compiled on first use. Reuse the detector across requests.

After changing the YAML rules or compiler, regenerate and commit `pkg/detector/matcher.bin`:

```bash
go generate ./pkg/detector
go test ./pkg/detector -run '^TestCompiledParity$'
# Check detection fields against Matomo's expected outputs, then compare Go variants:
git submodule update --init php
go test ./pkg/detector -run '^TestParse$' -count=1
DD2_MATOMO=1 go test ./pkg/detector -run '^TestMatomoParity$' -timeout 30m
```

Compare the default detector, per-parser filters (`WithCompiledMatcher`), shared runtime filter (`WithSharedMatcher`) and generated database:

```bash
go test ./pkg/detector -run '^$' -bench '^BenchmarkParallelDetection$' -cpu=1,4,8 -benchmem
go test ./pkg/detector -run '^$' -bench '^BenchmarkDetectorStartup$' -benchtime=1x
```

### Client Hints

Package: `github.com/archbottle/dd2/pkg/clienthints`

- **`clienthints.New(http.Header)`**: build hints from request headers.
- **`clienthints.Factory(map[string]interface{})`**: accepts:
  - Standard headers (`Sec-CH-UA`, `Sec-CH-UA-Mobile`, …)
  - PHP `$_SERVER` style (`HTTP_SEC_CH_UA`, …)
  - JS `navigator.userAgentData`-style payloads (fixtures/tests use this sometimes)

Pass the resulting `*clienthints.ClientHints` into `dd.Parse(ua, ch)`.

### CLI (developer/compat tooling)

Entrypoint is `cmd/main.go`.

Run without a subcommand and you get the default “compat report” behavior:

```bash
go run ./cmd -format html
```

#### `compat-report` (default)

Purpose: run the Go implementation against the fixtures and generate a compatibility report.

```bash
# HTML report (default)
go run ./cmd -format html -o compatibility-report.html

# JSON report
go run ./cmd -format json -o compatibility-report.json

# Include all integration fixtures, using the generated matcher.
go run ./cmd -full -format html

# Generate HTML from an existing JSON file (no re-run)
go run ./cmd -format html -input compatibility-report.json -o compatibility-report.html
```

Flags:

- **`-format`**: `html` (default) or `json`
- **`-o`**: output path (default depends on format)
- **`-input`**: read JSON report from disk and render HTML from it
- **`-full`**: include the full parse integration test (slow)

Env:

- **`DD2_COMPAT_WORKERS`**: max parallelism for running the individual collectors.

#### `sample-full`

Purpose: run a deterministic sample of the full parse integration test (fast sanity check).

```bash
go run ./cmd sample-full -n 250
go run ./cmd sample-full -n 250 -index-only
go run ./cmd sample-full -n 250 -re2-only
go run ./cmd sample-full -n 250 -index-only -re2-only
```

Flags:

- **`-n`**: number of fixtures to sample (**required**)
- **`-index-only`**: pass `detector.WithIndexOnly()` into the detector
- **`-re2-only`**: pass `detector.WithRe2Only()` into the detector

Exit code is non-zero if any sampled case fails.

#### `serve`

Purpose: HTTP server for quick testing of device detection. Reads `User-Agent` and `Sec-CH-*` headers from incoming requests and returns full detection results as `text/plain` (pretty JSON).

```bash
# Start server on default port 8080
go run ./cmd serve

# Custom listen address and path
go run ./cmd serve -listen 127.0.0.1:8080 -path /detect

# With performance options
go run ./cmd serve -index-only
go run ./cmd serve -re2-only
```

Flags:

- **`-listen`**: listen address (default `:8080`)
- **`-path`**: HTTP path for detection endpoint (default `/detect`)
- **`-index-only`**: pass `detector.WithIndexOnly()` into the detector
- **`-re2-only`**: pass `detector.WithRe2Only()` into the detector

Example request:

```bash
curl http://127.0.0.1:8080/detect \
  -H 'User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36' \
  -H 'Sec-CH-UA: "Chromium";v="120"' \
  -H 'Sec-CH-UA-Mobile: ?0' \
  -H 'Sec-CH-UA-Platform: "Windows"'
```

Response includes:
- `user_agent`: the parsed User-Agent string
- `headers`: relevant headers (User-Agent and Sec-CH-*)
- `is_bot`, `is_mobile`, `is_desktop`, `is_tablet`, `is_tv`, `is_wearable`: boolean flags
- `bot`: bot information if detected (null otherwise)
- `full_info`: complete detection result matching PHP's `getInfoFromUserAgent()` structure

#### `resources`

Purpose: mapping/copy utilities for YAML resources between the `php/` subtree and the `go/` subtree, tracked via `resources.yaml`.

```bash
go run ./cmd resources gen
go run ./cmd resources sync
go run ./cmd resources check
```

Top-level flags:

- **`-root`**: repo root (defaults to auto-detected by walking up from cwd)
- **`-resources`**: path to `resources.yaml` (default: `<repoRoot>/resources.yaml`)

Subcommands:

- **`resources gen`**: generate `resources.yaml` mappings by scanning YAML files.
  - Flags: `-go-dir` (default `<root>/go`), `-php-dir` (default `<root>/php`), `-sha256` (default `true`)
- **`resources sync`**: copy mapped files from `from:` → `to:`.
  - Flags: `-dry-run`, `-check` (verify hashes after copying)
- **`resources check`**: verify mapped files match (sha256).

### Repo layout (what’s where)

- **`pkg/`**: Go implementation (import from here).
- **`regexes/`**: embedded runtime regex DB (compiled into the Go binary via `embed`).
- **`php/`**: PHP library + fixtures used for compatibility checking.
- **`cmd/`**: CLI entrypoint (compat reports, sampling, resource sync).
- **`resources.yaml`**: mapping file used by the `resources` command.
