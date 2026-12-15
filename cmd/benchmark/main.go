package main

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"time"

	"github.com/PratikkJadhav/Warden/storage"
)

const (
	totalLines    = 2_000_000
	linesPerBlock = 100
)

func main() {
	rng := rand.New(rand.NewSource(1))

	words := []string{
		"error", "payment", "timeout", "database",
		"request", "service", "connection", "failed",
		"success", "user", "login", "server",
	}

	fmt.Printf("Generating %d log lines...\n", totalLines)

	lines := make([]string, totalLines)

	baseTS := int64(1700000000000)

	for i := range lines {
		word1 := words[rng.Intn(len(words))]
		word2 := words[rng.Intn(len(words))]
		word3 := words[rng.Intn(len(words))]

		lines[i] = fmt.Sprintf(
			"%d INFO service=%s action=%s status=%s request=%d trace_id=tr-%012d host=prod-ap-south-1a-node-04 env=production path=/api/v2/payments/checkout/confirm latency_ms=%d msg=processed_downstream_gateway_response_successfully_with_retry_budget_intact",
			baseTS+int64(i), word1, word2, word3, i, i, i%250,
		)
	}

	// Plant a unique token in a known block.
	needle := "needle0001"
	needleLine := 50

	lines[needleLine] = fmt.Sprintf(
		"%d ERROR payment timeout %s request=%d",
		baseTS+int64(needleLine), needle, needleLine,
	)

	// Create benchmark directory.
	dir := "./benchmark-data"

	if err := os.MkdirAll(dir, 0755); err != nil {
		panic(err)
	}

	segmentPath := filepath.Join(dir, "seg-000001.dat")

	// Remove an older benchmark segment, if present.
	if err := os.Remove(segmentPath); err != nil && !os.IsNotExist(err) {
		panic(err)
	}

	// Build segment and measure indexing time.
	fmt.Println("Building segment...")

	buildStart := time.Now()

	path, err := storage.BuildSegment(dir, lines, linesPerBlock)
	if err != nil {
		panic(err)
	}

	buildDuration := time.Since(buildStart)

	linesPerSecond := float64(totalLines) / buildDuration.Seconds()

	info, err := os.Stat(path)
	if err != nil {
		panic(err)
	}

	totalBlocks := (totalLines + linesPerBlock - 1) / linesPerBlock

	fmt.Println("\n========== BUILD RESULTS ==========")
	fmt.Printf("Lines:              %d\n", totalLines)
	fmt.Printf("Blocks:             %d\n", totalBlocks)
	fmt.Printf("Build time:         %v\n", buildDuration)
	fmt.Printf("Indexing speed:     %.0f lines/sec\n", linesPerSecond)
	fmt.Printf("Segment size:       %.2f MB\n", float64(info.Size())/(1024*1024))

	seg, err := storage.OpenSegment(path)
	if err != nil {
		panic(err)
	}
	defer seg.Close()

	// Benchmark searches.
	type benchQuery struct {
		label string
		query string
		minTS int64
		maxTS int64
	}

	queries := []benchQuery{
		{label: needle, query: needle},
		{label: "error (all time)", query: "error"},
		{label: "error (5% window)", query: "error", minTS: baseTS + 500_000, maxTS: baseTS + 599_999},
	}

	fmt.Println("\n========== QUERY RESULTS ==========")

	for _, q := range queries {
		// Warm-up search.
		_, _, err := seg.SearchRange(q.query, q.minTS, q.maxTS)
		if err != nil {
			panic(err)
		}

		// Measure multiple runs.
		const iterations = 5

		var totalDuration time.Duration
		var matches int
		var blocksRead int

		for i := 0; i < iterations; i++ {
			start := time.Now()

			result, read, err := seg.SearchRange(q.query, q.minTS, q.maxTS)
			if err != nil {
				panic(err)
			}

			totalDuration += time.Since(start)
			matches = len(result)
			blocksRead = read
		}

		averageDuration := totalDuration / iterations

		fmt.Printf("\nQuery:              %s\n", q.label)
		fmt.Printf("Matches:            %d\n", matches)
		fmt.Printf("Blocks read:        %d / %d\n", blocksRead, totalBlocks)
		fmt.Printf("Average query time: %v\n", averageDuration)
	}
}
