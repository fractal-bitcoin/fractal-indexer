package utils

import (
	"testing"

	scriptDecoder "fractal-indexer/parser/script"
)

func TestIsBRC20(t *testing.T) {
	tests := []struct {
		name, content string
		want          [4]bool // base, ext, mint, transfer
	}{
		{"fast path mint", `{"p":"brc-20","op":"mint","tick":"ordi","amt":"1"}`, [4]bool{true, false, true, false}},
		{"fast path transfer", `{"p":"brc-20","op":"transfer","tick":"ordi","amt":"1"}`, [4]bool{true, false, false, true}},
		{"nested op before top-level op", `{"meta":{"op":"mint"},"p":"brc-20","op":"transfer","tick":"ordi","amt":"1"}`, [4]bool{true, false, false, true}},
		{"nested protocol only", `{"meta":{"p":"brc-20"},"op":"mint","tick":"ordi","amt":"1"}`, [4]bool{}},
		{"nested tick only", `{"meta":{"tick":"ordi"},"p":"brc-20","op":"mint","amt":"1"}`, [4]bool{}},
		{"escaped protocol value", `{"p":"brc\u002d20","op":"transfer","tick":"ordi","amt":"1"}`, [4]bool{}},
		{"escaped protocol key", `{"\u0070":"brc-20","op":"transfer","tick":"ordi","amt":"1"}`, [4]bool{true, false, false, true}},
		{"duplicate protocol uses last value", `{"p":"brc-20","op":"transfer","tick":"ordi","amt":"1","p":"brc\u002d20"}`, [4]bool{}},
		{"escaped op and tick", `{"p" : "brc-20","op":"transf\u0065r","tick":"\u006frdi","amt":"1"}`, [4]bool{true, false, false, true}},
		{"duplicate op uses last value", `{"p":"brc-20","op":"mint","tick":"ordi","amt":"1","op":"transfer"}`, [4]bool{true, false, false, true}},
		{"non-string op", `{"p":"brc-20","op":true,"tick":"ordi","amt":"1"}`, [4]bool{true, false, false, false}},
		{"module", `{"p":"brc20-module","op":"deploy","name":"module"}`, [4]bool{true, false, false, false}},
		{"swap", `{"meta":{"op":"mint"},"p":"brc20-swap","op":"conditional-approve"}`, [4]bool{true, true, false, false}},
		{"malformed object", `{"p":"brc-20","op":"mint","tick":"ordi","amt":"1",}`, [4]bool{}},
		{"trailing JSON", `{"p":"brc-20","op":"mint","tick":"ordi","amt":"1"}{}`, [4]bool{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, ext, mint, transfer := isBRC20(&scriptDecoder.NFTData{ContentBody: []byte(tt.content)})
			if got := [4]bool{base, ext, mint, transfer}; got != tt.want {
				t.Fatalf("isBRC20(%s) = %v, want %v", tt.content, got, tt.want)
			}
		})
	}
}
