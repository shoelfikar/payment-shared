// Package support tells what the providers can do with our payment methods. Both
// the adapters and the pages for admins need it.
package support

import commonv1 "github.com/shoelfikar/payment-shared/gen/common/v1"

// Refunds is false for a virtual account, which Xendit refuses, and for OVO,
// where only merchant-initiated payments have refunds.
// https://docs.xendit.co/docs/ovo
func Refunds(p commonv1.Provider, m commonv1.Method) bool {
	switch m {
	case commonv1.Method_METHOD_QRIS, commonv1.Method_METHOD_DANA, commonv1.Method_METHOD_SHOPEEPAY:
		return p == commonv1.Provider_PROVIDER_XENDIT
	}
	return false
}
