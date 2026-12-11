package foundation

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

// PageQuery uses the resource's enabled property and approval status as filters.
// Cursors are opaque positions, never authorization credentials.
type PageQuery struct {
	Limit   int
	Cursor  string
	Status  string
	Enabled *bool
}

type CatalogPage struct {
	Offerings  []CatalogOffering `json:"offerings"`
	NextCursor string            `json:"next_cursor,omitempty"`
}

type RequestPage struct {
	Requests   []AccessRequest `json:"requests"`
	NextCursor string          `json:"next_cursor,omitempty"`
}

type pagePosition struct {
	Key          string    `json:"key"`
	ID           string    `json:"id"`
	ProviderType string    `json:"provider_type,omitempty"`
	At           time.Time `json:"at,omitempty"`
}

func (q PageQuery) validated() (PageQuery, error) {
	if q.Limit == 0 {
		q.Limit = 50
	}
	if q.Limit < 1 || q.Limit > 100 || len(q.Cursor) > 2048 || (q.Status != "" && q.Status != "pending" && q.Status != "approved" && q.Status != "rejected") {
		return q, ErrInvalid
	}
	return q, nil
}

func (q PageQuery) key(prefix string) string {
	enabled := "all"
	if q.Enabled != nil {
		enabled = fmt.Sprint(*q.Enabled)
	}
	return prefix + ":" + q.Status + ":" + enabled
}

func decodePosition(cursor, key string) (pagePosition, error) {
	if cursor == "" {
		return pagePosition{Key: key}, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return pagePosition{}, ErrInvalid
	}
	var p pagePosition
	if json.Unmarshal(b, &p) != nil || p.Key != key || p.ID == "" {
		return p, ErrInvalid
	}
	return p, nil
}

func encodePosition(p pagePosition) string {
	b, _ := json.Marshal(p)
	return base64.RawURLEncoding.EncodeToString(b)
}
