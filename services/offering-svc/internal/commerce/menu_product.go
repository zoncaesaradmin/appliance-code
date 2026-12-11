package commerce

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"appliance-code/services/offering-svc/internal/foundation"
)

type MenuProductUpdate struct {
	ProviderID  string              `json:"provider_id"`
	Slug        string              `json:"offering_slug"`
	ProductID   string              `json:"product_id,omitempty"`
	CreationID  string              `json:"creation_id,omitempty"`
	Name        string              `json:"name"`
	Description string              `json:"description,omitempty"`
	Variants    []MenuVariantUpdate `json:"variants"`
}

type MenuVariantUpdate struct {
	ID       string `json:"id,omitempty"`
	Version  int64  `json:"version,omitempty"`
	Name     string `json:"name"`
	Price    *int64 `json:"price_minor"`
	Currency string `json:"currency"`
}

type MenuProductDelete struct {
	ProviderID string `json:"provider_id"`
	Slug       string `json:"offering_slug"`
	ProductID  string `json:"product_id"`
}

func (s *PostgresStore) DeleteMenuProduct(ctx context.Context, actor string, in MenuProductDelete) error {
	if foundation.OperatorAccount(ctx) == "" || !idPattern.MatchString(in.ProviderID) || !idPattern.MatchString(in.ProductID) || in.Slug == "" {
		return foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, in.ProviderID, false, true); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, _, err := lockMenuProduct(ctx, tx, in.ProviderID, in.Slug, in.ProductID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE offering_offerings SET active=false,status='archived',version=version+1,updated_at=now()
		WHERE active AND id IN (SELECT item_id FROM offering_menu_variants WHERE product_id=$1)`, in.ProductID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (in *MenuProductUpdate) validate() error {
	creating := in.ProductID == ""
	if (creating && !idPattern.MatchString(in.CreationID)) || (!creating && (!idPattern.MatchString(in.ProductID) || in.CreationID != "")) || len(in.Variants) == 0 {
		return foundation.ErrInvalid
	}
	in.Name, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	names := make(map[string]struct{}, len(in.Variants))
	ids := make(map[string]struct{}, len(in.Variants))
	for i := range in.Variants {
		variant := &in.Variants[i]
		variant.Name = strings.TrimSpace(variant.Name)
		variant.Currency = strings.ToUpper(strings.TrimSpace(variant.Currency))
		if variant.Name == "" || utf8.RuneCountInString(variant.Name) > 80 || variant.Price == nil || *variant.Price > 1_000_000_000 {
			return foundation.ErrInvalid
		}
		if err := validateOfferingInput(OfferingInput{ProviderID: in.ProviderID, CatalogSlug: in.Slug, Name: in.Name,
			Description: in.Description, PriceMinor: *variant.Price, Currency: variant.Currency}); err != nil {
			return err
		}
		name := strings.ToLower(variant.Name)
		if _, duplicate := names[name]; duplicate {
			return foundation.ErrInvalid
		}
		names[name] = struct{}{}
		if variant.ID == "" {
			if variant.Version != 0 {
				return foundation.ErrInvalid
			}
			continue
		}
		if _, duplicate := ids[variant.ID]; duplicate || creating || !idPattern.MatchString(variant.ID) || variant.Version < 1 {
			return foundation.ErrInvalid
		}
		ids[variant.ID] = struct{}{}
	}
	return nil
}

func (s *PostgresStore) SaveMenuProduct(ctx context.Context, actor string, in MenuProductUpdate) ([]MenuItem, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	if foundation.OperatorAccount(ctx) == "" {
		return nil, foundation.ErrForbidden
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, in.ProviderID, false, true); err != nil {
		return nil, err
	}
	if _, err := s.menuOfferingName(ctx, in.Slug); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.policy.CheckCommerce(ctx, tx, in.ProviderID, in.Slug); err != nil {
		return nil, err
	}

	var current []MenuItem
	creating := in.ProductID == ""
	if creating {
		in.ProductID = in.CreationID
		result, err := tx.ExecContext(ctx, `INSERT INTO offering_menu_products(id,operator_account_id,provider_id,catalog_slug,name,description)
			VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, in.ProductID, foundation.OperatorAccount(ctx), in.ProviderID, in.Slug, in.Name, in.Description)
		if err != nil {
			return nil, err
		}
		inserted, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if inserted == 0 {
			current, err := readMenuProductForUpdate(ctx, tx, in)
			if errors.Is(err, foundation.ErrNotFound) {
				return nil, foundation.ErrConflict
			}
			if err != nil {
				return nil, err
			}
			return replayMenuProductCreation(in, current)
		}
	} else {
		current, err = readMenuProductForUpdate(ctx, tx, in)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE offering_menu_products SET name=$2,description=$3 WHERE id=$1`, in.ProductID, in.Name, in.Description); err != nil {
			return nil, err
		}
	}
	items, err := saveMenuProductVariants(ctx, tx, actor, in, current)
	if err != nil {
		return nil, err
	}
	return items, tx.Commit()
}

func readMenuProductForUpdate(ctx context.Context, tx *sql.Tx, in MenuProductUpdate) ([]MenuItem, error) {
	name, description, err := lockMenuProduct(ctx, tx, in.ProviderID, in.Slug, in.ProductID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT o.id,v.label,o.price_minor,o.currency,(o.status='published'),o.version,
		(SELECT COALESCE(json_agg(z.geo_zone_id ORDER BY z.geo_zone_id),'[]'::json) FROM offering_zonity_coverage z WHERE z.offering_id=o.id AND z.active),
		EXISTS(SELECT 1 FROM offering_effective_menu_coverage c WHERE c.item_id=o.id)
		FROM offering_menu_variants v JOIN offering_offerings o ON o.id=v.item_id WHERE v.product_id=$1 AND o.active ORDER BY o.id FOR UPDATE OF o`, in.ProductID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []MenuItem{}
	for rows.Next() {
		item := MenuItem{ProductID: in.ProductID, ProviderID: in.ProviderID, Slug: in.Slug, Name: name, Description: description}
		var zones []byte
		if err := rows.Scan(&item.ID, &item.Variant, &item.Price, &item.Currency, &item.Published, &item.Version, &zones, &item.HasCoverage); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(zones, &item.Zones); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, foundation.ErrNotFound
	}
	return items, nil
}

func saveMenuProductVariants(ctx context.Context, tx *sql.Tx, actor string, in MenuProductUpdate, current []MenuItem) ([]MenuItem, error) {
	byID := make(map[string]MenuItem, len(current))
	for _, item := range current {
		byID[item.ID] = item
	}
	saved := make([]MenuItem, 0, len(in.Variants))
	for i, variant := range in.Variants {
		old := byID[variant.ID]
		item := old
		if variant.ID == "" {
			id := in.ProductID
			if in.CreationID == "" || i != 0 {
				var err error
				id, err = newID()
				if err != nil {
					return nil, err
				}
			}
			item = MenuItem{ID: id, ProductID: in.ProductID, ProviderID: in.ProviderID, Slug: in.Slug, Published: true}
		} else if old.ID == "" || old.Version != variant.Version {
			return nil, foundation.ErrConflict
		}
		delete(byID, variant.ID)
		if old.ID == "" || !matchesMenuVariant(in, variant, old) {
			item.Name, item.Description, item.Variant = in.Name, in.Description, variant.Name
			item.Price, item.Currency = *variant.Price, variant.Currency
			if err := persistMenuVariant(ctx, tx, actor, &item, old); err != nil {
				return nil, err
			}
			if old.ID == "" {
				hasCoverage, err := menuItemHasCoverage(ctx, tx, item.ID)
				if err != nil {
					return nil, err
				}
				item.HasCoverage = &hasCoverage
			}
		}
		saved = append(saved, item)
	}
	if len(byID) != 0 {
		return nil, foundation.ErrConflict
	}
	return saved, nil
}

func replayMenuProductCreation(in MenuProductUpdate, current []MenuItem) ([]MenuItem, error) {
	if len(current) != len(in.Variants) {
		return nil, foundation.ErrConflict
	}
	byName := make(map[string]MenuItem, len(current))
	for _, item := range current {
		byName[item.Variant] = item
	}
	items := make([]MenuItem, 0, len(current))
	for _, variant := range in.Variants {
		item := byName[variant.Name]
		if !matchesMenuVariant(in, variant, item) {
			return nil, foundation.ErrConflict
		}
		items = append(items, item)
	}
	return items, nil
}

func matchesMenuVariant(in MenuProductUpdate, variant MenuVariantUpdate, item MenuItem) bool {
	return item.Name == in.Name && item.Description == in.Description && item.Variant == variant.Name &&
		item.Price == *variant.Price && item.Currency == variant.Currency
}
