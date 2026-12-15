package tokenizer

func Tokenize(line string) []string {
	var tokens []string
	var current []byte

	for i := 0; i < len(line); i++ {
		c := line[i]

		if c >= 'A' && c <= 'Z' {
			c += 32
		}

		if isLetterOrDigit(c) {
			current = append(current, c)
		} else {
			if len(current) > 0 {
				tokens = append(tokens, string(current))
				current = nil
			}
		}
	}

	if len(current) > 0 {
		tokens = append(tokens, string(current))
	}

	return tokens

}

func isLetterOrDigit(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9')
}

// ContainsAllTokens reports whether line contains every token in queryTokens.
// queryTokens must already be lowercased.
func ContainsAllTokens(line string, queryTokens []string) bool {
	n := len(queryTokens)
	if n == 0 {
		return true
	}

	// Fast path for up to 64 query tokens using a bitmask (zero allocations).
	var matched uint64
	var target uint64
	var matchedSlice []bool
	matchedCount := 0

	if n <= 64 {
		target = (uint64(1) << n) - 1
	} else {
		matchedSlice = make([]bool, n)
	}

	checkToken := func(tok string) bool {
		if n <= 64 {
			for i, qt := range queryTokens {
				if matched&(1<<i) == 0 && equalLowerASCII(tok, qt) {
					matched |= 1 << i
					if matched == target {
						return true
					}
				}
			}
			return false
		}

		for i, qt := range queryTokens {
			if !matchedSlice[i] && equalLowerASCII(tok, qt) {
				matchedSlice[i] = true
				matchedCount++
				if matchedCount == n {
					return true
				}
			}
		}
		return false
	}

	start := -1
	for i := 0; i < len(line); i++ {
		if isLetterOrDigit(line[i]) {
			if start == -1 {
				start = i
			}
		} else if start != -1 {
			if checkToken(line[start:i]) {
				return true
			}
			start = -1
		}
	}

	if start != -1 {
		return checkToken(line[start:])
	}

	return false
}

func equalLowerASCII(s, lowerTarget string) bool {
	if len(s) != len(lowerTarget) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 32
		}
		if c != lowerTarget[i] {
			return false
		}
	}
	return true
}
