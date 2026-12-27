package payments

import (
	"fmt"
	"net/url"
)

func makeUPIURI(o Option, r *Receipt) string {
	q := url.Values{"pa": {o.UPI}, "pn": {o.Recipient}, "cu": {"INR"}}
	if r != nil {
		q.Set("am", fmt.Sprintf("%d.%02d", r.Amount/100, r.Amount%100))
		q.Set("tr", r.ID)
	}
	return "upi://pay?" + q.Encode()
}
