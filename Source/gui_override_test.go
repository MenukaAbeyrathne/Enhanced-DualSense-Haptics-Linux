package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGUIOverrideApplyPersistAndClear(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("EDS_CONFIG_DIR", dir)
	clearGUIOverride()
	defer clearGUIOverride()

	if got := userSettingsFilePath(); got != filepath.Join(dir, "user_settings.json") {
		t.Fatalf("userSettingsFilePath() = %q, want config dir path", got)
	}

	base := defaultUserSettings()
	if got := applyGUIOverride(base); got.Haptics.MasterPercent != 100 {
		t.Fatalf("without override master = %d, want 100", got.Haptics.MasterPercent)
	}

	yes, no := true, false
	p55, p150, p40, p0 := 55, 150, 40, 0
	override := guiOverride{
		HapticsMasterEnabled:      &yes,
		HapticsMasterPercent:      &p55,
		HapticsSurfaceEnabled:     &no,
		HapticsSurfacePercent:     &p150,
		HapticsImpactPercent:      &p150,
		L2BrakeEnabled:            &yes,
		L2BrakePercent:            &p0,
		ABSEnabled:                &no,
		ABSPercent:                &p40,
		LightingEnabled:           &no,
		LightingBrightnessPercent: &p40,
	}
	if err := setGUIOverride(override); err != nil {
		t.Fatalf("setGUIOverride: %v", err)
	}
	if !guiOverrideActive() {
		t.Fatal("override should be active")
	}
	if _, err := os.Stat(filepath.Join(dir, "gui_override.json")); err != nil {
		t.Fatalf("override file not written: %v", err)
	}

	got := applyGUIOverride(base)
	if got.Haptics.MasterPercent != 55 {
		t.Fatalf("master = %d, want 55", got.Haptics.MasterPercent)
	}
	if got.Haptics.SurfacePercent != 0 {
		t.Fatalf("disabled surface = %d, want 0", got.Haptics.SurfacePercent)
	}
	if got.Haptics.ImpactPercent != 150 {
		t.Fatalf("impact = %d, want 150", got.Haptics.ImpactPercent)
	}
	if got.AdaptiveTriggers.L2BrakePercent != 0 {
		t.Fatalf("L2 brake = %d, want 0", got.AdaptiveTriggers.L2BrakePercent)
	}
	if got.AdaptiveTriggers.ABSPercent != 0 {
		t.Fatalf("disabled ABS = %d, want 0", got.AdaptiveTriggers.ABSPercent)
	}
	if got.Lighting.Enabled || got.Lighting.BrightnessPercent != 40 {
		t.Fatalf("lighting = %v/%d, want disabled/40", got.Lighting.Enabled, got.Lighting.BrightnessPercent)
	}
	if base.Haptics.MasterPercent != 100 {
		t.Fatalf("applyGUIOverride mutated the base settings: %d", base.Haptics.MasterPercent)
	}

	// Values are clamped to the same ranges as the BeamNG settings.
	high := 999
	if err := setGUIOverride(guiOverride{HapticsMasterPercent: &high}); err != nil {
		t.Fatalf("setGUIOverride clamp: %v", err)
	}
	if got := applyGUIOverride(base).Haptics.MasterPercent; got != 200 {
		t.Fatalf("clamped master = %d, want 200", got)
	}

	// Simulate a fresh process: the override is read back from disk.
	guiOverrideState.mu.Lock()
	guiOverrideState.loaded = false
	guiOverrideState.data = guiOverride{}
	guiOverrideState.mu.Unlock()
	if got := applyGUIOverride(base).Haptics.MasterPercent; got != 200 {
		t.Fatalf("persisted override master = %d, want 200", got)
	}

	// Enabling a control without a percent restores a usable default.
	enabledOnly := guiOverride{HapticsImpactEnabled: &yes}
	cap := base
	cap.Haptics.ImpactPercent = 0
	if got := applyGUIOverrideWith(cap, enabledOnly); got.Haptics.ImpactPercent != 100 {
		t.Fatalf("enable-without-percent impact = %d, want 100", got.Haptics.ImpactPercent)
	}

	if err := clearGUIOverride(); err != nil {
		t.Fatalf("clearGUIOverride: %v", err)
	}
	if guiOverrideActive() {
		t.Fatal("override should be inactive after clear")
	}
	if _, err := os.Stat(filepath.Join(dir, "gui_override.json")); !os.IsNotExist(err) {
		t.Fatalf("override file should be removed, stat err = %v", err)
	}
}

// applyGUIOverrideWith applies an explicit override object without touching the
// global override state.
func applyGUIOverrideWith(s userSettings, o guiOverride) userSettings {
	applyBoolPercent(o.HapticsMasterEnabled, o.HapticsMasterPercent, &s.Haptics.MasterPercent)
	applyBoolPercent(o.HapticsSurfaceEnabled, o.HapticsSurfacePercent, &s.Haptics.SurfacePercent)
	applyBoolPercent(o.HapticsImpactEnabled, o.HapticsImpactPercent, &s.Haptics.ImpactPercent)
	return s
}
