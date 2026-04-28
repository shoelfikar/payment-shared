// Package support tells what the providers can do with our payment methods. Both
// the adapters and the pages for admins need it.
package support

import commonv1 "github.com/shoelfikar/payment-shared/gen/common/v1"

// Refunds is false for a virtual account, which every provider refuses, and for
// OVO. At Xendit only merchant-initiated payments by OVO have refunds, DOKU has
// none, and our rules leave them out at Midtrans too. We do not refund payments
// by QRIS at DOKU yet.
// https://docs.xendit.co/docs/ovo
// https://docs.midtrans.com/reference/refund-transaction
func Refunds(p commonv1.Provider, m commonv1.Method) bool {
	switch m {
	case commonv1.Method_METHOD_QRIS:
		return p == commonv1.Provider_PROVIDER_XENDIT || p == commonv1.Provider_PROVIDER_MIDTRANS
	case commonv1.Method_METHOD_DANA, commonv1.Method_METHOD_SHOPEEPAY:
		return p != commonv1.Provider_PROVIDER_UNSPECIFIED
	}
	return false
}

// PartialRefunds is false if the provider may only return the whole amount. The
// docs of Midtrans contradict each other about ShopeePay, and we cannot test it.
func PartialRefunds(p commonv1.Provider, m commonv1.Method) bool {
	return Refunds(p, m) && !(p == commonv1.Provider_PROVIDER_MIDTRANS && m == commonv1.Method_METHOD_SHOPEEPAY)
}
