package commerce

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"appliance-code/services/offering-svc/internal/foundation"
)

const (
	waterCutoff     = time.Hour
	waterDateLayout = "2006-01-02"
)

type WaterHours struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type WaterWeeklyWindow struct {
	WaterHours
	Days    []int `json:"days"`
	Enabled bool  `json:"enabled"`
}

type WaterDateException struct {
	Date            string       `json:"date"`
	Windows         []WaterHours `json:"windows"`
	InheritWeekly   bool         `json:"inherit_weekly,omitempty"`
	DisabledWindows []WaterHours `json:"disabled_windows,omitempty"`
}

type WaterSchedule struct {
	Version    int64                `json:"version"`
	Weekly     []WaterWeeklyWindow  `json:"weekly"`
	Exceptions []WaterDateException `json:"exceptions"`
}

type WaterWindow struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type WaterAvailability struct {
	State   string        `json:"state"`
	Windows []WaterWindow `json:"windows"`
}

func waterDay(now time.Time) time.Time {
	local := now.In(khataTime)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, khataTime)
}

func validateWaterHours(windows []WaterHours) error {
	sorted := slices.Clone(windows)
	slices.SortFunc(sorted, func(a, b WaterHours) int { return strings.Compare(a.Start, b.Start) })
	previousEnd := ""
	for _, window := range sorted {
		for _, clock := range []string{window.Start, window.End} {
			if _, err := time.Parse("15:04", clock); len(clock) != 5 || err != nil {
				return fmt.Errorf("%w: enter a valid start and end time", foundation.ErrInvalid)
			}
		}
		if window.Start >= window.End || previousEnd > window.Start {
			return fmt.Errorf("%w: delivery windows must end after they start and cannot overlap", foundation.ErrInvalid)
		}
		previousEnd = window.End
	}
	return nil
}

func (schedule *WaterSchedule) normalize() error {
	if schedule.Version < 0 || len(schedule.Weekly) > 56 || len(schedule.Exceptions) > 366 {
		return foundation.ErrInvalid
	}
	if schedule.Weekly == nil {
		schedule.Weekly = []WaterWeeklyWindow{}
	}
	if schedule.Exceptions == nil {
		schedule.Exceptions = []WaterDateException{}
	}
	var days [7][]WaterHours
	for _, weekly := range schedule.Weekly {
		if len(weekly.Days) == 0 || len(weekly.Days) > 7 {
			return foundation.ErrInvalid
		}
		if err := validateWaterHours([]WaterHours{weekly.WaterHours}); err != nil {
			return err
		}
		seen := [7]bool{}
		for _, day := range weekly.Days {
			if day < 0 || day > 6 || seen[day] {
				return foundation.ErrInvalid
			}
			seen[day] = true
			if weekly.Enabled {
				days[day] = append(days[day], weekly.WaterHours)
			}
		}
	}
	for _, windows := range days {
		if err := validateWaterHours(windows); err != nil {
			return err
		}
	}
	dates := make(map[string]bool)
	for i, exception := range schedule.Exceptions {
		if day, err := time.Parse(waterDateLayout, exception.Date); err != nil || day.Format(waterDateLayout) != exception.Date ||
			dates[exception.Date] || len(exception.Windows) > 24 || len(exception.DisabledWindows) > 56 ||
			(exception.InheritWeekly && len(exception.Windows) > 0) {
			return foundation.ErrInvalid
		}
		dates[exception.Date] = true
		if err := validateWaterHours(exception.Windows); err != nil {
			return err
		}
		for _, window := range exception.DisabledWindows {
			if err := validateWaterHours([]WaterHours{window}); err != nil {
				return err
			}
		}
		if exception.Windows == nil {
			schedule.Exceptions[i].Windows = []WaterHours{}
		}
	}
	return nil
}

func (schedule WaterSchedule) weeklyHours(day time.Time) []WaterHours {
	var hours []WaterHours
	for _, rule := range schedule.Weekly {
		if rule.Enabled && slices.Contains(rule.Days, int(day.Weekday())) {
			hours = append(hours, rule.WaterHours)
		}
	}
	return hours
}

func (schedule WaterSchedule) dayHours(day time.Time) (hours, disabled []WaterHours) {
	date := day.Format(waterDateLayout)
	index := slices.IndexFunc(schedule.Exceptions, func(exception WaterDateException) bool { return exception.Date == date })
	if index < 0 {
		return schedule.weeklyHours(day), nil
	}
	exception := schedule.Exceptions[index]
	if exception.InheritWeekly {
		return schedule.weeklyHours(day), exception.DisabledWindows
	}
	if len(exception.Windows) == 0 {
		// Older all-day closures still show their weekly windows as off in the day view.
		hours = schedule.weeklyHours(day)
		return hours, hours
	}
	return exception.Windows, exception.DisabledWindows
}

func windowOn(day time.Time, hours WaterHours) WaterWindow {
	date := day.Format(waterDateLayout)
	start, _ := time.ParseInLocation("2006-01-02 15:04", date+" "+hours.Start, khataTime)
	end, _ := time.ParseInLocation("2006-01-02 15:04", date+" "+hours.End, khataTime)
	return WaterWindow{start.UTC(), end.UTC()}
}

func (schedule WaterSchedule) windowsOn(day time.Time) []WaterWindow {
	hours, disabled := schedule.dayHours(day)
	result := make([]WaterWindow, 0, len(hours))
	for _, window := range hours {
		if !slices.Contains(disabled, window) {
			result = append(result, windowOn(day, window))
		}
	}
	slices.SortFunc(result, func(a, b WaterWindow) int { return a.Start.Compare(b.Start) })
	return result
}

func (schedule WaterSchedule) hasWindowsOnOrAfter(day time.Time) bool {
	if slices.ContainsFunc(schedule.Weekly, func(window WaterWeeklyWindow) bool { return window.Enabled }) {
		return true
	}
	date := day.Format(waterDateLayout)
	return slices.ContainsFunc(schedule.Exceptions, func(exception WaterDateException) bool {
		return exception.Date >= date && len(exception.Windows) > 0
	})
}

func (schedule WaterSchedule) availability(now time.Time) *WaterAvailability {
	day := waterDay(now)
	if !schedule.hasWindowsOnOrAfter(day) {
		return nil
	}
	result := &WaterAvailability{State: "no_windows", Windows: []WaterWindow{}}
	for offset := 0; offset < 366; offset++ {
		for _, window := range schedule.windowsOn(day.AddDate(0, 0, offset)) {
			if now.Before(window.Start.Add(-waterCutoff)) {
				result.Windows = append(result.Windows, window)
				result.State = "available"
				if len(result.Windows) == 3 {
					return result
				}
			}
		}
	}
	return result
}

func readWaterSchedule(ctx context.Context, db queryRow, account, provider, zone string) (WaterSchedule, error) {
	schedule := WaterSchedule{Weekly: []WaterWeeklyWindow{}, Exceptions: []WaterDateException{}}
	var data []byte
	err := db.QueryRowContext(ctx, `SELECT settings,version FROM offering_water_schedules WHERE account_id=$1 AND provider_id=$2 AND zone_id=$3`, account, provider, zone).Scan(&data, &schedule.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return schedule, nil
	}
	if err != nil {
		return schedule, err
	}
	version := schedule.Version
	err = json.Unmarshal(data, &schedule)
	schedule.Version = version
	return schedule, err
}

func lockWaterSchedule(ctx context.Context, tx *sql.Tx, account, provider, zone string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "water-schedule:"+account+":"+provider+":"+zone)
	return err
}

func (s *PostgresStore) WaterSchedule(ctx context.Context, actor, provider, zone string) (WaterSchedule, error) {
	account := foundation.OperatorAccount(ctx)
	if account == "" || !idPattern.MatchString(provider) || !geoZonePattern.MatchString(zone) {
		return WaterSchedule{}, foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, provider, false, false); err != nil {
		return WaterSchedule{}, err
	}
	return readWaterSchedule(ctx, s.db, account, provider, zone)
}

func (s *PostgresStore) SaveWaterSchedule(ctx context.Context, actor, provider, zone string, schedule WaterSchedule) (WaterSchedule, error) {
	account := foundation.OperatorAccount(ctx)
	if err := s.authorizeWaterScheduleEdit(ctx, account, actor, provider, zone); err != nil {
		return WaterSchedule{}, err
	}
	if err := schedule.normalize(); err != nil {
		return WaterSchedule{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return WaterSchedule{}, err
	}
	defer tx.Rollback()
	if err = lockWaterSchedule(ctx, tx, account, provider, zone); err != nil {
		return WaterSchedule{}, err
	}
	current, err := readWaterSchedule(ctx, tx, account, provider, zone)
	if err != nil {
		return WaterSchedule{}, err
	}
	if current.Version != schedule.Version {
		return WaterSchedule{}, foundation.ErrConflict
	}
	// Keep an untouched schedule in the existing unscheduled mode.
	if current.Version == 0 && len(schedule.Weekly) == 0 && len(schedule.Exceptions) == 0 {
		return current, nil
	}
	schedule.Version++
	if err := writeWaterSchedule(ctx, tx, account, provider, zone, schedule); err != nil {
		return WaterSchedule{}, err
	}
	if err := updateWaterAssignments(ctx, tx, account, provider, zone, schedule, nil, time.Now()); err != nil {
		return WaterSchedule{}, err
	}
	return schedule, tx.Commit()
}

func (s *PostgresStore) authorizeWaterScheduleEdit(ctx context.Context, account, actor, provider, zone string) error {
	if account == "" || !idPattern.MatchString(provider) || !geoZonePattern.MatchString(zone) {
		return foundation.ErrInvalid
	}
	if err := s.policy.AuthorizeProvider(ctx, actor, provider, false, true); err != nil {
		return err
	}
	coverage, err := s.enabledMenuCoverage(ctx, account, provider)
	if err != nil {
		return err
	}
	if !slices.Contains(coverage, MenuCoverageKey{ZonityID: zone, Slug: waterCanSlug}) {
		return foundation.ErrForbidden
	}
	return s.zones.Validate(ctx, account, zone)
}

func writeWaterSchedule(ctx context.Context, tx *sql.Tx, account, provider, zone string, schedule WaterSchedule) error {
	data, err := json.Marshal(schedule)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO offering_water_schedules(account_id,provider_id,zone_id,version,settings)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT(account_id,provider_id,zone_id)
		DO UPDATE SET version=excluded.version,settings=excluded.settings`, account, provider, zone, schedule.Version, data)
	return err
}

func (s *PostgresStore) waterAvailability(ctx context.Context, account, zone string, providers []string) (map[string]*WaterAvailability, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT provider_id,settings,version FROM offering_water_schedules
		WHERE account_id=$1 AND zone_id=$2 AND provider_id=ANY($3)`, account, zone, providers)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	result := make(map[string]*WaterAvailability)
	for rows.Next() {
		var provider string
		var data []byte
		var version int64
		if err = rows.Scan(&provider, &data, &version); err != nil {
			return nil, err
		}
		var schedule WaterSchedule
		if err = json.Unmarshal(data, &schedule); err != nil {
			return nil, err
		}
		schedule.Version = version
		result[provider] = schedule.availability(now)
	}
	return result, rows.Err()
}
