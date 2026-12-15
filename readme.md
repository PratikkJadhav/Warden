# Warden

Warden is an append-only log search engine written in Go. It uses cache-line-aligned blocked Bloom filters, per-block timestamp pruning, and per-block compression to answer needle-in-haystack queries without maintaining a full inverted index.

## Why Bloom Filters?

An exact inverted index over high-cardinality log fields (request IDs, trace IDs, UUIDs) grows to roughly the size of the raw data and turns ingest into random writes. Warden stores immutable segments instead:

* **Needle queries** prune blocks using per-block blocked Bloom filters (`"no"` is certain, `"maybe"` triggers a verification read).

* **Common-word queries** (e.g. `error`) cannot be pruned by Bloom filters, so they rely on exact per-block `[min_ts, max_ts]` metadata pruning plus a zero-allocation token verification scan.

## Architecture & File Layout

Each segment is a single little-endian file:

```
[ filters (64-byte aligned) ][ compressed block data ][ directory (60 B / entry) ][ footer (32 B) ]

```

* **Blocked Bloom filters (`bloom/`):** 512-bit (64-byte) cache-line blocks. Every probe reads a single 64-byte line and hashes each of the `k` bit positions independently.

* **Compressed blocks (`storage/`):** Blocks are compressed independently using `compress/flate` (`flate.BestSpeed`) and built in parallel across CPU cores.

* **Directory & Footer (`storage/`):** Each 60-byte directory entry stores filter/data offsets and sizes, `K`, `MinTimestamp`, `MaxTimestamp`, and `RowCount`. The 32-byte footer stores the `WARDEN01` magic, version, directory offset, entry count, and a CRC32 checksum over the directory.

* **Verification (`tokenizer/`):** `ContainsAllTokens` verifies surviving blocks with an in-place ASCII scan and a `uint64` bitmask (zero heap allocations per line).

### Measured Bloom Filter Rates

Measured on 1M inserted keys and 1M never-inserted probes:

| Target FPR | Bits / Token | Measured FPR | 
| ----- | ----- | ----- | 
| 5% | 6.22 | 5.19% | 
| 0.1% | 14.35 | 0.165% | 
| 0.1% | 15.79 | 0.097% | 

*(Double hashing inside a 512-bit line measured 0.29% at 14.35 bits/token vs. 0.165% with independent bit hashing.)*

## Benchmark Results

All measurements were taken on **2,000,000 synthetic log lines** on WSL2 ext4 (warm page cache, 5-run average per query, block Bloom target `p = 0.0005`).

### 1. Optimization Progression (Short Lines, 100 Lines/Block = 20,000 Blocks)

| Stage | Segment Size | Build Speed | `needle0001` (blocks read) | `error` all time (20k blocks) | `error` 5% window (1k blocks) | 
| ----- | ----- | ----- | ----- | ----- | ----- | 
| Baseline (reopen per probe) | 130.36 MB | 201.6K lines/s | 180.3 ms (12) | 5.19 s | — | 
| Keep file open (`OpenSegment`) | 130.36 MB | 311.8K lines/s | 25.6 ms (12) | 3.80 s | — | 
| Zero-alloc matcher (`ContainsAllTokens`) | 130.36 MB | 323.7K lines/s | 31.7 ms (12) | 578.9 ms | — | 
| Per-block timestamps (`SearchRange`) | 160.72 MB | 293.8K lines/s | 23.0 ms (20) | 655.3 ms | 33.5 ms | 
| Parallel block building | 160.72 MB | 430.1K lines/s | 22.6 ms (20) | 774.1 ms | 51.5 ms | 

### 2. Block-Size Sweep (Pre-`OpenSegment`, Short Lines)

| `linesPerBlock` | Total Blocks | Build Speed | `needle0001` (blocks read) | `error` all time | 
| ----- | ----- | ----- | ----- | ----- | 
| 100 | 20,000 | 201.6K lines/s | 180.3 ms (12) | 5.19 s | 
| 1,000 | 2,000 | 291.9K lines/s | 22.1 ms (3) | 4.71 s | 
| 10,000 | 200 | 370.4K lines/s | 23.4 ms (1) | 3.87 s | 

### 3. Realistic \~300-Byte Lines: Uncompressed vs. `compress/flate` (20,000 Blocks)

| Configuration | Segment Size | Build Time | Build Speed | `needle0001` (12 blocks) | `error` all time | `error` 5% window | 
| ----- | ----- | ----- | ----- | ----- | ----- | ----- | 
| Uncompressed | 557.53 MB | 35.82 s | 55.8K lines/s | 54.7 ms | 2.19 s | 80.7 ms | 
| `compress/flate` (`BestSpeed`) | **64.79 MB (\~8.6x)** | **10.93 s** | **182.9K lines/s** | **24.8 ms** | 3.76 s | 296.8 ms | 

## Running Tests & Benchmarks

```
# Run unit and brute-force equivalence tests
go test ./...

# Run the 2M-line build and query benchmark
go run ./cmd/benchmark

```

## Project Structure

```
bloom/          Blocked 512-bit Bloom filter implementation and FPR tests
tokenizer/      Tokenizer and zero-allocation ContainsAllTokens matcher
storage/        Segment writer, reader, directory, footer, compression, and search
cmd/benchmark/  2M-line synthetic benchmark runner

```