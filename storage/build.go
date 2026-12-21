package storage

import (
	"bytes"
	"compress/flate"
	"fmt"
	"hash/crc32"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/PratikkJadhav/Warden/bloom"
	"github.com/PratikkJadhav/Warden/tokenizer"
)

// const MaxBlockRawSize = 256 << 20 // 256 MiB

type builtBlock struct {
	filterBytes []byte
	k           uint32
	blockData   []byte
	dataCRC     uint32
	rawSize     uint32
	minTS       int64
	maxTS       int64
	rowCount    uint64
	err         error
}

func compressBlock(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(raw); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// extractTimestamp parses a leading non-negative integer timestamp (up to 18 digits) before the first space.
func extractTimestamp(line string) (int64, bool) {
	var ts int64
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		if i == 18 {
			return 0, false
		}
		ts = ts*10 + int64(line[i]-'0')
		i++
	}
	if i == 0 || i == len(line) || line[i] != ' ' {
		return 0, false
	}
	return ts, true
}

func buildBlock(blockLines []string) builtBlock {
	distinctTokens := make(map[string]struct{})
	var minTS, maxTS int64
	hasTS := false

	for _, line := range blockLines {
		if ts, ok := extractTimestamp(line); ok {
			if !hasTS {
				minTS, maxTS = ts, ts
				hasTS = true
			} else {
				if ts < minTS {
					minTS = ts
				}
				if ts > maxTS {
					maxTS = ts
				}
			}
		}

		tokens := tokenizer.Tokenize(line)
		for _, token := range tokens {
			distinctTokens[token] = struct{}{}
		}
	}

	filter := bloom.NewBloom(uint32(len(distinctTokens)), 0.0005)
	for token := range distinctTokens {
		filter.Add([]byte(token))
	}

	rawData := []byte(strings.Join(blockLines, "\n"))
	if len(rawData) > MaxBlockRawSize {
		return builtBlock{err: fmt.Errorf("block raw size %d exceeds maximum %d", len(rawData), MaxBlockRawSize)}
	}

	compressedData, err := compressBlock(rawData)
	if err != nil {
		return builtBlock{err: err}
	}

	return builtBlock{
		filterBytes: filter.Bytes(),
		k:           uint32(filter.K()),
		blockData:   compressedData,
		dataCRC:     crc32.ChecksumIEEE(compressedData),
		rawSize:     uint32(len(rawData)),
		minTS:       minTS,
		maxTS:       maxTS,
		rowCount:    uint64(len(blockLines)),
	}
}

func BuildSegment(dir string, lines []string, linesPerBlock int) (path string, err error) {
	if linesPerBlock <= 0 {
		return "", fmt.Errorf("linesPerBlock must be greater than zero")
	}

	// 1. Create store
	s, err := newStore(dir)
	if err != nil {
		return "", err
	}
	completed := false

	defer func() {
		s.close()

		if !completed {
			os.Remove(s.path)
		}
	}()

	// 2. Build blocks in parallel
	numBlocks := (len(lines) + linesPerBlock - 1) / linesPerBlock
	results := make([]builtBlock, numBlocks)

	workers := runtime.NumCPU()
	if workers > numBlocks && numBlocks > 0 {
		workers = numBlocks
	}

	jobs := make(chan int, workers*2)
	var wg sync.WaitGroup

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				start := idx * linesPerBlock
				end := min(start+linesPerBlock, len(lines))
				results[idx] = buildBlock(lines[start:end])
			}
		}()
	}

	for i := 0; i < numBlocks; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	// 3. Write blocks sequentially to keep deterministic layout
	entries := make([]DirectoryEntry, numBlocks)

	for i, blk := range results {
		if blk.err != nil {
			return "", blk.err
		}
		filterOffset, err := s.appendAlignedFilter(blk.filterBytes)
		if err != nil {
			return "", err
		}

		dataOffset, err := s.append(blk.blockData)
		if err != nil {
			return "", err
		}

		entries[i] = DirectoryEntry{
			FilterOffset: uint64(filterOffset),
			FilterSize:   uint64(len(blk.filterBytes)),
			K:            blk.k,
			DataOffset:   uint64(dataOffset),
			DataSize:     uint64(len(blk.blockData)),
			MinTimestamp: blk.minTS,
			MaxTimestamp: blk.maxTS,
			RowCount:     blk.rowCount,
			DataCRC:      blk.dataCRC,
			RawSize:      blk.rawSize,
		}
	}

	// 4. Finalize segment
	if err := s.Finalize(entries); err != nil {
		return "", err
	}

	completed = true
	return s.path, nil
}
