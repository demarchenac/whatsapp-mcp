package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

func readOggPage(data []byte) ([]byte, uint64, int, error) {
	if len(data) < 27 || !bytes.Equal(data[:4], []byte("OggS")) || data[4] != 0 {
		return nil, 0, 0, fmt.Errorf("invalid Ogg page")
	}
	headerSize := 27 + int(data[26])
	if headerSize > len(data) {
		return nil, 0, 0, fmt.Errorf("truncated Ogg segment table")
	}
	pageSize := headerSize
	for _, segmentLength := range data[27:headerSize] {
		pageSize += int(segmentLength)
	}
	if pageSize > len(data) {
		return nil, 0, 0, fmt.Errorf("truncated Ogg page")
	}
	return data[headerSize:pageSize], binary.LittleEndian.Uint64(data[6:14]), pageSize, nil
}

func analyzeOggOpus(data []byte) (uint32, []byte, error) {
	var preSkip uint16
	var lastGranule uint64
	hasOpusHeader := false
	for position := 0; position < len(data); {
		payload, granule, size, err := readOggPage(data[position:])
		if err != nil {
			return 0, nil, err
		}
		if !hasOpusHeader {
			if len(payload) < 19 || !bytes.Equal(payload[:8], []byte("OpusHead")) || payload[8] != 1 || payload[9] == 0 {
				return 0, nil, fmt.Errorf("missing or invalid Opus header")
			}
			preSkip = binary.LittleEndian.Uint16(payload[10:12])
			hasOpusHeader = true
		}
		if granule != math.MaxUint64 {
			lastGranule = granule
		}
		position += size
	}
	if !hasOpusHeader || lastGranule <= uint64(preSkip) || lastGranule > 48000*24*60*60 {
		return 0, nil, fmt.Errorf("invalid Opus duration")
	}
	seconds := uint32((lastGranule - uint64(preSkip) + 47999) / 48000)
	return seconds, nil, nil
}
