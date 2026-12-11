package foundation

import (
	"context"
	"errors"

	"appliance-code/sdk/golang/approval"
)

func (s *PostgresStore) ListCatalogPage(ctx context.Context, actor string, operator bool, q PageQuery) (CatalogPage, error) {
	items, err := s.ListCatalog(ctx, actor, operator)
	if err != nil {
		return CatalogPage{}, err
	}
	if q.Status != "" {
		return CatalogPage{}, ErrInvalid
	}
	return catalogPage(items, q, "operator-catalog:"+OperatorAccount(ctx))
}

// Provider scope is resolved from the selected provider's authoritative
// membership. No default/first operator or browser-supplied account is selected.
func (s *PostgresStore) ListProviderCatalog(ctx context.Context, actor, provider string, q PageQuery) (CatalogPage, error) {
	a, err := s.providerAccess(ctx, actor, provider, false, false)
	if err != nil {
		return CatalogPage{}, err
	}
	ctx = WithOperatorAccount(ctx, a.OperatorAccountID)
	items, err := s.listCatalog(ctx, a.Type())
	if err != nil {
		return CatalogPage{}, err
	}
	current, err := s.listAccess(ctx, ` WHERE r.provider_id=$1 AND r.operator_account_id=$2 AND p.current_request_id=r.id`, provider, a.OperatorAccountID)
	if err != nil {
		return CatalogPage{}, err
	}
	if err := s.decorateAccess(ctx, actor, false, current); err != nil {
		return CatalogPage{}, err
	}
	bySlug := map[string]*AccessRequest{}
	for i := range current {
		bySlug[current[i].CatalogSlug] = &current[i]
	}
	for i := range items {
		item := &items[i]
		item.Participation = bySlug[item.Slug]
		item.AuthorizedActions = []string{}
		if a.Role == "provider-admin" && item.Participation != nil {
			item.AuthorizedActions = append(item.AuthorizedActions, item.Participation.AuthorizedActions...)
		}
		if a.Role == "provider-admin" && item.Enabled && (item.Participation == nil || item.Participation.Status == approval.Rejected) {
			item.AuthorizedActions = []string{"request"}
		}
		providerModule := false
		for _, audience := range s.modules.Describe(item.Slug).Audiences {
			if audience == "provider" {
				providerModule = true
			}
		}
		if providerModule && item.Runnable && item.Enabled && item.Participation != nil && item.Participation.Enabled && !item.Participation.Suspended && item.Participation.Status == approval.Approved {
			item.AuthorizedActions = append(item.AuthorizedActions, "open")
		}
	}
	return catalogPage(items, q, "provider-catalog:"+a.OperatorAccountID+":"+provider)
}

func catalogPage(items []CatalogOffering, q PageQuery, key string) (CatalogPage, error) {
	q, err := q.validated()
	if err != nil {
		return CatalogPage{}, err
	}
	key = q.key(key)
	p, err := decodePosition(q.Cursor, key)
	if err != nil {
		return CatalogPage{}, err
	}
	if p.ID != "" && (!ValidCatalogSlug(p.ID) || !validProviderType(p.ProviderType)) {
		return CatalogPage{}, ErrInvalid
	}
	page := CatalogPage{Offerings: []CatalogOffering{}}
	for _, item := range items {
		if (item.Slug < p.ID || (item.Slug == p.ID && item.ProviderType <= p.ProviderType)) || (q.Enabled != nil && item.Enabled != *q.Enabled) || (q.Status != "" && (item.Participation == nil || string(item.Participation.Status) != q.Status)) {
			continue
		}
		if len(page.Offerings) == q.Limit {
			last := page.Offerings[len(page.Offerings)-1]
			page.NextCursor = encodePosition(pagePosition{Key: key, ID: last.Slug, ProviderType: last.ProviderType})
			break
		}
		page.Offerings = append(page.Offerings, item)
	}
	return page, nil
}

func (s *PostgresStore) ListOfferingAccess(ctx context.Context, actor, provider string, q PageQuery) (RequestPage, error) {
	a, err := s.providerAccess(ctx, actor, provider, false, false)
	if err != nil {
		return RequestPage{}, err
	}
	ctx = WithOperatorAccount(ctx, a.OperatorAccountID)
	return s.requestPage(ctx, actor, false, provider, q)
}

func (s *PostgresStore) ListAccessRequests(ctx context.Context, actor string, q PageQuery) (RequestPage, error) {
	if !actorIDPattern.MatchString(actor) || OperatorAccount(ctx) == "" {
		return RequestPage{}, ErrForbidden
	}
	return s.requestPage(ctx, actor, true, "", q)
}

func (s *PostgresStore) requestPage(ctx context.Context, actor string, operator bool, provider string, q PageQuery) (RequestPage, error) {
	q, err := q.validated()
	if err != nil {
		return RequestPage{}, err
	}
	key := q.key("requests:" + OperatorAccount(ctx) + ":" + provider)
	p, err := decodePosition(q.Cursor, key)
	if err != nil {
		return RequestPage{}, err
	}
	if p.ID != "" && (!idPattern.MatchString(p.ID) || p.At.IsZero()) {
		return RequestPage{}, ErrInvalid
	}
	items, err := s.listAccess(ctx, ` WHERE r.operator_account_id=$1 AND ($2='' OR r.provider_id=$2) AND ($3='' OR r.status=$3) AND ($4::boolean IS NULL OR (p.enabled AND p.current_request_id=r.id)=$4) AND ($5='' OR (r.requested_at,r.id)<($6,$5)) ORDER BY r.requested_at DESC,r.id DESC LIMIT $7`, OperatorAccount(ctx), provider, q.Status, q.Enabled, p.ID, p.At, q.Limit+1)
	if err != nil {
		return RequestPage{}, err
	}
	page := RequestPage{Requests: items}
	if len(items) > q.Limit {
		page.Requests = items[:q.Limit]
		last := page.Requests[len(page.Requests)-1]
		page.NextCursor = encodePosition(pagePosition{Key: key, ID: last.ID, At: last.RequestedAt})
	}
	if err := s.decorateAccess(ctx, actor, operator, page.Requests); err != nil {
		return RequestPage{}, err
	}
	return page, nil
}

func (s *PostgresStore) accessResult(ctx context.Context, actor string, operator bool, item AccessRequest) (AccessRequest, error) {
	items := []AccessRequest{item}
	err := s.decorateAccess(ctx, actor, operator, items)
	return items[0], err
}

func (s *PostgresStore) decorateAccess(ctx context.Context, actor string, operator bool, items []AccessRequest) error {
	providers := map[string]ProviderAccess{}
	for i := range items {
		item := &items[i]
		item.AuthorizedActions = []string{}
		a, ok := providers[item.ProviderID]
		if !ok {
			member := actor
			if operator {
				member = ""
			}
			var err error
			a, err = s.providers.Resolve(ctx, member, item.ProviderID)
			if err != nil {
				return err
			}
			if a.ProviderID != item.ProviderID || a.OperatorAccountID != OperatorAccount(ctx) {
				return ErrForbidden
			}
			providers[item.ProviderID] = a
		}
		item.ProviderName = a.Name
		if !a.Active || !item.Current {
			continue
		}
		if operator && item.Status == approval.Pending {
			item.AuthorizedActions = append(item.AuthorizedActions, "reject")
			if err := s.requireEnabledCatalog(ctx, item.CatalogSlug, a.Type()); err == nil {
				item.AuthorizedActions = append(item.AuthorizedActions, "approve")
			} else if !errors.Is(err, ErrForbidden) && !errors.Is(err, ErrCatalogDisabled) && !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		if !operator && a.Role == "provider-admin" && item.Status == approval.Approved {
			if item.Enabled {
				item.AuthorizedActions = append(item.AuthorizedActions, "disable")
			} else if !item.Suspended {
				if err := s.requireEnabledCatalog(ctx, item.CatalogSlug, a.Type()); err == nil {
					item.AuthorizedActions = append(item.AuthorizedActions, "enable")
				} else if !errors.Is(err, ErrForbidden) && !errors.Is(err, ErrCatalogDisabled) && !errors.Is(err, ErrNotFound) {
					return err
				}
			}
		}
	}
	return nil
}
