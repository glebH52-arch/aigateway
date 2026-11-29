package openrouter

import "testing"

func TestPricePerMillion(t *testing.T) {
	ptr := func(value string) *string {
		return &value
	}

	tests := []struct {
		name    string
		input   *string
		want    *string
		wantErr bool
	}{
		{name: "unknown", input: nil, want: nil},
		{name: "free", input: ptr("0"), want: ptr("0")},
		{name: "whole price", input: ptr("0.000002"), want: ptr("2")},
		{name: "fractional price", input: ptr("0.0000025"), want: ptr("2.5")},
		{name: "small price", input: ptr("0.000000000001"), want: ptr("0.000001")},
		{name: "exponent", input: ptr("2.5e-6"), want: ptr("2.5")},
		{name: "trailing zeros", input: ptr("0.0000025000"), want: ptr("2.5")},
		{name: "large precise price", input: ptr("123456789.123456789"), want: ptr("123456789123456.789")},
		{name: "negative", input: ptr("-0.000001"), wantErr: true},
		{name: "empty", input: ptr(""), wantErr: true},
		{name: "text", input: ptr("unknown"), wantErr: true},
		{name: "fraction", input: ptr("1/2"), wantErr: true},
		{name: "hexadecimal", input: ptr("0x10"), wantErr: true},
		{name: "null text", input: ptr("null"), wantErr: true},
		{name: "boolean", input: ptr("true"), wantErr: true},
		{name: "quoted number", input: ptr(`"0.1"`), wantErr: true},
		{name: "not a number", input: ptr("NaN"), wantErr: true},
		{name: "dynamic price", input: ptr("-1"), want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := pricePerMillion(tt.input)
			if tt.wantErr {
				if err == nil || got != nil {
					t.Fatalf("expected error and nil result, got %v, %v", got, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == nil {
				if got != nil {
					t.Fatalf("expected unknown price, got %q", *got)
				}
				return
			}
			if got == nil {
				t.Fatalf("expected %q, got nil", *tt.want)
			}
			if *got != *tt.want {
				t.Fatalf("expected %q, got %q", *tt.want, *got)
			}
		})
	}
}
