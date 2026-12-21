package storage

import "testing"

func TestExtractTimestamp(t *testing.T) {
	tests := []struct {
		name   string
		line   string
		wantTS int64
		wantOK bool
	}{
		{
			name:   "valid unix ms",
			line:   "1700000000000 INFO hello",
			wantTS: 1700000000000,
			wantOK: true,
		},
		{
			name:   "valid 18 digits",
			line:   "999999999999999999 INFO max",
			wantTS: 999999999999999999,
			wantOK: true,
		},
		{
			name:   "19 digits rejected",
			line:   "1000000000000000000 INFO overflow",
			wantTS: 0,
			wantOK: false,
		},
		{
			name:   "25 digits rejected",
			line:   "1234567890123456789012345 INFO huge",
			wantTS: 0,
			wantOK: false,
		},
		{
			name:   "no space",
			line:   "1700000000000INFO",
			wantTS: 0,
			wantOK: false,
		},
		{
			name:   "digits only",
			line:   "1700000000000",
			wantTS: 0,
			wantOK: false,
		},
		{
			name:   "leading space",
			line:   " 1700000000000 INFO hello",
			wantTS: 0,
			wantOK: false,
		},
		{
			name:   "empty line",
			line:   "",
			wantTS: 0,
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotTS, gotOK := extractTimestamp(tc.line)
			if gotOK != tc.wantOK || gotTS != tc.wantTS {
				t.Fatalf("extractTimestamp(%q) = (%d, %v), want (%d, %v)",
					tc.line, gotTS, gotOK, tc.wantTS, tc.wantOK)
			}
		})
	}
}
