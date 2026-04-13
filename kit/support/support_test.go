package support

import (
	"testing"

	commonv1 "github.com/shoelfikar/payment-shared/gen/common/v1"
)

func TestRefunds(t *testing.T) {
	xendit := map[commonv1.Method]bool{commonv1.Method_METHOD_QRIS: true, commonv1.Method_METHOD_DANA: true, commonv1.Method_METHOD_SHOPEEPAY: true}
	for p, name := range commonv1.Provider_name {
		for m, method := range commonv1.Method_name {
			p, m := commonv1.Provider(p), commonv1.Method(m)
			if got, want := Refunds(p, m), p == commonv1.Provider_PROVIDER_XENDIT && xendit[m]; got != want {
				t.Errorf("%s %s: got %v", name, method, got)
			}
		}
	}
}
