package commerce

import (
	"context"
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
	Skipped    bool  `json:"skipped"`
	CanChange  bool  `json:"can_change"`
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

type WaterDayWindowChange struct {
	WaterWindow
	ZonityID string `json:"zonity_id"`
	Enabled  *bool  `json:"enabled"`
}

func waterDayStart(day time.Time, location *time.Location) time.Time {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, location)
	if waterDay(start, location).Before(day) {
		// The zone jumped over midnight. Its next transition opens the day.
		_, start = start.ZoneBounds()
	}
	return start
}

func (s *PostgresStore) ChangeWaterDayWindow(ctx context.Context, actor, provider, date, deviceZone string, change WaterDayWindowChange) error {
	day, err := time.Parse(waterDateLayout, date)
	if err != nil || day.Format(waterDateLayout) != date || change.Enabled == nil || !change.Start.Before(change.End) {
		return foundation.ErrInvalid
	}
	account, zone := foundation.OperatorAccount(ctx), change.ZonityID
	access, err := s.authorizeWaterScheduleEdit(ctx, account, actor, provider, zone)
	if err != nil {
		return err
	}
	location, err := loadWaterTimeZone(providerTimeZone(access, deviceZone))
	if err != nil {
		return err
	}
	if !waterDay(change.Start, location).Equal(day) {
		return foundation.ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockWaterSchedule(ctx, tx, account, provider, zone); err != nil {
		return err
	}
	schedule, err := readWaterSchedule(ctx, tx, account, provider, zone)
	if err != nil {
		return err
	}
	windowDay := waterDay(change.Start, schedule.location())
	windowDate := windowDay.Format(waterDateLayout)
	hours, disabled := schedule.dayHours(windowDay)
	index := slices.IndexFunc(hours, func(hours WaterHours) bool {
		window, valid := schedule.windowOn(windowDay, hours)
		return valid && window.Start.Equal(change.Start) && window.End.Equal(change.End)
	})
	now := time.Now()
	if index < 0 || !change.Start.After(now) {
		return foundation.ErrConflict
	}
	window := hours[index]
	currentlyEnabled := !slices.Contains(disabled, window)
	if *change.Enabled == currentlyEnabled {
		return nil
	}
	if *change.Enabled {
		disabled = slices.DeleteFunc(slices.Clone(disabled), func(hours WaterHours) bool { return hours == window })
	} else {
		disabled = append(slices.Clone(disabled), window)
	}
	index = slices.IndexFunc(schedule.Exceptions, func(exception WaterDateException) bool { return exception.Date == windowDate })
	exception := WaterDateException{Date: windowDate, Windows: []WaterHours{}, InheritWeekly: true, DisabledWindows: disabled}
	if index >= 0 {
		// A legacy whole-day closure becomes individual skipped windows when one is restored.
		if windows := schedule.Exceptions[index].Windows; len(windows) > 0 {
			exception.Windows = windows
			exception.InheritWeekly = false
		}
		if exception.InheritWeekly && len(disabled) == 0 {
			schedule.Exceptions = slices.Delete(schedule.Exceptions, index, index+1)
		} else {
			schedule.Exceptions[index] = exception
		}
	} else {
		schedule.Exceptions = append(schedule.Exceptions, exception)
	}
	if err := schedule.normalize(); err != nil {
		return err
	}
	schedule.Version++
	if err := writeWaterSchedule(ctx, tx, account, provider, zone, schedule); err != nil {
		return err
	}
	var source *WaterWindow
	if !*change.Enabled {
		source = &change.WaterWindow
	}
	if err := updateWaterAssignments(ctx, tx, account, provider, zone, schedule, source, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PostgresStore) WaterDeliveryDay(ctx context.Context, actor, provider, date, deviceZone string) (WaterDeliveryDay, error) {
	result := WaterDeliveryDay{Date: date, Runs: []WaterRun{}}
	day, err := time.Parse(waterDateLayout, date)
	if err != nil || day.Format(waterDateLayout) != date || !idPattern.MatchString(provider) {
		return result, foundation.ErrInvalid
	}
	access, err := s.policy.ResolveProviderAccess(ctx, actor, provider)
	if err != nil {
		return result, err
	}
	account := foundation.OperatorAccount(ctx)
	if account == "" {
		return result, foundation.ErrForbidden
	}
	location, err := loadWaterTimeZone(providerTimeZone(access, deviceZone))
	if err != nil {
		return result, err
	}
	start, end := waterDayStart(day, location), waterDayStart(day.AddDate(0, 0, 1), location)
	runs := make(map[waterRunKey]WaterRun)
	if start.Before(end) && end.After(time.Now()) {
		if err = s.loadWaterDaySchedules(ctx, account, provider, start, end, runs); err != nil {
			return result, err
		}
	}
	if err = s.loadWaterDayOrders(ctx, account, provider, start, end, runs); err != nil {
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

func (s *PostgresStore) loadWaterDaySchedules(ctx context.Context, account, provider string, start, end time.Time, runs map[waterRunKey]WaterRun) error {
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
	now := time.Now()
	for rows.Next() {
		var zone string
		var data []byte
		if err = rows.Scan(&zone, &data); err != nil {
			return err
		}
		var schedule WaterSchedule
		if err = schedule.decode(data); err != nil {
			return err
		}
		last := waterDay(end.Add(-time.Nanosecond), schedule.location())
		for day := waterDay(start, schedule.location()); !day.After(last); day = day.AddDate(0, 0, 1) {
			hours, disabled := schedule.dayHours(day)
			for _, entry := range hours {
				window, valid := schedule.windowOn(day, entry)
				if !valid || window.Start.Before(start) || !window.Start.Before(end) {
					continue
				}
				skipped := slices.Contains(disabled, entry)
				runs[waterRunKey{zone, window.Start, window.End}] = WaterRun{
					WaterWindow: window, Scheduled: !skipped, Skipped: skipped, CanChange: window.Start.After(now),
				}
			}
		}
	}
	return rows.Err()
}

func (s *PostgresStore) loadWaterDayOrders(ctx context.Context, account, provider string, start, end time.Time, runs map[waterRunKey]WaterRun) error {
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
	GROUP BY o.geo_zone_id,o.window_start,o.window_end`, account, provider, start, end)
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
		plan := runs[key]
		run.Scheduled, run.Skipped, run.CanChange = plan.Scheduled, plan.Skipped, plan.CanChange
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
