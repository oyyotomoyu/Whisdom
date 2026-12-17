# Whisdom Windows Installer

Builds a single `WhisdomSetup.exe` that a non-technical user can double-click:
it installs Whisdom, downloads and installs Ollama automatically if it's
missing, pulls the chat and embedding models, and creates a shortcut that
starts everything and opens the browser.

## Building it

Requires [Inno Setup](https://jrsoftware.org/isinfo.php) (`scoop install
extras/inno-setup`, or download from the website).

```powershell
make build          # from the repo root: builds client + server, embeds the UI
ISCC installer\whisdom.iss
```

Output: `installer\dist\WhisdomSetup.exe`.

## What it does

1. Installs `whisdom-server.exe` (UI embedded), `config\default.json`, and
   `whisdom-launcher.bat` to `%LOCALAPPDATA%\Whisdom` (no admin rights
   needed).
2. If Ollama isn't found, downloads the official installer and runs it
   (the user clicks through its normal wizard).
3. Pulls `gemma3:1b` and `nomic-embed-text` via `ollama pull` (safe/fast to
   re-run if already present).
4. Generates a one-time random admin password + JWT secret into `.env` next
   to the binary (so login credentials, and login sessions, stay stable
   across restarts instead of being re-randomized every time), and writes
   them to `README-first-run.txt` in the install folder so the user can look
   them up again later.
5. Creates Start Menu + Desktop shortcuts to `whisdom-launcher.bat`, which
   starts Ollama (if not already running) + the server, then opens
   `http://127.0.0.1:8081/` in the default browser.

If Ollama can't be auto-installed (no internet, `curl` unavailable), the
installer tells the user to install it manually from ollama.com and run
`ollama pull gemma3:1b` / `ollama pull nomic-embed-text` themselves — Whisdom
still installs either way, it just won't have real AI chat until that's done.

## Known limitations

- Tested end-to-end on this dev machine with Ollama already present (the
  "already installed, just pull models" path) via several full silent
  install/uninstall cycles, including verifying the generated login
  credentials actually work. The "Ollama completely missing → download +
  install" path is implemented the same way (same Exec/logging pattern) but
  hasn't been exercised on a machine with no prior Ollama install.
- Only the single seeded administrator account persists via `.env`. Any
  additional users created through Settings > Users are still stored
  in-memory only and are lost on server restart (a separate, pre-existing
  limitation of the backend's in-memory store, not something this installer
  introduces or fixes).
