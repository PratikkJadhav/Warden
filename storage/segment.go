package storage

import (
	"os"

	"github.com/PratikkJadhav/Warden/bloom"
)

type Segment struct {
	file    *os.File
	entries []DirectoryEntry
}

func OpenSegment(path string) (*Segment, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	entries, err := readDirectory(file)
	if err != nil {
		file.Close()
		return nil, err
	}

	return &Segment{
		file:    file,
		entries: entries,
	}, nil
}

func (s *Segment) Close() error {
	if s.file == nil {
		return nil
	}
	return s.file.Close()
}

func (s *Segment) mightContain(entry DirectoryEntry, token []byte) (bool, error) {
	numLines := entry.FilterSize / uint64(BloomLineSize)

	lineIndex, err := bloom.LineIndex(token, numLines)
	if err != nil {
		return false, err
	}

	line, err := readFilterLine(s.file, entry, lineIndex)
	if err != nil {
		return false, err
	}

	return bloom.MayContainInLine(token, uint(entry.K), line)
}

// MightContain checks whether a block may contain the given token.
func MightContain(path string, entry DirectoryEntry, token []byte) (bool, error) {
	numLines := entry.FilterSize / uint64(BloomLineSize)

	lineIndex, err := bloom.LineIndex(token, numLines)
	if err != nil {
		return false, err
	}

	line, err := ReadFilterLine(path, entry, lineIndex)
	if err != nil {
		return false, err
	}

	return bloom.MayContainInLine(token, uint(entry.K), line)
}
