# Architecture

Whisdom is a self-hosted private AI platform for businesses that want to build an internal AI assistant using their own documents, media, and human corrections.

The system is designed around four core goals:

* **Private deployment** - company data stays inside the organization's own server or private infrastructure.
* **Simple operation** - small teams should be able to run the platform without deep AI infrastructure knowledge.
* **Expandable knowledge** - documents, media, and corrections can continuously improve the assistant.
* **Model flexibility** - the system should support local open models and avoid permanent dependency on one provider.

---

# Technology Stack

## Client

The frontend is built with **React**.

The client must support:

* Mobile browsers
* Tablet browsers
* Desktop browsers
* Responsive layouts for both small and large screens

The frontend communicates only with the backend through REST APIs. It must not directly access the database, model runtime, vector database, or file storage.

## Server

The backend is a **Go web server**.

The server is responsible for:

* Account authentication
* Permission checks
* REST API routing
* Material upload and management
* Knowledge processing
* RAG orchestration
* AI inference requests
* Training and correction workflows
* Audit logging

## Model

The default local model target is **Gemma 4**.

The model layer should be abstracted so the platform can later support different model backends, model sizes, or inference runtimes without rewriting the whole application.

AI compute and model capability are central architecture concerns. The platform should let deployments choose a model/runtime combination that matches available VRAM, RAM, latency targets, context requirements, and expected concurrent usage.

Possible model responsibilities include:

* Chat response generation
* Document-aware question answering
* Summarization
* Classification
* Human correction usage
* Optional fine-tuning or adapter training

---

# System Structure

```text
Mobile / PC
    ↓
React Frontend
    ↓
REST API
    ↓
Backend Server
    ↓
┌──────┼─────────┐
│      │         │
帳號   素材庫     AI / RAG
權限   文件媒體   訓練 / 推論
```

## Main Areas

### 帳號 / 權限

The account and permission system controls who can access each function.

Responsibilities:

* Login and logout
* User identity
* Role management
* Permission validation
* Session or token handling
* API-level authorization

Permission checks must always happen on the backend. Frontend checks are only for user experience.

### 素材庫 / 文件媒體

The material library, also called the **library**, stores the approved company knowledge sources the AI is allowed to use.

Every AI answer must be grounded in this library. If the library does not contain relevant information for a user question, the system should say it cannot answer from the library instead of using the model's general knowledge.

Supported material types may include:

* PDF
* DOCX
* TXT
* Markdown
* CSV
* XLSX
* PPTX
* Images
* Audio files

Material processing may include:

* File validation
* File storage
* Text extraction
* OCR for images
* Speech-to-text for audio
* Normalization
* Chunking
* Embedding
* Indexing into a vector database

### AI / RAG / 訓練 / 推論

The AI layer combines the local model with business knowledge from the library.

RAG should be used for frequently changing information such as:

* SOPs
* Product manuals
* Company policies
* Customer support procedures
* Internal documentation

Training or fine-tuning should be used only when the company wants to change model behavior, such as:

* Preferred answer style
* Company terminology
* Repeated correction patterns
* Domain-specific response behavior

---

# Build And Development

Whisdom should use **Makefile** commands as the main build and development interface.

Developers should not need to remember separate frontend and backend commands for normal work. The root `Makefile` should call the correct commands inside the React client and Go server.

## Root Build Structure

Recommended project structure:

```text
Whisdom/
├── Makefile
├── client/
│   ├── Makefile
│   ├── package.json
│   └── src/
├── server/
│   ├── Makefile
│   ├── go.mod
│   └── main.go
├── odm/            # ODM branding: theme.json and customizable images (see docs/client.md)
└── docs/
```

## Root Makefile Commands

The root `Makefile` should provide the common commands for the whole project:

```text
make install      # install frontend and backend dependencies
make dev          # run local frontend and backend development servers
make build        # build frontend and backend
make test         # run frontend and backend tests
make lint         # run lint and format checks
make clean        # remove build artifacts
make server       # run only the Go backend
make client       # run only the React frontend
make docs         # validate or format documentation when tooling exists
```

## Client Makefile

The `client/Makefile` should wrap React commands.

Example commands:

```text
make install
make dev
make build
make test
make lint
make clean
```

The client build output should be static files that the Go server can serve in production.

## Server Makefile

The `server/Makefile` should wrap Go commands.

Example commands:

```text
make install      # go mod download, then ensure-ollama
make ensure-ollama # check for a local Ollama runtime and pull the configured models
make run
make build
make test
make lint
make clean
```

The server build should produce a deployable binary.

### Ollama prerequisite

Real AI chat requires a local [Ollama](https://ollama.com) runtime; without it the server falls back to a stub model that never calls a real LLM. `make install` (which `make install` at the repo root also triggers) checks for `ollama` on PATH, prints OS-specific install instructions if it's missing, and otherwise pulls the chat and embedding models configured in `config/default.json` (`model.name` and `model.embedding_model`). Re-run `make -C server ensure-ollama` after installing Ollama to pull the models.

## Production Build

Production build flow:

```text
make build
    ↓
Build React frontend
    ↓
Copy or embed frontend static files for server delivery
    ↓
Build Go server binary
    ↓
Deploy binary, config, model runtime, and data directories
```

The production server should serve:

* REST APIs
* Static React frontend files
* Uploaded material access only through protected APIs

The production server must not expose model files, training files, logs, or private material directories as public static files.

## Development Run

Development flow:

```text
make dev
    ↓
Start Go backend
    ↓
Start React dev server
    ↓
React frontend calls backend REST API
```

The development setup should make local testing easy while preserving the same API paths used in production.

---

# Minimum Server Hardware

The platform should define a lowest practical server PC target that can run the web server, database, file processing, vector search, and local Gemma 4 inference.

## Hardware Tiers

| Tier | Users | GPU | RAM | Storage | Suggested model | Expected speed |
|------|-------|-----|-----|---------|-----------------|----------------|
| 0. Demo / Trial | 1–3, proof of concept | No GPU needed; an 8-core CPU is enough | 16 GB | 256 GB SSD | `gemma3:4b` | Slow (about 5–10 characters per second), but usable |
| 1. Small | 1–10 | 12 GB VRAM (e.g. RTX 3060 12GB) | 32 GB | 512 GB–1 TB SSD | `gemma3:12b` | Smooth |
| 2. Medium | 10–50 | 16–24 GB VRAM | 64 GB | 1–2 TB SSD | `gemma3:12b` with several requests at once, or `gemma3:27b` | Very smooth |
| 3. Large | 50+ | 24–32 GB VRAM or more, or multiple GPUs | 128 GB | 2 TB+ SSD | `gemma3:27b` or larger | Run the model on its own dedicated machine |

Tier 1 is the lowest practical target for daily production use. See [hardware.md](hardware.md) for the full specification of each tier.

## Notes

Actual hardware requirements depend on:

* Gemma 4 model size
* Target model capability
* Quantization level
* Context length
* Number of concurrent users
* Document volume
* Embedding model choice
* Whether training runs on the same machine

For the lowest-cost deployment, training and heavy indexing can be scheduled during off-hours, while regular chat inference remains available during business hours.
