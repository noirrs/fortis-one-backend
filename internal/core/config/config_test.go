package config

import (
	"os"
	"testing"
)

func TestLoadConfig_SchedulerDefaults(t *testing.T) {
	os.Unsetenv("SCHEDULER_BASE_TIMEZONE")
	os.Unsetenv("SCHEDULER_MATERIALIZATION_HOUR")
	os.Unsetenv("TASKS_HORIZON_DAYS")

	cfg := LoadConfig()

	if cfg.Scheduler.BaseTimezone != "UTC" {
		t.Errorf("BaseTimezone default: got %q want UTC", cfg.Scheduler.BaseTimezone)
	}
	if cfg.Scheduler.MaterializationHour != 2 {
		t.Errorf("MaterializationHour default: got %d want 2", cfg.Scheduler.MaterializationHour)
	}
	if cfg.Tasks.HorizonDays != 30 {
		t.Errorf("HorizonDays default: got %d want 30", cfg.Tasks.HorizonDays)
	}
}

func TestLoadConfig_SchedulerFromEnv(t *testing.T) {
	t.Setenv("SCHEDULER_BASE_TIMEZONE", "Asia/Tokyo")
	t.Setenv("SCHEDULER_MATERIALIZATION_HOUR", "4")
	t.Setenv("TASKS_HORIZON_DAYS", "45")

	cfg := LoadConfig()

	if cfg.Scheduler.BaseTimezone != "Asia/Tokyo" {
		t.Errorf("BaseTimezone: got %q", cfg.Scheduler.BaseTimezone)
	}
	if cfg.Scheduler.MaterializationHour != 4 {
		t.Errorf("MaterializationHour: got %d", cfg.Scheduler.MaterializationHour)
	}
	if cfg.Tasks.HorizonDays != 45 {
		t.Errorf("HorizonDays: got %d", cfg.Tasks.HorizonDays)
	}
}
