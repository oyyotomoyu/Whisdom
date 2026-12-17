BINARY := whisdom-server
ifeq ($(OS),Windows_NT)
BINARY := whisdom-server.exe
endif

# Must match config/default.json's model.name / model.embedding_model.
OLLAMA_MODEL := gemma3:1b
OLLAMA_EMBED_MODEL := nomic-embed-text

.PHONY: install run build test lint clean ensure-ollama

install:
	go mod download
	@$(MAKE) ensure-ollama

# Real AI chat needs a local Ollama runtime with the chat + embedding models
# pulled; without it the server falls back to a stub model. This never fails
# `make install` itself — Ollama setup is reported, not forced, so `go mod
# download` always completes.
ensure-ollama:
	@if ! command -v ollama >/dev/null 2>&1; then \
		echo ""; \
		echo "NOTE: Whisdom's AI chat needs a local Ollama runtime (https://ollama.com), not found on PATH."; \
		case "$$(uname -s)" in \
			Darwin) echo "  Install with: brew install ollama" ;; \
			Linux)  echo "  Install with: curl -fsSL https://ollama.com/install.sh | sh" ;; \
			MINGW*|MSYS*|CYGWIN*) \
				echo "  Install from: https://ollama.com/download/windows"; \
				echo "  (or via scoop: scoop bucket add extras && scoop install extras/ollama-full)" ;; \
			*) echo "  See: https://ollama.com/download" ;; \
		esac; \
		echo "  Then re-run: make -C server ensure-ollama"; \
		echo ""; \
		exit 0; \
	fi; \
	if ! ollama list >/dev/null 2>&1; then \
		echo "NOTE: Ollama is installed but its service isn't running."; \
		echo "  Start it (e.g. 'ollama serve', or launch the Ollama app), then re-run: make -C server ensure-ollama"; \
		exit 0; \
	fi; \
	echo "Pulling required Ollama models ($(OLLAMA_MODEL), $(OLLAMA_EMBED_MODEL))..."; \
	ollama pull $(OLLAMA_MODEL); \
	ollama pull $(OLLAMA_EMBED_MODEL)

run:
	go run .

build:
	CGO_ENABLED=0 go build -o bin/$(BINARY) .

test:
	go test ./...

lint:
	@fmtout="$$(gofmt -l .)"; \
	if [ -n "$$fmtout" ]; then \
		echo "gofmt needs to be run on:"; echo "$$fmtout"; exit 1; \
	fi
	go vet ./...

clean:
	rm -rf bin
