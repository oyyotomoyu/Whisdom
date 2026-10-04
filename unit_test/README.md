# Backend Unit Tests

This folder holds the scripts that run Whisdom's backend (Go) unit tests and
the rules every test must follow.

## Running

```bash
./unit_test/run_all.sh              # every backend package
./unit_test/run_package.sh system   # one package: ai, apis, config, logs, storage, system, main
REPEAT=3 ./unit_test/run_all.sh     # run every test 3 times to prove they don't interfere
NO_RACE=1 ./unit_test/run_all.sh    # skip the race detector (faster; needs no cgo)
```

Each run writes its results to `unit_test/reports/<timestamp>-<label>-<random>/`:

| File | Contents |
|---|---|
| `test.log` | Full `go test -v` output, including the shuffle seed |
| `coverage.out` | Raw coverage profile |
| `coverage.txt` | Coverage per function |
| `untested.txt` | Functions with 0% coverage that aren't exempt (must be empty) |

The run fails if any test fails, or if any backend function has 0% coverage and
isn't listed in [coverage_exempt.txt](coverage_exempt.txt).

## Definition

A backend unit test exercises one function, or one HTTP handler through the
real router, using only in-process fakes. The rules:

1. **Every function is tested.** Each function in `server/` has at least one
   test that runs it. `run_all.sh` enforces this through function coverage.
2. **Correct and incorrect input.** Each function is tested with valid input
   and with every class of invalid input it can receive: empty values, missing
   IDs, wrong owners, malformed JSON, oversized values, path traversal, `nil`,
   canceled contexts, and failing dependencies. The test asserts that the
   function returns an error (or an HTTP 4xx/5xx), that it doesn't panic, and
   that it leaves state unchanged.
3. **Independent and unique.** A test never relies on data created by another
   test, on run order, or on anything that already exists on the machine. Each
   test creates its own:
   - store (`system.NewStore`) and log service
   - directories (`t.TempDir()`, which is unique and removed automatically)
   - users, with unique emails from `uniqueEmail(t)`
   - HTTP servers (`httptest.NewServer`, on a random free port)
   - environment variables (`t.Setenv`, restored automatically)

   That means a test can never fail with "already exists" or "not found"
   because of leftover data. The scripts run tests in random order
   (`-shuffle=on`) and with the cache disabled (`-count`) so a hidden
   dependency fails right away.
4. **No external services.** Tests never contact a real Ollama runtime, the
   internet, or fixed ports. Model, embedder, and RAG backends are faked or
   served by `httptest`.
5. **No sleeping on guesses.** Background work (material processing,
   training jobs) is awaited with `waitFor`, which polls a condition with a
   deadline, rather than a fixed sleep.

## Where the tests live

Go only allows tests of unexported functions from inside the same package, so
test files sit next to the code they test: `server/<package>/<file>_test.go`.
This folder holds only the runner scripts, the exemption list, and the
reports.

## Reproducing a shuffled failure

`test.log` prints the shuffle seed used for each package
(`-test.shuffle 1712345678`). To replay the same order:

```bash
cd server && go test -count=1 -shuffle=1712345678 ./system/
```
