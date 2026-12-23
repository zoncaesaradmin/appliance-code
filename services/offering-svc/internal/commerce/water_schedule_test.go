package commerce

import (
	"errors"
	"testing"
	"time"

	"appliance-code/services/offering-svc/internal/foundation"
)

func TestWaterScheduleChoosesNextWindowAfterCutoffAndExceptions(t *testing.T) {
	now := time.Date(2026, 12, 7, 6, 0, 0, 0, khataTime) // Monday, precisely one hour before opening.
	morning := WaterHours{Start: "07:00", End: "09:00"}
	evening := WaterHours{Start: "17:00", End: "19:00"}
	schedule := WaterSchedule{Version: 1,
		Weekly: []WaterWeeklyWindow{
			{WaterHours: morning, Days: []int{1, 2, 3}, Enabled: true},
			{WaterHours: evening, Days: []int{1, 2}, Enabled: true},
			{WaterHours: WaterHours{Start: "09:00", End: "10:00"}, Days: []int{2}},
		},
		Exceptions: []WaterDateException{
			{Date: "2026-12-08"},
			{Date: "2026-12-09", Windows: []WaterHours{{Start: "10:00", End: "11:00"}}},
		},
	}
	if err := schedule.normalize(); err != nil {
		t.Fatal(err)
	}
	availability := schedule.availability(now)
	for i, want := range []string{"2026-12-07 17:00", "2026-12-09 10:00", "2026-12-14 07:00"} {
		if got := availability.Windows[i].Start.In(khataTime).Format("2006-01-02 15:04"); got != want {
			t.Errorf("window %d = %s, want %s", i, got, want)
		}
	}
	if got := schedule.availability(now.Add(-time.Second)).Windows[0].Start.In(khataTime).Format("15:04"); got != "07:00" {
		t.Fatalf("window closed before the cutoff: %s", got)
	}

}

func TestWaterScheduleWithoutActiveWindowsUsesRegularOrdering(t *testing.T) {
	now := time.Date(2026, 12, 7, 7, 0, 0, 0, khataTime)
	hours := WaterHours{Start: "07:00", End: "09:00"}
	for _, schedule := range []WaterSchedule{
		{},
		{Version: 1},
		{Version: 2, Weekly: []WaterWeeklyWindow{{WaterHours: hours, Days: []int{1}, Enabled: false}}},
		{Version: 2, Exceptions: []WaterDateException{
			{Date: "2026-12-06", Windows: []WaterHours{hours}},
			{Date: "2026-12-08"},
		}},
	} {
		if got := schedule.availability(now); got != nil {
			t.Fatalf("schedule without active windows prevented regular orders: %+v", got)
		}
	}
	upcoming := WaterSchedule{Version: 2, Exceptions: []WaterDateException{{Date: "2026-12-08", Windows: []WaterHours{hours}}}}
	if got := upcoming.availability(now); got == nil || got.State != "available" || len(got.Windows) != 1 {
		t.Fatalf("custom delivery window alone should schedule orders: %+v", got)
	}
	if got := upcoming.availability(now.AddDate(0, 0, 1)); got == nil || got.State != "no_windows" {
		t.Fatalf("a delivery window past today's cutoff should not allow unscheduled checkout: %+v", got)
	}
}

func TestWaterScheduleRejectsOverlappingActiveWindows(t *testing.T) {
	schedule := WaterSchedule{Weekly: []WaterWeeklyWindow{
		{WaterHours: WaterHours{Start: "07:00", End: "09:00"}, Days: []int{1}, Enabled: true},
		{WaterHours: WaterHours{Start: "08:30", End: "11:00"}, Days: []int{1}, Enabled: true},
	}}
	if err := schedule.normalize(); !errors.Is(err, foundation.ErrInvalid) {
		t.Fatalf("overlap accepted: %v", err)
	}
	schedule.Weekly[1].Enabled = false
	if err := schedule.normalize(); err != nil {
		t.Fatalf("disabled window conflicts: %v", err)
	}
}

func TestWaterScheduleKeepsWallTimeAcrossDaylightSaving(t *testing.T) {
	var schedule WaterSchedule
	err := schedule.decode([]byte(`{
		"time_zone":"America/New_York",
		"weekly":[
			{"start":"02:00","end":"03:00","days":[0],"enabled":true},
			{"start":"07:00","end":"09:00","days":[0],"enabled":true}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		date, start string
		count       int
	}{
		{"2027-03-07", "12:00", 2},
		{"2027-03-14", "11:00", 1},
		{"2027-03-21", "11:00", 2},
	} {
		day, _ := time.Parse(waterDateLayout, tc.date)
		windows := schedule.windowsOn(day)
		if len(windows) != tc.count || windows[len(windows)-1].Start.Format("15:04") != tc.start {
			t.Fatalf("windows on %s = %+v, want %d windows ending with %s UTC", tc.date, windows, tc.count, tc.start)
		}
	}
	day, _ := time.Parse(waterDateLayout, "2027-03-14")
	start := waterDayStart(day, schedule.location())
	end := waterDayStart(day.AddDate(0, 0, 1), schedule.location())
	if got := end.Sub(start); got != 23*time.Hour {
		t.Fatalf("spring-forward business day = %v", got)
	}
}

func TestLegacyWaterScheduleRetainsItsOriginalTimeZone(t *testing.T) {
	var schedule WaterSchedule
	if err := schedule.decode([]byte(`{"version":1,"weekly":[{"start":"07:00","end":"09:00","days":[1],"enabled":true}]}`)); err != nil {
		t.Fatal(err)
	}
	day, _ := time.Parse(waterDateLayout, "2027-01-04")
	windows := schedule.windowsOn(day)
	if schedule.TimeZone != waterDefaultTimeZone || len(windows) != 1 || windows[0].Start.Format(time.RFC3339) != "2027-01-04T01:30:00Z" {
		t.Fatalf("legacy schedule changed time zone or shifted its delivery: %q, %+v", schedule.TimeZone, windows)
	}
}
