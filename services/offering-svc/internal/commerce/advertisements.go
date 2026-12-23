package commerce

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"appliance-code/services/offering-svc/internal/foundation"
)

const (
	maxAdvertisementTitle  = 80
	maxAdvertisementHref   = 500
	MaxAdvertisementImage  = 2 << 20
	maxAdvertisementPixels = 4_194_304
)

//go:embed seed/*.jpg
var advertisementSeedFS embed.FS

type advertisementSeed struct {
	Key         string
	Title       string
	Href        string
	File        string
	LibraryOnly bool
}

var platformAdvertisementSeeds = []advertisementSeed{
	{Key: "water-can", Title: "Water can delivery", Href: "/app/offerings/water-can", File: "seed/water-can.jpg"},
	{Key: "bills", Title: "Bills", Href: "/app/offerings/bills", File: "seed/bills.jpg"},
	{Key: "common-fund", Title: "Common fund", Href: "/app/offerings/common-fund", File: "seed/common-fund.jpg", LibraryOnly: true},
	{Key: "nearby-services", Title: "See nearby services", Href: "/app/offerings", File: "seed/nearby-services.jpg"},
}

// Advertisement is one reusable ad in an operator account library.
type Advertisement struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Href      string `json:"href"`
	Enabled   bool   `json:"enabled"`
	Sponsored bool   `json:"sponsored"`
	HasImage  bool   `json:"has_image"`
	ImageURL  string `json:"image_url,omitempty"`
	Version   int64  `json:"version"`
}

// AdvertisementInput creates or updates library fields. Image bytes are stored separately.
type AdvertisementInput struct {
	Title     string `json:"title"`
	Href      string `json:"href"`
	Enabled   *bool  `json:"enabled,omitempty"`
	Sponsored *bool  `json:"sponsored,omitempty"`
}

type AdvertisementUpdate struct {
	Title     *string `json:"title,omitempty"`
	Href      *string `json:"href,omitempty"`
	Enabled   *bool   `json:"enabled,omitempty"`
	Sponsored *bool   `json:"sponsored,omitempty"`
	Version   int64   `json:"version"`
}

// ZonityAdvertisement is one library ad as assigned to a Zonity list.
type ZonityAdvertisement struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Href      string `json:"href"`
	Enabled   bool   `json:"enabled"`
	Sponsored bool   `json:"sponsored"`
	HasImage  bool   `json:"has_image"`
	ImageURL  string `json:"image_url,omitempty"`
	Version   int64  `json:"version"`
	SortOrder int    `json:"sort_order"`
	Assigned  bool   `json:"assigned"`
}

// ZonityAdvertisementSet is the saved ordered list for one Zonity.
type ZonityAdvertisementSet struct {
	GeoZoneID      string                `json:"geo_zone_id"`
	Version        int64                 `json:"version"`
	Advertisements []ZonityAdvertisement `json:"advertisements"`
}

// ZonityAdvertisementChange replaces a Zonity list. Order is the slice order.
type ZonityAdvertisementChange struct {
	Version        int64 `json:"version"`
	Advertisements []struct {
		ID      string `json:"id"`
		Enabled *bool  `json:"enabled,omitempty"`
	} `json:"advertisements"`
}

// CustomerAdvertisement is the member-facing ad card.
type CustomerAdvertisement struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Href      string `json:"href"`
	Sponsored bool   `json:"sponsored"`
	ImageURL  string `json:"image_url"`
}

// CustomerAdvertisementPage is the dashboard list for one membership Zonity.
type CustomerAdvertisementPage struct {
	GeoZoneID      string                  `json:"geo_zone_id"`
	Advertisements []CustomerAdvertisement `json:"advertisements"`
}

// AdvertisementImage is the stored creative for one library ad.
type AdvertisementImage struct {
	ContentType string
	Bytes       []byte
}

func seedAdvertisementID(account, key string) string {
	sum := sha256.Sum256([]byte(account + "\n" + key))
	return hex.EncodeToString(sum[:16])
}

// ValidAdvertisementHref accepts an in-app customer path or an https URL.
func ValidAdvertisementHref(href string) bool {
	if href == "" || len(href) > maxAdvertisementHref || strings.TrimSpace(href) != href || strings.ContainsAny(href, " \t\r\n") {
		return false
	}
	parsed, err := url.Parse(href)
	if err != nil || parsed.User != nil || parsed.Opaque != "" || strings.ContainsAny(parsed.Path, "\\\r\n\t\x00") {
		return false
	}
	if strings.HasPrefix(href, "/") {
		clean := path.Clean(parsed.Path)
		return parsed.Host == "" && (clean == "/app" || strings.HasPrefix(clean, "/app/")) &&
			(parsed.Path == clean || parsed.Path == clean+"/")
	}
	return parsed.Scheme == "https" && parsed.Hostname() != ""
}

// AdvertisementImageType reports a supported image media type from magic bytes.
func AdvertisementImageType(data []byte) (string, bool) {
	switch {
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "image/jpeg", true
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png", true
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp", true
	default:
		return "", false
	}
}

func validAdvertisementImage(data []byte, kind string) bool {
	if kind == "image/webp" {
		// A WebP file is a RIFF container with a declared length and at least
		// one image chunk. Browsers decode the WebP bitstream.
		if int64(binary.LittleEndian.Uint32(data[4:8])) != int64(len(data)-8) {
			return false
		}
		frame := false
		data = data[12:]
		for len(data) >= 8 {
			size := int64(binary.LittleEndian.Uint32(data[4:8]))
			next := 8 + size + size%2
			if next > int64(len(data)) {
				return false
			}
			switch string(data[:4]) {
			case "VP8 ", "VP8L", "ANMF":
				frame = frame || size > 0
			}
			data = data[next:]
		}
		return frame && len(data) == 0
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > maxAdvertisementPixels/config.Height {
		return false
	}
	_, _, err = image.Decode(bytes.NewReader(data))
	return err == nil
}

func validAdvertisementTitle(title string) bool {
	return title != "" && utf8.RuneCountInString(title) <= maxAdvertisementTitle && strings.TrimSpace(title) == title
}

func operatorAdvertisementImageURL(id string) string {
	return "/api/v1/operator/advertisements/" + id + "/image"
}

func customerAdvertisementImageURL(id, zone string, version int64) string {
	return "/api/offering/v1/advertisements/" + id + "/image?geo_zone_id=" + url.QueryEscape(zone) + "&v=" + strconv.FormatInt(version, 10)
}

func (s *PostgresStore) advertisementAccount(ctx context.Context) (string, error) {
	account := foundation.OperatorAccount(ctx)
	if account == "" {
		return "", foundation.ErrForbidden
	}
	return account, nil
}

func (s *PostgresStore) ownedAdvertisementZonity(ctx context.Context, zone string) error {
	account, err := s.advertisementAccount(ctx)
	if err != nil {
		return err
	}
	if !geoZonePattern.MatchString(zone) {
		return foundation.ErrInvalid
	}
	directory, ok := s.zones.(interface {
		ValidateOwned(context.Context, string, string) error
	})
	if !ok {
		return foundation.ErrUnavailable
	}
	return directory.ValidateOwned(ctx, account, zone)
}

func (s *PostgresStore) ensureAccountAdvertisements(ctx context.Context, account string) error {
	if s == nil || s.db == nil || account == "" {
		return foundation.ErrInvalid
	}
	var seeded bool
	err := s.db.QueryRowContext(ctx, `SELECT true FROM offering_advertisement_seeds WHERE operator_account_id=$1`, account).Scan(&seeded)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, `SELECT true FROM offering_advertisement_seeds WHERE operator_account_id=$1 FOR UPDATE`, account).Scan(&seeded); err == nil {
		return tx.Commit()
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for _, seed := range platformAdvertisementSeeds {
		image, err := advertisementSeedFS.ReadFile(seed.File)
		if err != nil {
			return fmt.Errorf("advertisement seed image: %w", err)
		}
		kind, ok := AdvertisementImageType(image)
		if !ok {
			return errors.New("advertisement seed image is not a supported type")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO offering_advertisements
			(id, operator_account_id, title, href, image, image_type, enabled, sponsored)
			VALUES ($1,$2,$3,$4,$5,$6,true,false)
			ON CONFLICT (id) DO NOTHING`, seedAdvertisementID(account, seed.Key), account, seed.Title, seed.Href, image, kind); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO offering_advertisement_seeds (operator_account_id) VALUES ($1) ON CONFLICT DO NOTHING`, account); err != nil {
		return err
	}
	return tx.Commit()
}

func scanAdvertisement(scanner interface{ Scan(...any) error }, imageURL func(string) string) (Advertisement, error) {
	var item Advertisement
	var hasImage bool
	if err := scanner.Scan(&item.ID, &item.Title, &item.Href, &item.Enabled, &item.Sponsored, &hasImage, &item.Version); err != nil {
		return Advertisement{}, err
	}
	item.HasImage = hasImage
	if hasImage {
		item.ImageURL = imageURL(item.ID)
	}
	return item, nil
}

const advertisementColumns = `id, title, href, enabled, sponsored, image IS NOT NULL, version`

// ListAdvertisements returns the operator account library, seeding starter ads once.
func (s *PostgresStore) ListAdvertisements(ctx context.Context) ([]Advertisement, error) {
	account, err := s.advertisementAccount(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.ensureAccountAdvertisements(ctx, account); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+advertisementColumns+` FROM offering_advertisements WHERE operator_account_id=$1 ORDER BY created_at, id`, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Advertisement{}
	for rows.Next() {
		item, err := scanAdvertisement(rows, operatorAdvertisementImageURL)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// GetAdvertisement returns one library ad owned by the operator account.
func (s *PostgresStore) GetAdvertisement(ctx context.Context, id string) (Advertisement, error) {
	account, err := s.advertisementAccount(ctx)
	if err != nil {
		return Advertisement{}, err
	}
	if !idPattern.MatchString(id) {
		return Advertisement{}, foundation.ErrInvalid
	}
	if err := s.ensureAccountAdvertisements(ctx, account); err != nil {
		return Advertisement{}, err
	}
	item, err := scanAdvertisement(s.db.QueryRowContext(ctx, `SELECT `+advertisementColumns+` FROM offering_advertisements WHERE id=$1 AND operator_account_id=$2`, id, account), operatorAdvertisementImageURL)
	if errors.Is(err, sql.ErrNoRows) {
		return Advertisement{}, foundation.ErrNotFound
	}
	return item, err
}

// CreateAdvertisement adds a library ad. The image is uploaded separately.
func (s *PostgresStore) CreateAdvertisement(ctx context.Context, in AdvertisementInput) (Advertisement, error) {
	account, err := s.advertisementAccount(ctx)
	if err != nil {
		return Advertisement{}, err
	}
	if !validAdvertisementTitle(in.Title) || !ValidAdvertisementHref(in.Href) {
		return Advertisement{}, foundation.ErrInvalid
	}
	if err := s.ensureAccountAdvertisements(ctx, account); err != nil {
		return Advertisement{}, err
	}
	id, err := newID()
	if err != nil {
		return Advertisement{}, err
	}
	enabled, sponsored := true, false
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	if in.Sponsored != nil {
		sponsored = *in.Sponsored
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO offering_advertisements
		(id, operator_account_id, title, href, enabled, sponsored) VALUES ($1,$2,$3,$4,$5,$6)`,
		id, account, in.Title, in.Href, enabled, sponsored); err != nil {
		return Advertisement{}, err
	}
	return s.GetAdvertisement(ctx, id)
}

// UpdateAdvertisement changes library fields when the version matches.
func (s *PostgresStore) UpdateAdvertisement(ctx context.Context, id string, in AdvertisementUpdate) (Advertisement, error) {
	account, err := s.advertisementAccount(ctx)
	if err != nil {
		return Advertisement{}, err
	}
	if !idPattern.MatchString(id) || in.Version < 1 {
		return Advertisement{}, foundation.ErrInvalid
	}
	current, err := s.GetAdvertisement(ctx, id)
	if err != nil {
		return Advertisement{}, err
	}
	title, href, enabled, sponsored := current.Title, current.Href, current.Enabled, current.Sponsored
	if in.Title != nil {
		title = *in.Title
	}
	if in.Href != nil {
		href = *in.Href
	}
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	if in.Sponsored != nil {
		sponsored = *in.Sponsored
	}
	if !validAdvertisementTitle(title) || !ValidAdvertisementHref(href) {
		return Advertisement{}, foundation.ErrInvalid
	}
	updated, err := scanAdvertisement(s.db.QueryRowContext(ctx, `UPDATE offering_advertisements
		SET title=$1, href=$2, enabled=$3, sponsored=$4, version=version+1, updated_at=now()
		WHERE id=$5 AND operator_account_id=$6 AND version=$7 RETURNING `+advertisementColumns,
		title, href, enabled, sponsored, id, account, in.Version), operatorAdvertisementImageURL)
	if errors.Is(err, sql.ErrNoRows) {
		return Advertisement{}, foundation.ErrConflict
	}
	return updated, err
}

// DeleteAdvertisement removes a library ad and every Zonity assignment.
func (s *PostgresStore) DeleteAdvertisement(ctx context.Context, id string) error {
	account, err := s.advertisementAccount(ctx)
	if err != nil {
		return err
	}
	if !idPattern.MatchString(id) {
		return foundation.ErrInvalid
	}
	if err := s.ensureAccountAdvertisements(ctx, account); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockAdvertisementAssignments(ctx, tx, account); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE offering_zonity_advertisement_sets s SET version=version+1, updated_at=now()
		WHERE s.operator_account_id=$1 AND EXISTS (SELECT 1 FROM offering_zonity_advertisements z
		WHERE z.operator_account_id=s.operator_account_id AND z.geo_zone_id=s.geo_zone_id AND z.advertisement_id=$2)`, account, id); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM offering_advertisements WHERE id=$1 AND operator_account_id=$2`, id, account)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return foundation.ErrNotFound
	}
	return tx.Commit()
}

// Assignment writes and global deletions share the operator account lock so a
// deletion advances the revision of every list that loses the advertisement.
func lockAdvertisementAssignments(ctx context.Context, tx *sql.Tx, account string) error {
	var locked string
	return tx.QueryRowContext(ctx, `SELECT operator_account_id FROM offering_advertisement_seeds WHERE operator_account_id=$1 FOR UPDATE`, account).Scan(&locked)
}

// SaveAdvertisementImage replaces the creative after validating type and size.
func (s *PostgresStore) SaveAdvertisementImage(ctx context.Context, id string, image []byte) (Advertisement, error) {
	account, err := s.advertisementAccount(ctx)
	if err != nil {
		return Advertisement{}, err
	}
	if !idPattern.MatchString(id) || len(image) == 0 || len(image) > MaxAdvertisementImage {
		return Advertisement{}, foundation.ErrInvalid
	}
	kind, ok := AdvertisementImageType(image)
	if !ok || !validAdvertisementImage(image, kind) {
		return Advertisement{}, foundation.ErrInvalid
	}
	if _, err := s.GetAdvertisement(ctx, id); err != nil {
		return Advertisement{}, err
	}
	updated, err := scanAdvertisement(s.db.QueryRowContext(ctx, `UPDATE offering_advertisements
		SET image=$1, image_type=$2, version=version+1, updated_at=now()
		WHERE id=$3 AND operator_account_id=$4 RETURNING `+advertisementColumns, image, kind, id, account), operatorAdvertisementImageURL)
	if errors.Is(err, sql.ErrNoRows) {
		return Advertisement{}, foundation.ErrNotFound
	}
	return updated, err
}

// AdvertisementImage returns the stored creative for an operator-owned ad.
func (s *PostgresStore) AdvertisementImage(ctx context.Context, id string) (AdvertisementImage, error) {
	account, err := s.advertisementAccount(ctx)
	if err != nil {
		return AdvertisementImage{}, err
	}
	if !idPattern.MatchString(id) {
		return AdvertisementImage{}, foundation.ErrInvalid
	}
	var image AdvertisementImage
	err = s.db.QueryRowContext(ctx, `SELECT image_type, image FROM offering_advertisements
		WHERE id=$1 AND operator_account_id=$2 AND image IS NOT NULL`, id, account).Scan(&image.ContentType, &image.Bytes)
	if errors.Is(err, sql.ErrNoRows) {
		return AdvertisementImage{}, foundation.ErrNotFound
	}
	return image, err
}

func (s *PostgresStore) ensureZonityAdvertisementSet(ctx context.Context, account, zone string) error {
	if err := s.ensureAccountAdvertisements(ctx, account); err != nil {
		return err
	}
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM offering_zonity_advertisement_sets
		WHERE operator_account_id=$1 AND geo_zone_id=$2)`, account, zone).Scan(&exists); err != nil || exists {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockAdvertisementAssignments(ctx, tx, account); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO offering_zonity_advertisement_sets (operator_account_id, geo_zone_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, account, zone)
	if err != nil {
		return err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 0 {
		return tx.Commit()
	}
	order := 0
	for _, seed := range platformAdvertisementSeeds {
		if seed.LibraryOnly {
			continue
		}
		id := seedAdvertisementID(account, seed.Key)
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT true FROM offering_advertisements WHERE id=$1 AND operator_account_id=$2`, id, account).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO offering_zonity_advertisements
			(operator_account_id, geo_zone_id, advertisement_id, sort_order, enabled) VALUES ($1,$2,$3,$4,true)`,
			account, zone, id, order); err != nil {
			return err
		}
		order++
	}
	return tx.Commit()
}

type advertisementSetReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readZonityAdvertisementSet(ctx context.Context, reader advertisementSetReader, account, zone string) (ZonityAdvertisementSet, error) {
	set := ZonityAdvertisementSet{GeoZoneID: zone, Advertisements: []ZonityAdvertisement{}}
	rows, err := reader.QueryContext(ctx, `SELECT s.version, COALESCE(p.id,''), COALESCE(p.title,''), COALESCE(p.href,''),
		COALESCE(p.enabled,false), COALESCE(p.sponsored,false), p.image IS NOT NULL, COALESCE(p.version,0),
		COALESCE(z.sort_order,0), COALESCE(z.enabled,false)
		FROM offering_zonity_advertisement_sets s
		LEFT JOIN offering_zonity_advertisements z USING (operator_account_id, geo_zone_id)
		LEFT JOIN offering_advertisements p ON p.id=z.advertisement_id AND p.operator_account_id=z.operator_account_id
		WHERE s.operator_account_id=$1 AND s.geo_zone_id=$2 ORDER BY z.sort_order`, account, zone)
	if err != nil {
		return ZonityAdvertisementSet{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var item ZonityAdvertisement
		var hasImage bool
		if err := rows.Scan(&set.Version, &item.ID, &item.Title, &item.Href, &item.Enabled, &item.Sponsored, &hasImage, &item.Version, &item.SortOrder, &item.Assigned); err != nil {
			return ZonityAdvertisementSet{}, err
		}
		if item.ID == "" {
			continue
		}
		item.HasImage = hasImage
		if hasImage {
			item.ImageURL = operatorAdvertisementImageURL(item.ID)
		}
		set.Advertisements = append(set.Advertisements, item)
	}
	return set, rows.Err()
}

// ListZonityAdvertisements returns the saved Zonity list, creating the starter list once.
func (s *PostgresStore) ListZonityAdvertisements(ctx context.Context, zone string) (ZonityAdvertisementSet, error) {
	if err := s.ownedAdvertisementZonity(ctx, zone); err != nil {
		return ZonityAdvertisementSet{}, err
	}
	account := foundation.OperatorAccount(ctx)
	if err := s.ensureZonityAdvertisementSet(ctx, account, zone); err != nil {
		return ZonityAdvertisementSet{}, err
	}
	return readZonityAdvertisementSet(ctx, s.db, account, zone)
}

// SaveZonityAdvertisements replaces one Zonity list. An empty list is a saved choice.
func (s *PostgresStore) SaveZonityAdvertisements(ctx context.Context, zone string, change ZonityAdvertisementChange) (ZonityAdvertisementSet, error) {
	if err := s.ownedAdvertisementZonity(ctx, zone); err != nil {
		return ZonityAdvertisementSet{}, err
	}
	if change.Version < 1 || change.Advertisements == nil || len(change.Advertisements) > 50 {
		return ZonityAdvertisementSet{}, foundation.ErrInvalid
	}
	account := foundation.OperatorAccount(ctx)
	if err := s.ensureZonityAdvertisementSet(ctx, account, zone); err != nil {
		return ZonityAdvertisementSet{}, err
	}
	seen := map[string]bool{}
	for _, item := range change.Advertisements {
		if !idPattern.MatchString(item.ID) || seen[item.ID] {
			return ZonityAdvertisementSet{}, foundation.ErrInvalid
		}
		seen[item.ID] = true
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ZonityAdvertisementSet{}, err
	}
	defer tx.Rollback()
	if err := lockAdvertisementAssignments(ctx, tx, account); err != nil {
		return ZonityAdvertisementSet{}, err
	}
	var version int64
	if err := tx.QueryRowContext(ctx, `SELECT version FROM offering_zonity_advertisement_sets
		WHERE operator_account_id=$1 AND geo_zone_id=$2 FOR UPDATE`, account, zone).Scan(&version); err != nil {
		return ZonityAdvertisementSet{}, err
	}
	if version != change.Version {
		return ZonityAdvertisementSet{}, foundation.ErrConflict
	}
	for _, item := range change.Advertisements {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT true FROM offering_advertisements WHERE id=$1 AND operator_account_id=$2`, item.ID, account).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return ZonityAdvertisementSet{}, foundation.ErrNotFound
		} else if err != nil {
			return ZonityAdvertisementSet{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM offering_zonity_advertisements WHERE operator_account_id=$1 AND geo_zone_id=$2`, account, zone); err != nil {
		return ZonityAdvertisementSet{}, err
	}
	for i, item := range change.Advertisements {
		enabled := true
		if item.Enabled != nil {
			enabled = *item.Enabled
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO offering_zonity_advertisements
			(operator_account_id, geo_zone_id, advertisement_id, sort_order, enabled) VALUES ($1,$2,$3,$4,$5)`,
			account, zone, item.ID, i, enabled); err != nil {
			return ZonityAdvertisementSet{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE offering_zonity_advertisement_sets SET version=version+1, updated_at=now()
		WHERE operator_account_id=$1 AND geo_zone_id=$2`, account, zone); err != nil {
		return ZonityAdvertisementSet{}, err
	}
	set, err := readZonityAdvertisementSet(ctx, tx, account, zone)
	if err != nil {
		return ZonityAdvertisementSet{}, err
	}
	if err := tx.Commit(); err != nil {
		return ZonityAdvertisementSet{}, err
	}
	return set, nil
}

// ListCustomerAdvertisements returns enabled ads with images for one membership Zonity.
func (s *PostgresStore) ListCustomerAdvertisements(ctx context.Context, zone string) (CustomerAdvertisementPage, error) {
	account, err := s.advertisementAccount(ctx)
	if err != nil {
		return CustomerAdvertisementPage{}, err
	}
	if !geoZonePattern.MatchString(zone) {
		return CustomerAdvertisementPage{}, foundation.ErrInvalid
	}
	if err := s.ensureZonityAdvertisementSet(ctx, account, zone); err != nil {
		return CustomerAdvertisementPage{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.id, p.title, p.href, p.sponsored, p.version
		FROM offering_zonity_advertisements z
		JOIN offering_advertisements p ON p.id=z.advertisement_id AND p.operator_account_id=z.operator_account_id
		WHERE z.operator_account_id=$1 AND z.geo_zone_id=$2 AND z.enabled AND p.enabled AND p.image IS NOT NULL
		ORDER BY z.sort_order, p.id`, account, zone)
	if err != nil {
		return CustomerAdvertisementPage{}, err
	}
	defer rows.Close()
	page := CustomerAdvertisementPage{GeoZoneID: zone, Advertisements: []CustomerAdvertisement{}}
	for rows.Next() {
		var item CustomerAdvertisement
		var version int64
		if err := rows.Scan(&item.ID, &item.Title, &item.Href, &item.Sponsored, &version); err != nil {
			return CustomerAdvertisementPage{}, err
		}
		item.ImageURL = customerAdvertisementImageURL(item.ID, zone, version)
		page.Advertisements = append(page.Advertisements, item)
	}
	return page, rows.Err()
}

// CustomerAdvertisementImage returns a creative only when the ad is visible in that Zonity.
func (s *PostgresStore) CustomerAdvertisementImage(ctx context.Context, id, zone string) (AdvertisementImage, error) {
	account, err := s.advertisementAccount(ctx)
	if err != nil {
		return AdvertisementImage{}, err
	}
	if !idPattern.MatchString(id) || !geoZonePattern.MatchString(zone) {
		return AdvertisementImage{}, foundation.ErrInvalid
	}
	if err := s.ensureZonityAdvertisementSet(ctx, account, zone); err != nil {
		return AdvertisementImage{}, err
	}
	var image AdvertisementImage
	err = s.db.QueryRowContext(ctx, `SELECT p.image_type, p.image
		FROM offering_zonity_advertisements z
		JOIN offering_advertisements p ON p.id=z.advertisement_id AND p.operator_account_id=z.operator_account_id
		WHERE z.operator_account_id=$1 AND z.geo_zone_id=$2 AND z.advertisement_id=$3
			AND z.enabled AND p.enabled AND p.image IS NOT NULL`, account, zone, id).Scan(&image.ContentType, &image.Bytes)
	if errors.Is(err, sql.ErrNoRows) {
		return AdvertisementImage{}, foundation.ErrNotFound
	}
	return image, err
}
