# Hardware

Whisdom is designed to run as a self-hosted private AI platform on a company-owned server PC or private VM. The hardware target should be low enough for small businesses to afford, but strong enough to run the Go server, React frontend hosting, database, file processing, vector search, and local model inference.

The default local model target is **Gemma 4**.

AI compute is the primary hardware sizing factor. The target model capability, model size, quantization level, context length, response latency, and number of concurrent AI requests should drive the hardware plan before secondary workloads are sized.

---

# Hardware Tiers

Pick the tier that matches the number of users. The suggested model is the Ollama model tag to run on that hardware.

| Tier | Users | GPU | RAM | Storage | Suggested model | Expected speed |
|------|-------|-----|-----|---------|-----------------|----------------|
| 0. Demo / Trial | 1–3, proof of concept | No GPU needed; an 8-core CPU is enough | 16 GB | 256 GB SSD | `gemma3:4b` | Slow (about 5–10 characters per second), but usable |
| 1. Small | 1–10 | 12 GB VRAM (e.g. RTX 3060 12GB) | 32 GB | 512 GB–1 TB SSD | `gemma3:12b` | Smooth |
| 2. Medium | 10–50 | 16–24 GB VRAM | 64 GB | 1–2 TB SSD | `gemma3:12b` with several requests at once, or `gemma3:27b` | Very smooth |
| 3. Large | 50+ | 24–32 GB VRAM or more, or multiple GPUs | 128 GB | 2 TB+ SSD | `gemma3:27b` or larger | Run the model on its own dedicated machine |

## Tier 0 — Demo / Trial

```text
CPU:      8-core modern x86_64 or ARM64 processor
RAM:      16 GB
GPU:      None (CPU inference)
Storage:  256 GB SSD
Model:    gemma3:4b
```

For demos, trials, and proofs of concept with 1–3 people. Responses are slow (about 5–10 characters per second) but usable. Not intended for daily production use.

## Tier 1 — Small

```text
CPU:      8-core modern x86_64 or ARM64 processor
RAM:      32 GB
GPU:      NVIDIA GPU with 12 GB VRAM (e.g. RTX 3060 12GB)
Storage:  512 GB–1 TB NVMe SSD
Model:    gemma3:12b
```

For small teams of 1–10 users. Chat responses are smooth. Schedule heavy indexing and training jobs outside work hours.

## Tier 2 — Medium

```text
CPU:      12-core or better modern processor
RAM:      64 GB
GPU:      NVIDIA GPU with 16–24 GB VRAM
Storage:  1–2 TB NVMe SSD
Model:    gemma3:12b (several concurrent requests) or gemma3:27b
```

For 10–50 users. Run `gemma3:12b` to serve several requests at the same time, or `gemma3:27b` for higher quality answers; either runs very smoothly.

## Tier 3 — Large

```text
CPU:      16-core or better processor
RAM:      128 GB
GPU:      24–32 GB VRAM or more, or multiple GPUs
Storage:  2 TB+ NVMe SSD
Model:    gemma3:27b or larger
```

For 50+ users. Run model inference on its own dedicated machine, separate from the Whisdom server (see [Scaling Options](#scaling-options)).

---

# Hardware Responsibilities

Whisdom server hardware must support several workloads at the same time:

* Go backend API server
* Static frontend hosting
* User database
* File storage
* Material processing
* OCR or speech-to-text when enabled
* Embedding generation
* Vector database search
* RAG context assembly
* Gemma 4 inference
* Log writing and log search
* Optional training or adapter jobs

The AI model is normally the heaviest part of the system. GPU VRAM has the biggest effect on model size, context length, and response speed.

When hardware resources are limited, preserve reliable chat inference first. Training, large embedding batches, OCR, audio transcription, and heavy indexing can be delayed, scheduled off-hours, or moved to another machine.

---

# CPU

Tier 0–1:

```text
8 cores
```

Tier 2–3:

```text
12 cores or more (16+ for Tier 3)
```

On Tier 0 the CPU also runs the model, so all 8 cores matter.

CPU is used for:

* API handling
* Authentication
* File processing
* Text extraction
* Database work
* Vector database coordination
* Background jobs
* Compression and cleanup

If OCR, audio transcription, or CPU-based embedding is used, more CPU cores will help.

---

# Memory

```text
Tier 0 (Demo):    16 GB RAM
Tier 1 (Small):   32 GB RAM
Tier 2 (Medium):  64 GB RAM
Tier 3 (Large):   128 GB RAM
```

RAM is used for:

* Operating system
* Go backend
* Database
* Vector database
* File processing
* Embedding batches
* Model runtime buffers
* Concurrent requests

Running the model, vector database, and document processing on the same machine requires enough RAM headroom. The server should avoid using swap during normal chat usage.

---

# GPU

```text
Tier 0 (Demo):    No GPU (CPU inference, gemma3:4b)
Tier 1 (Small):   12 GB VRAM, e.g. RTX 3060 12GB (gemma3:12b)
Tier 2 (Medium):  16–24 GB VRAM (gemma3:12b concurrent, or gemma3:27b)
Tier 3 (Large):   24–32 GB+ VRAM or multiple GPUs (gemma3:27b or larger)
```

GPU is used for:

* Local Gemma 4 inference
* Faster embedding generation when supported
* Optional fine-tuning or adapter training

VRAM affects:

* Model size
* Model capability
* Quantization choice
* Context length
* Response speed
* Number of concurrent model requests
* Whether training can run locally

If the GPU has limited VRAM, use quantized inference, choose a smaller model variant, reduce context length, limit concurrent model requests, and keep training jobs separate from live chat usage.

---

# Storage

```text
Tier 0 (Demo):    256 GB SSD
Tier 1 (Small):   512 GB–1 TB NVMe SSD
Tier 2 (Medium):  1–2 TB NVMe SSD
Tier 3 (Large):   2 TB+ NVMe SSD
```

Storage is used for:

* Original uploaded files
* Extracted text
* Chunked material
* Embeddings
* Vector database files
* Conversation history
* Correction datasets
* Training material path
* Model files
* Logs
* Backups

NVMe SSD is strongly preferred because material processing, vector indexing, and model loading can be slow on HDD storage.

Recommended storage layout:

```text
/opt/whisdom/
├── data/
│   ├── database/
│   ├── vector/
│   ├── materials/
│   ├── extracted/
│   ├── corrections/
│   └── training/
├── models/
├── log/
└── backup/
```

The training material path stored in server config should point to a controlled location such as:

```text
/opt/whisdom/data/training/
```

The server must validate and normalize this path before using it.

---

# Network

Minimum:

```text
Gigabit Ethernet
```

Recommended:

```text
Gigabit Ethernet or better
```

Network is used for:

* Browser access from mobile and PC
* Uploading training materials
* Admin access
* Backups to another machine
* Optional updates or external integrations

For a private company deployment, the server should normally run inside the company's trusted network or behind a secure VPN.

---

# Operating System

Recommended:

```text
Linux server distribution
```

Examples:

* Ubuntu Server
* Debian
* Rocky Linux

The OS should support:

* Go server runtime
* NVIDIA GPU drivers
* CUDA-compatible model runtime when needed
* System service management
* Firewall configuration
* Scheduled backups
* Log rotation or monitoring

---

# Deployment Sizes

## Demo / Trial

```text
Users:      1-3
Documents:  Small
Hardware:   Tier 0
```

Good for evaluating Whisdom before buying a GPU server.

## Small Team

```text
Users:      1-10
Documents:  Small to medium
Hardware:   Tier 1
```

Use RAG for knowledge. Schedule heavy indexing and training jobs outside work hours.

## Growing Team

```text
Users:      10-50
Documents:  Medium to large
Hardware:   Tier 2
```

Use background queues for material processing. Monitor GPU memory, response latency, and storage growth.

## Larger Internal Deployment

```text
Users:      50+
Documents:  Large
Hardware:   Tier 3, with model inference on a dedicated machine
```

Consider separating:

* API server
* Database
* Vector database
* Model inference server
* Training machine
* Backup storage

---

# Scaling Options

Whisdom should start as a single-server deployment, but the architecture should allow services to split later.

Possible split:

```text
React Frontend + Go API
        ↓
Database Server
        ↓
Vector Database
        ↓
Model Inference Server
        ↓
Training Server
```

Single-server deployment is simpler and cheaper. Multi-server deployment improves performance and reliability when the company grows.

---

# Backup Requirements

The server should back up:

* User database
* Conversation history
* Uploaded materials
* Extracted text
* Vector index or rebuild metadata
* Corrections
* Config
* Logs within retention policy

Backups should not include:

* Plaintext passwords
* Temporary upload files
* Expired tokens
* Unneeded cache files

Backups should be encrypted when stored outside the server.

---

# Monitoring

The server should monitor:

* CPU usage
* RAM usage
* GPU utilization
* GPU VRAM usage
* Disk usage
* API latency
* Model response latency
* Failed logins
* Material processing failures
* Training job failures
* Log write failures

The log system is important for operational debugging and audit history, but hardware-level monitoring should also be available.

---

# Hardware Decision Rule

Choose hardware based on:

* Gemma 4 model size
* Quantization level
* Expected concurrent users
* Document volume
* Required response speed
* Whether training runs on the same server
* Whether OCR or audio transcription is enabled

When uncertain, prioritize:

1. More GPU VRAM
2. More RAM
3. NVMe SSD capacity
4. More CPU cores

GPU VRAM is usually the first limit for local AI inference.
