package script

import (
	"math"
	"testing"
)

func TestJubileePointerBounds(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		pointer  uint64
		overflow bool
	}{
		{name: "empty"},
		{name: "short", data: []byte{1}, pointer: 1},
		{name: "little endian", data: []byte{1, 2}, pointer: 513},
		{name: "uint64 max", data: []byte{255, 255, 255, 255, 255, 255, 255, 255}, pointer: math.MaxUint64},
		{name: "nine bytes zero extension", data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0}, pointer: 1},
		{name: "long zero extension", data: append([]byte{1}, make([]byte, 519)...), pointer: 1},
		{name: "nine bytes overflow", data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 1}, overflow: true},
		{name: "later byte overflow", data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 1}, overflow: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A duplicate pointer must not replace the first value, even if it overflowed.
			nfts := ExtractPkScriptForNFTJubilee(buildEnvelope(
				pushData([]byte{2}), pushData(tt.data),
				pushData([]byte{2}), pushData([]byte{3}),
				pushData(nil), pushData([]byte("body")),
			), nil)
			if len(nfts) != 1 {
				t.Fatalf("inscription count = %d, want 1", len(nfts))
			}
			nft := nfts[0]
			if !nft.HasPointer || nft.IsPointerOverflow != tt.overflow || nft.Pointer != tt.pointer {
				t.Fatalf("pointer state = (%v, %v, %d), want (true, %v, %d)", nft.HasPointer, nft.IsPointerOverflow, nft.Pointer, tt.overflow, tt.pointer)
			}
			if !nft.IsDuplicateField || string(nft.ContentBody) != "body" {
				t.Fatal("duplicate field flag or inscription body lost")
			}
		})
	}
}
