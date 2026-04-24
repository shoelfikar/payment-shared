package support

import (
	"testing"

	commonv1 "github.com/shoelfikar/payment-shared/gen/common/v1"
)

func TestRefunds(t *testing.T) {
	all := map[commonv1.Method]bool{commonv1.Method_METHOD_QRIS: true, commonv1.Method_METHOD_DANA: true, commonv1.Method_METHOD_SHOPEEPAY: true}
	wallets := map[commonv1.Method]bool{commonv1.Method_METHOD_DANA: true, commonv1.Method_METHOD_SHOPEEPAY: true}
	refunds := map[commonv1.Provider]map[commonv1.Method]bool{commonv1.Provider_PROVIDER_XENDIT: all, commonv1.Provider_PROVIDER_MIDTRANS: all, commonv1.Provider_PROVIDER_DOKU: wallets}
	partial := map[commonv1.Provider]map[commonv1.Method]bool{
		commonv1.Provider_PROVIDER_XENDIT:   all,
		commonv1.Provider_PROVIDER_MIDTRANS: {commonv1.Method_METHOD_QRIS: true, commonv1.Method_METHOD_DANA: true},
		commonv1.Provider_PROVIDER_DOKU:     wallets,
	}
	for p, name := range commonv1.Provider_name {
		for m, method := range commonv1.Method_name {
			p, m := commonv1.Provider(p), commonv1.Method(m)
			if got := Refunds(p, m); got != refunds[p][m] {
				t.Errorf("%s %s: got %v", name, method, got)
			}
			if got := PartialRefunds(p, m); got != partial[p][m] {
				t.Errorf("%s %s: partial refunds are %v", name, method, got)
			}
		}
	}
}
