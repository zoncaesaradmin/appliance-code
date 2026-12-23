package commerce

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"appliance-code/services/offering-svc/internal/foundation"
)

type WaterRun struct {
	Zonity ZonityOption `json:"zonity"`
	WaterWindow
	Scheduled  bool  `json:"scheduled"`
	Orders     int64 `json:"orders"`
	OpenOrders int64 `json:"open_orders"`
	Cans       int64 `json:"cans"`
}

type WaterDeliveryDay struct {
	Date string     `json:"date"`
	Runs []WaterRun `json:"runs"`
}

type waterRunKey struct {
	zone       string
	start, end time.Time
}

func (s *PostgresStore) WaterDeliveryDay(ctx context.Context, actor, provider, date string) (WaterDeliveryDay, error) {
	result := WaterDeliveryDay{Date: date, Runs: []WaterRun{}}
	day, err := time.ParseInLocation(waterDateLayout, date, khataTime)
	if err != nil || day.Format(waterDateLayout) != date || !idPattern.MatchString(provider) {
		return result, foundation.ErrInvalid
	}
	if err = s.policy.AuthorizeProvider(ctx, actor, provider, false, false); err != nil {
		return result, err
	}
	account := foundation.OperatorAccount(ctx)
	if account == "" {
		return result, foundation.ErrForbidden
	}
	runs := make(map[waterRunKey]WaterRun)
	if !day.Before(waterDay(time.Now())) {
		if err = s.loadWaterDaySchedules(ctx, account, provider, day, runs); err != nil {
			return result, err
		}
	}
	if err = s.loadWaterDayOrders(ctx, account, provider, day, runs); err != nil {
		return result, err
	}
	ids := make([]string, 0, len(runs))
	for key := range runs {
		ids = append(ids, key.zone)
	}
	slices.Sort(ids)
	zones := s.waterRunZonities(ctx, actor, provider, account, slices.Compact(ids))
	for key, run := range runs {
		run.Zonity = zones[key.zone]
		if run.Zonity.ID == "" {
			run.Zonity.ID, run.Zonity.Name = key.zone, key.zone
		}
		result.Runs = append(result.Runs, run)
	}
	slices.SortFunc(result.Runs, func(a, b WaterRun) int {
		if order := a.Start.Compare(b.Start); order != 0 {
			return order
		}
		if order := strings.Compare(a.Zonity.Name, b.Zonity.Name); order != 0 {
			return order
		}
		if order := strings.Compare(a.Zonity.ID, b.Zonity.ID); order != 0 {
			return order
		}
		return a.End.Compare(b.End)
	})
	return result, nil
}

func (s *PostgresStore) loadWaterDaySchedules(ctx context.Context, account, provider string, day time.Time, runs map[waterRunKey]WaterRun) error {
	if err := s.policy.CheckCommerce(ctx, nil, provider, waterCanSlug); err != nil {
		if errors.Is(err, foundation.ErrForbidden) || errors.Is(err, foundation.ErrNotFound) || errors.Is(err, foundation.ErrCatalogDisabled) {
			return nil
		}
		return err
	}
	coverage, err := s.enabledMenuCoverage(ctx, account, provider)
	if err != nil {
		return err
	}
	zones := make([]string, 0, len(coverage))
	for _, key := range coverage {
		if key.Slug == waterCanSlug {
			zones = append(zones, key.ZonityID)
		}
	}
	if len(zones) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT zone_id,settings FROM offering_water_schedules
		WHERE account_id=$1 AND provider_id=$2 AND zone_id=ANY($3)`, account, provider, zones)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var zone string
		var data []byte
		if err = rows.Scan(&zone, &data); err != nil {
			return err
		}
		var schedule WaterSchedule
		if err = json.Unmarshal(data, &schedule); err != nil {
			return err
		}
		for _, window := range schedule.windowsOn(day) {
			runs[waterRunKey{zone, window.Start, window.End}] = WaterRun{WaterWindow: window, Scheduled: true}
		}
	}
	return rows.Err()
}

func (s *PostgresStore) loadWaterDayOrders(ctx context.Context, account, provider string, day time.Time, runs map[waterRunKey]WaterRun) error {
	rows, err := s.db.QueryContext(ctx, `WITH day_orders AS (
		SELECT o.id,o.geo_zone_id,o.status,w.window_start,w.window_end
		FROM offering_water_order_windows w JOIN offering_orders o ON o.id=w.order_id
		WHERE o.operator_account_id=$1 AND o.provider_id=$2 AND w.window_start >= $3 AND w.window_start < $4
	)
	SELECT o.geo_zone_id,o.window_start,o.window_end,count(*),
		count(*) FILTER (WHERE o.status IN ('submitted','acknowledged','accepted')),
		COALESCE(sum(lines.cans) FILTER (WHERE o.status NOT IN ('declined','cancelled')),0)
	FROM day_orders o
	LEFT JOIN LATERAL (SELECT sum(quantity) AS cans FROM offering_order_lines WHERE order_id=o.id) lines ON true
	GROUP BY o.geo_zone_id,o.window_start,o.window_end`, account, provider, day, day.AddDate(0, 0, 1))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var zone string
		var run WaterRun
		if err = rows.Scan(&zone, &run.Start, &run.End, &run.Orders, &run.OpenOrders, &run.Cans); err != nil {
			return err
		}
		run.Start, run.End = run.Start.UTC(), run.End.UTC()
		key := waterRunKey{zone, run.Start, run.End}
		run.Scheduled = runs[key].Scheduled
		runs[key] = run
	}
	return rows.Err()
}

func (s *PostgresStore) waterRunZonities(ctx context.Context, actor, provider, account string, ids []string) map[string]ZonityOption {
	zones := make(map[string]ZonityOption, len(ids))
	if len(ids) == 0 {
		return zones
	}
	resolved, search, err := s.resolveZonitySearch(ctx, actor, provider)
	if err == nil && resolved == account && search != nil {
		for batch := range slices.Chunk(ids, 100) {
			page, err := s.nearbyMenuZonities(ctx, account, *search, 0, batch)
			if err != nil {
				break
			}
			for _, zone := range page.Selected {
				zones[zone.ID] = zone
			}
		}
	}
	if directory, ok := s.zones.(interface {
		Zonity(context.Context, string, string) (ZonityOption, error)
	}); ok {
		for _, id := range ids {
			if zones[id].ID != "" {
				continue
			}
			zone, err := directory.Zonity(ctx, account, id)
			if err == nil {
				zones[id] = zone
			}
		}
	}
	return zones
}
