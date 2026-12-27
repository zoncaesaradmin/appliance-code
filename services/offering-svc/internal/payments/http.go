package payments

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"appliance-code/sdk/golang/servicehealth"
)

type HTTP struct{ Store *Store }

func failure(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := http.StatusServiceUnavailable, "Payments unavailable. Try again."
	switch {
	case errors.Is(err, ErrInvalid):
		status, msg = 400, "Check the payment details."
	case errors.Is(err, ErrForbidden):
		status, msg = 403, "Payment access denied."
	case errors.Is(err, ErrNotFound):
		status, msg = 404, "Payment not found."
	case errors.Is(err, ErrConflict):
		status, msg = 409, "Payment records changed or the reference is already used. Review the current payment."
	}
	servicehealth.WriteHTTPProblem(w, r, status, msg)
}
func response(w http.ResponseWriter, r *http.Request, value any, err error) {
	if err != nil {
		failure(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	kind, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || kind != "application/json" {
		servicehealth.WriteHTTPProblem(w, r, 415, "Send JSON content.")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 3<<20))
	d.DisallowUnknownFields()
	if d.Decode(value) != nil || d.Decode(new(any)) != io.EOF {
		failure(w, r, ErrInvalid)
		return false
	}
	return true
}

func (h HTTP) Customer(w http.ResponseWriter, r *http.Request, account, actor, path string) {
	w.Header().Set("Cache-Control", "private, no-store")
	id, action, _ := strings.Cut(strings.Trim(path, "/"), "/")
	c, e := h.Store.Context(r.Context(), id)
	if e != nil {
		failure(w, r, e)
		return
	}
	if c.Account != account || c.Customer != actor {
		failure(w, r, ErrForbidden)
		return
	}
	switch {
	case action == "" && r.Method == http.MethodGet:
		view, e := h.Store.View(r.Context(), c, false)
		response(w, r, view, e)
	case action == "start" && r.Method == http.MethodPost:
		var in StartInput
		if !decode(w, r, &in) {
			return
		}
		receipt, e := h.Store.Start(r.Context(), id, actor, in)
		if e != nil {
			failure(w, r, e)
			return
		}
		response(w, r, struct {
			Receipt
			URI string `json:"upi_uri"`
		}{receipt, UPIURI(Option{UPI: receipt.UPI, Recipient: receipt.Recipient}, &receipt)}, nil)
	case action == "report" && r.Method == http.MethodPost:
		var in struct {
			ReceiptID string `json:"receipt_id"`
			Evidence
		}
		if !decode(w, r, &in) {
			return
		}
		if len(in.Image) > 0 && http.DetectContentType(in.Image) != in.ImageType {
			failure(w, r, ErrInvalid)
			return
		}
		receipt, e := h.Store.Report(r.Context(), id, in.ReceiptID, actor, in.Evidence)
		response(w, r, receipt, e)
	case action == "qr" && r.Method == http.MethodGet:
		items, e := options(r.Context(), h.Store.db, c.Scope, c.App)
		if e != nil {
			failure(w, r, e)
			return
		}
		for _, o := range items {
			if o.ID == r.URL.Query().Get("option_id") {
				png, e := QRCode(o)
				if e != nil {
					failure(w, r, e)
					return
				}
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Content-Disposition", `inline; filename="provider-upi.png"`)
				_, _ = w.Write(png)
				return
			}
		}
		failure(w, r, ErrNotFound)
	default:
		failure(w, r, ErrNotFound)
	}
}

// Provider is the common operations surface for an already verified collection
// scope. External app adapters pass their binding's app filter, or an empty
// filter for the provider's own shared Collections workspace.
func (h HTTP) Provider(w http.ResponseWriter, r *http.Request, scope Scope, actor string, manage bool, appFilter, path string) {
	w.Header().Set("Cache-Control", "private, no-store")
	path = strings.Trim(path, "/")
	switch path {
	case "options":
		if r.Method == http.MethodGet {
			out, e := h.Store.Options(r.Context(), scope)
			response(w, r, out, e)
			return
		}
		if r.Method == http.MethodPost && manage {
			var in struct {
				Option
				QRImage     []byte `json:"qr_image,omitempty"`
				InspectOnly bool   `json:"inspect_only,omitempty"`
			}
			if !decode(w, r, &in) {
				return
			}
			if len(in.QRImage) > 0 {
				upi, name, e := ReadQR(in.QRImage)
				if e != nil {
					failure(w, r, ErrInvalid)
					return
				}
				in.UPI = upi
				if in.Recipient == "" {
					in.Recipient = name
				}
			}
			if in.InspectOnly {
				if len(in.QRImage) == 0 {
					failure(w, r, ErrInvalid)
					return
				}
				if in.Apps == nil {
					in.Apps = []string{}
				}
				response(w, r, in.Option, nil)
				return
			}
			if appFilter != "" { // An app-scoped administrator can edit its own assignment, preserving others.
				previous, e := h.Store.Options(r.Context(), scope)
				if e != nil {
					failure(w, r, e)
					return
				}
				enabled := false
				for _, a := range in.Apps {
					if a == appFilter {
						enabled = true
					} else {
						failure(w, r, ErrForbidden)
						return
					}
				}
				in.Apps = []string{}
				for _, o := range previous {
					if o.ID == in.ID {
						for _, a := range o.Apps {
							if a != appFilter {
								in.Apps = append(in.Apps, a)
							}
						}
					}
				}
				if enabled {
					in.Apps = append(in.Apps, appFilter)
				}
			}
			out, e := h.Store.PutOption(r.Context(), scope, actor, in.Option)
			response(w, r, out, e)
			return
		}
		failure(w, r, ErrForbidden)
		return
	case "contexts":
		if r.Method == http.MethodGet {
			items, e := h.Store.Contexts(r.Context(), scope)
			if appFilter != "" {
				filtered := []Context{}
				for _, c := range items {
					if c.App == appFilter {
						filtered = append(filtered, c)
					}
				}
				items = filtered
			}
			response(w, r, items, e)
			return
		}
	case "credits":
		if r.Method == http.MethodGet {
			items, e := h.Store.Credits(r.Context(), scope)
			response(w, r, items, e)
			return
		}
		if r.Method == http.MethodPost {
			var in struct {
				OptionID string `json:"option_id"`
				CSV      string `json:"csv"`
			}
			if !decode(w, r, &in) {
				return
			}
			credits, e := ParseReport(strings.NewReader(in.CSV))
			if e != nil {
				failure(w, r, e)
				return
			}
			out, e := h.Store.Import(r.Context(), scope, actor, in.OptionID, credits)
			response(w, r, out, e)
			return
		}
	}
	id, action, _ := strings.Cut(strings.TrimPrefix(path, "contexts/"), "/")
	c, e := h.Store.Context(r.Context(), id)
	if e != nil {
		failure(w, r, e)
		return
	}
	if c.Scope != scope || (appFilter != "" && c.App != appFilter) {
		failure(w, r, ErrForbidden)
		return
	}
	switch {
	case action == "" && r.Method == http.MethodGet:
		view, e := h.Store.View(r.Context(), c, true)
		response(w, r, view, e)
	case action == "record" && (r.Method == http.MethodPost || (appFilter != "" && r.Method == http.MethodPatch)):
		var in RecordInput
		if !decode(w, r, &in) {
			return
		}
		out, e := h.Store.Record(r.Context(), c, actor, in)
		response(w, r, out, e)
	case action == "confirm" && r.Method == http.MethodPost:
		var in struct {
			ReceiptID  string     `json:"receipt_id"`
			Reference  string     `json:"reference"`
			ReceivedAt *time.Time `json:"received_at,omitempty"`
		}
		if !decode(w, r, &in) {
			return
		}
		out, e := h.Store.Confirm(r.Context(), c, in.ReceiptID, actor, in.Reference, in.ReceivedAt)
		response(w, r, out, e)
	case action == "match" && r.Method == http.MethodPost:
		var in struct {
			ReceiptID string `json:"receipt_id"`
			CreditID  string `json:"credit_id"`
		}
		if !decode(w, r, &in) {
			return
		}
		out, e := h.Store.Match(r.Context(), c, in.CreditID, in.ReceiptID, actor)
		response(w, r, out, e)
	case action == "reverse" && r.Method == http.MethodPost && manage:
		var in struct {
			ReceiptID string `json:"receipt_id"`
		}
		if !decode(w, r, &in) {
			return
		}
		out, e := h.Store.Reverse(r.Context(), c, in.ReceiptID, actor)
		response(w, r, out, e)
	case action == "evidence" && r.Method == http.MethodGet:
		b, kind, e := h.Store.Evidence(r.Context(), c, r.URL.Query().Get("receipt_id"))
		if e != nil {
			failure(w, r, e)
			return
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(b)
	case action == "history" && r.Method == http.MethodGet:
		out, e := h.Store.History(r.Context(), c, r.URL.Query().Get("receipt_id"))
		response(w, r, out, e)
	default:
		failure(w, r, ErrNotFound)
	}
}

func (h HTTP) Open(w http.ResponseWriter, r *http.Request, p Payable) {
	c, e := h.Store.Open(r.Context(), p)
	if e != nil {
		failure(w, r, e)
		return
	}
	response(w, r, c, nil)
}

// Resolve allows an app to read the confirmed state for its own business
// reference without accepting a context ID chosen by the browser.
func (s *Store) Resolve(ctx context.Context, p Payable) (Context, error) {
	return scanContext(s.db.QueryRowContext(ctx, `SELECT `+contextColumns+` FROM payment_contexts WHERE account_id=$1 AND payee_kind=$2 AND payee_id=$3 AND app=$4 AND business_ref=$5 AND customer_id=$6`, p.Account, p.Kind, p.Payee, p.App, p.Reference, p.Customer))
}
