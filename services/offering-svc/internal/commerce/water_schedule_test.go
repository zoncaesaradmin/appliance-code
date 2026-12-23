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
