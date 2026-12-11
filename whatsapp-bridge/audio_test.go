package main

import (
	"encoding/binary"
	"testing"
)

func TestTruncatedOggPagesAreRejected(t *testing.T) {
	truncated := make([]byte, 29)
	copy(truncated, "OggS")
	truncated[26] = 1
	truncated[27] = 255
	for _, data := range [][]byte{nil, []byte("OggS"), truncated} {
		if _, _, err := analyzeOggOpus(data); err == nil {
			t.Fatal("invalid Opus media accepted")
		}
	}
}

func TestOpusDurationUses48kHzGranulesAndCorrectPreSkip(t *testing.T) {
	header := make([]byte, 47)
	copy(header, "OggS")
	header[26], header[27] = 1, 19
	copy(header[28:], "OpusHead")
	header[36], header[37] = 1, 1
	binary.LittleEndian.PutUint16(header[38:40], 312)
	binary.LittleEndian.PutUint32(header[40:44], 16000)
	page := make([]byte, 29)
	copy(page, "OggS")
	page[26], page[27] = 1, 1
	binary.LittleEndian.PutUint64(page[6:14], 48312)
	duration, _, err := analyzeOggOpus(append(header, page...))
	if err != nil || duration != 1 {
		t.Fatalf("duration=%d error=%v", duration, err)
	}
}
