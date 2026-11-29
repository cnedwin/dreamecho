package evidencecodec

import "testing"

func TestCanonicalPreservesJCSBytes(t *testing.T) {
	got, err := New().Canonical([]byte(`{"b":1,"a":"\u0061"}`))
	if err != nil || string(got) != `{"a":"a","b":1}` {
		t.Fatalf("unexpected JCS result %q: %v", got, err)
	}
}
func TestCheckoutURLPreservesOriginRules(t *testing.T) {
	for _, tc := range []struct {
		value, origin string
		want          bool
	}{
		{"https://checkout.example/order?x=1", "https://checkout.example", true},
		{"https://checkout.example.evil/order", "https://checkout.example", false},
		{"https://user@checkout.example/order", "https://checkout.example", false},
		{"https://checkout.example/order#frag", "https://checkout.example", false},
		{"http://checkout.example/order", "https://checkout.example", false},
		{"https://checkout.example/order", "https://checkout.example/base", false},
		{"https://checkout.example:443/order", "https://checkout.example", false},
	} {
		if got := New().CheckoutURL(tc.value, tc.origin); got != tc.want {
			t.Errorf("%q from %q: got %v", tc.value, tc.origin, got)
		}
	}
}
