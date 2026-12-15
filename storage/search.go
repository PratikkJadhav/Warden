package storage

import (
	"fmt"
	"strings"

	"github.com/PratikkJadhav/Warden/tokenizer"
)

func Search(path string, query string) (matches []string, blocksRead int, err error) {
	seg, err := OpenSegment(path)
	if err != nil {
		return nil, 0, err
	}
	defer seg.Close()

	return seg.Search(query)
}

func (s *Segment) Search(query string) (matches []string, blocksRead int, err error) {
	return s.SearchRange(query, 0, 0)
}

func (s *Segment) SearchRange(query string, minTS, maxTS int64) (matches []string, blocksRead int, err error) {
	// 1. Tokenize query
	queryTokens := tokenizer.Tokenize(query)
	if len(queryTokens) == 0 {
		return nil, 0, fmt.Errorf("query contains no searchable tokens")
	}

	// Remove duplicate query tokens.
	uniqueTokens := make(map[string]struct{})
	var tokens []string

	for _, token := range queryTokens {
		if _, exists := uniqueTokens[token]; !exists {
			uniqueTokens[token] = struct{}{}
			tokens = append(tokens, token)
		}
	}

	hasRange := minTS > 0 || maxTS > 0

	// 2. Examine each block
	for _, entry := range s.entries {
		// Prune by time range before touching the bloom filter.
		if hasRange {
			if (minTS > 0 && entry.MaxTimestamp < minTS) || (maxTS > 0 && entry.MinTimestamp > maxTS) {
				continue
			}
		}

		blockMightMatch := true

		for _, token := range tokens {
			mightContain, err := s.mightContain(entry, []byte(token))
			if err != nil {
				return nil, blocksRead, err
			}

			if !mightContain {
				blockMightMatch = false
				break
			}
		}

		// Bloom filter says at least one token is absent.
		if !blockMightMatch {
			continue
		}

		// 3. Read surviving block
		blockData, err := readBlock(s.file, entry)
		if err != nil {
			return nil, blocksRead, err
		}

		blocksRead++

		// 4. Verify actual log lines
		lines := strings.Split(string(blockData), "\n")

		for _, line := range lines {
			if hasRange {
				ts, ok := extractTimestamp(line)
				if !ok || (minTS > 0 && ts < minTS) || (maxTS > 0 && ts > maxTS) {
					continue
				}
			}

			if lineMatchesTokens(line, tokens) {
				matches = append(matches, line)
			}
		}
	}

	return matches, blocksRead, nil
}

// A line matches only if it contains every query token.
func lineMatchesTokens(line string, queryTokens []string) bool {
	return tokenizer.ContainsAllTokens(line, queryTokens)
}
