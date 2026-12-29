package main

// GUI override layer.
//
// The BeamNG mod is normally the source of truth for user settings. The
// optional Qt GUI (or the hub command interface) can override the same values
// locally. Overrides are applied when settings are read, so they never change
// the telemetry protocol or the Common Feel Engine math. Overrides are
// persisted in gui_override.json so they survive bridge restarts. Clearing the
// override returns control to the BeamNG mod ("Follow BeamNG settings").

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type guiOverride struct {
	HapticsMasterEnabled      *bool `json:"haptics_master_enabled,omitempty"`
	HapticsMasterPercent      *int  `json:"haptics_master_percent,omitempty"`
	HapticsSurfaceEnabled     *bool `json:"haptics_surface_enabled,omitempty"`
	HapticsSurfacePercent     *int  `json:"haptics_surface_percent,omitempty"`
	HapticsImpactEnabled      *bool `json:"haptics_impact_enabled,omitempty"`
	HapticsImpactPercent      *int  `json:"haptics_impact_percent,omitempty"`
	L2BrakeEnabled            *bool `json:"l2_brake_enabled,omitempty"`
	L2BrakePercent            *int  `json:"l2_brake_percent,omitempty"`
	ABSEnabled                *bool `json:"abs_enabled,omitempty"`
	ABSPercent                *int  `json:"abs_percent,omitempty"`
	R2ThrottleEnabled         *bool `json:"r2_throttle_enabled,omitempty"`
	R2ThrottlePercent         *int  `json:"r2_throttle_percent,omitempty"`
	R2EffectsEnabled          *bool `json:"r2_effects_enabled,omitempty"`
	R2EffectsPercent          *int  `json:"r2_effects_percent,omitempty"`
	LightingEnabled           *bool `json:"lighting_enabled,omitempty"`
	LightingBrightnessPercent *int  `json:"lighting_brightness_percent,omitempty"`
}

func (o guiOverride) empty() bool {
	return o == guiOverride{}
}

func (o *guiOverride) normalize() {
	clampP := func(v *int) *int {
		if v == nil {
			return nil
		}
		c := clampPercent(*v)
		return &c
	}
	clampL := func(v *int) *int {
		if v == nil {
			return nil
		}
		c := clampInt(*v, 0, 100)
		return &c
	}
	o.HapticsMasterPercent = clampP(o.HapticsMasterPercent)
	o.HapticsSurfacePercent = clampP(o.HapticsSurfacePercent)
	o.HapticsImpactPercent = clampP(o.HapticsImpactPercent)
	o.L2BrakePercent = clampP(o.L2BrakePercent)
	o.ABSPercent = clampP(o.ABSPercent)
	o.R2ThrottlePercent = clampP(o.R2ThrottlePercent)
	o.R2EffectsPercent = clampP(o.R2EffectsPercent)
	o.LightingBrightnessPercent = clampL(o.LightingBrightnessPercent)
}

var guiOverrideState struct {
	mu     sync.RWMutex
	loaded bool
	data   guiOverride
}

func guiOverridePath() string {
	if dir := platformConfigDir(); dir != "" {
		return filepath.Join(dir, "gui_override.json")
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Clean(filepath.Join(filepath.Dir(exe), "..", "Config", "gui_override.json"))
	}
	return "gui_override.json"
}

func ensureGUIOverrideLoadedLocked() {
	if guiOverrideState.loaded {
		return
	}
	guiOverrideState.loaded = true
	data, err := os.ReadFile(guiOverridePath())
	if err != nil {
		return
	}
	var o guiOverride
	if json.Unmarshal(data, &o) == nil {
		o.normalize()
		guiOverrideState.data = o
	}
}

func currentGUIOverride() guiOverride {
	guiOverrideState.mu.Lock()
	ensureGUIOverrideLoadedLocked()
	o := guiOverrideState.data
	guiOverrideState.mu.Unlock()
	return o
}

func guiOverrideActive() bool {
	return !currentGUIOverride().empty()
}

// setGUIOverride parses and stores a complete override map. A nil or empty
// object clears the override. The change is persisted to disk.
func setGUIOverride(o guiOverride) error {
	o.normalize()
	path := guiOverridePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	guiOverrideState.mu.Lock()
	guiOverrideState.loaded = true
	old := guiOverrideState.data
	guiOverrideState.data = o
	guiOverrideState.mu.Unlock()
	if o.empty() {
		_ = os.Remove(path)
	} else {
		data, err := json.MarshalIndent(o, "", "  ")
		if err != nil {
			return err
		}
		data = append(data, '\n')
		if err := os.WriteFile(path, data, 0o644); err != nil {
			guiOverrideState.mu.Lock()
			guiOverrideState.data = old
			guiOverrideState.mu.Unlock()
			return err
		}
	}
	return nil
}

func clearGUIOverride() error {
	path := guiOverridePath()
	guiOverrideState.mu.Lock()
	guiOverrideState.loaded = true
	guiOverrideState.data = guiOverride{}
	guiOverrideState.mu.Unlock()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func applyBoolPercent(enabled *bool, percent *int, current *int) {
	if enabled != nil {
		if !*enabled {
			*current = 0
			return
		}
		// Enabling without an explicit slider value restores a sensible default
		// if the value was zeroed by a previous disable.
		if *current == 0 && percent == nil {
			*current = 100
		}
	}
	if percent != nil {
		*current = clampPercent(*percent)
	}
}

// applyGUIOverride merges the GUI override over the effective settings.
func applyGUIOverride(s userSettings) userSettings {
	o := currentGUIOverride()
	if o.empty() {
		return s
	}
	applyBoolPercent(o.HapticsMasterEnabled, o.HapticsMasterPercent, &s.Haptics.MasterPercent)
	applyBoolPercent(o.HapticsSurfaceEnabled, o.HapticsSurfacePercent, &s.Haptics.SurfacePercent)
	applyBoolPercent(o.HapticsImpactEnabled, o.HapticsImpactPercent, &s.Haptics.ImpactPercent)
	applyBoolPercent(o.L2BrakeEnabled, o.L2BrakePercent, &s.AdaptiveTriggers.L2BrakePercent)
	applyBoolPercent(o.ABSEnabled, o.ABSPercent, &s.AdaptiveTriggers.ABSPercent)
	applyBoolPercent(o.R2ThrottleEnabled, o.R2ThrottlePercent, &s.AdaptiveTriggers.R2ThrottlePercent)
	applyBoolPercent(o.R2EffectsEnabled, o.R2EffectsPercent, &s.AdaptiveTriggers.R2EffectsPercent)
	if o.LightingEnabled != nil {
		s.Lighting.Enabled = *o.LightingEnabled
	}
	if o.LightingBrightnessPercent != nil {
		s.Lighting.BrightnessPercent = clampInt(*o.LightingBrightnessPercent, 0, 100)
	}
	return s
}

func guiOverrideSummary(o guiOverride) string {
	if o.empty() {
		return "none (following BeamNG mod settings)"
	}
	data, _ := json.Marshal(o)
	return fmt.Sprintf("%s", string(data))
}
