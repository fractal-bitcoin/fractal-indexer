package decimal_test

import (
	"fmt"
	"math"
	"testing"

	"fractal-indexer/api/lib/brc20_swap/decimal"
	"fractal-indexer/api/lib/brc20_swap/uint128"
)

func TestFromUint128(t *testing.T) {
	testCases := []struct {
		hi, lo uint64
		want   string
	}{
		{0, 1, "1"},
		{0, math.MaxUint64, "18446744073709551615"},
		{1, 0, "18446744073709551616"},
		{1, 1, "18446744073709551617"},
		{math.MaxUint64, math.MaxUint64, "340282366920938463463374607431768211455"},
	}
	for p := uint8(0); p <= decimal.MAX_PRECISION; p++ {
		t.Run(fmt.Sprintf("precision_%d", p), func(t *testing.T) {
			if got := decimal.FromUint128(uint128.Decimal{Precision: p}); got != nil {
				t.Fatalf("zero conversion = %v, want nil", got)
			}
			for _, tc := range testCases {
				u := uint128.Decimal{Precision: p, Hi: tc.hi, Lo: tc.lo}
				got := decimal.FromUint128(u)
				if got == nil {
					t.Fatal("nonzero conversion returned nil")
				}
				if got.Precision != p || got.Value.String() != tc.want {
					t.Errorf("Hi=%d Lo=%d: precision=%d value=%s, want precision=%d value=%s",
						u.Hi, u.Lo, got.Precision, got.Value, p, tc.want)
				}
				if back := got.Uint128(); back != u {
					t.Errorf("round trip: got Hi=%d Lo=%d precision=%d, want Hi=%d Lo=%d precision=%d",
						back.Hi, back.Lo, back.Precision, u.Hi, u.Lo, u.Precision)
				}
			}
		})
	}
}

func TestFromUint128DerivedValues(t *testing.T) {
	max, err := uint128.FromString("100", 18)
	if err != nil {
		t.Fatal(err)
	}
	limit, err := uint128.FromString("1", 18)
	if err != nil {
		t.Fatal(err)
	}
	d := decimal.FromUint128(max)
	if got := d.String(); got != "100" {
		t.Errorf("converted value = %s, want 100", got)
	}
	if got := d.Div(decimal.FromUint128(limit)).Uint64(); got != 100 {
		t.Errorf("MaxMintTimes = %d, want 100", got)
	}
	if got := d.Mul(decimal.NewDecimal(999, 3)).Div(decimal.NewDecimal(1000, 3)).Uint128().String(); got != "99.9" {
		t.Errorf("Max999 = %s, want 99.9", got)
	}
	if got := d.Mul(decimal.NewDecimal(3, 0)).Uint128().String(); got != "300" {
		t.Errorf("mint count product = %s, want 300", got)
	}
}

func TestNewDecimalFromString(t *testing.T) {
	testCases := []struct {
		input string
		want  string
		err   bool
	}{
		// valid
		{"123456789.123456789", "123456789.123456789", false},
		{"123456789.123", "123456789.123", false},
		{"123456789", "123456789", false},
		{"-123456789.123456789", "-123456789.123456789", false},
		{"-123456789.123", "-123456789.123", false},
		{"-123456789", "-123456789", false},
		{"000001", "1", false},
		{"000001.1", "1.1", false},
		{"000001.100000000000000000", "1.1", false},

		// invalid
		{"", "", true},
		{" ", "", true},
		{".", "", true},
		{" 123.456", "", true},
		{".456", "", true},
		{".456 ", "", true},
		{" .456 ", "", true},
		{" 456", "", true},
		{"456 ", "", true},
		{"45 6", "", true},
		{"123. 456", "", true},
		{"123.-456", "", true},
		{"123.+456", "", true},
		{"+123.456", "", true},
		{" +123.456", "123.456", true},
		{"123.456.789", "", true},
		{"123456789.", "123456789", true},
		{"123456789.12345678901234567891", "", true},
		{"0.1000000000000000000", "", true},
	}

	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			got, err := decimal.FromString(tc.input, 18)
			if (err != nil) != tc.err {
				t.Fatalf("unexpected error: %v", err)
			}
			if err == nil && got.String() != tc.want {
				t.Errorf("got %s, want %s", got.String(), tc.want)
			}
		})
	}
}

func TestDecimal_Add(t *testing.T) {
	testCases := []struct {
		a, b string
		want string
	}{
		{"123456789.123456789", "987654321.987654321", "1111111111.11111111"},
		{"123456789.123", "987654321.987", "1111111111.11"},
		{"123456789", "987654321", "1111111110"},
		{"-123456789.123456789", "987654321.987654321", "864197532.864197532"},
		{"-123456789.123", "987654321.987", "864197532.864"},
		{"-123456789", "987654321", "864197532"},
	}

	for _, tc := range testCases {
		t.Run(tc.a+"+"+tc.b, func(t *testing.T) {
			da, _ := decimal.FromString(tc.a, 18)
			db, _ := decimal.FromString(tc.b, 18)
			got := da.Add(db)
			if got.String() != tc.want {
				t.Errorf("got %s, want %s", got.String(), tc.want)
			}
		})
	}
}

func TestDecimal_Sub(t *testing.T) {
	testCases := []struct {
		a, b string
		want string
	}{
		{"123456789.123456789", "987654321.987654321", "-864197532.864197532"},
		{"123456789.123", "987654321.987", "-864197532.864"},
		{"123456789", "987654321", "-864197532"},
		{"-123456789.123456789", "987654321.987654321", "-1111111111.11111111"},
		{"-123456789.123", "987654321.987", "-1111111111.11"},
		{"-123456789", "987654321", "-1111111110"},
	}

	for _, tc := range testCases {
		t.Run(tc.a+"-"+tc.b, func(t *testing.T) {
			da, _ := decimal.FromString(tc.a, 18)
			db, _ := decimal.FromString(tc.b, 18)
			got := da.Sub(db)
			if got.String() != tc.want {
				t.Errorf("got %s, want %s", got.String(), tc.want)
			}
		})
	}

}

func TestDecimal_String(t *testing.T) {
	testCases := []struct {
		input string
		want  string
	}{
		{"123456789.123456789", "123456789.123456789"},
		{"123456789", "123456789"},
		{"-987654321.987654321", "-987654321.987654321"},
		{"0.123456789", "0.123456789"},
		{"0.123", "0.123"},
		{"123456789", "123456789"},
		{"-123456789", "-123456789"},
	}

	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			d, _ := decimal.FromString(tc.input, 18)
			got := d.String()
			if got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func BenchmarkAdd(b *testing.B) {
	d1, _ := decimal.FromString("123456789.123456789", 18)
	d2, _ := decimal.FromString("987654321.987654321", 18)
	for n := 0; n < b.N; n++ {
		d1.Add(d2)
	}
}

func BenchmarkSub(b *testing.B) {
	d1, _ := decimal.FromString("123456789.123456789", 18)
	d2, _ := decimal.FromString("987654321.987654321", 18)
	for n := 0; n < b.N; n++ {
		d1.Sub(d2)
	}
}
