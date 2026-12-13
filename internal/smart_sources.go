package internal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const smartFailureCooldown = 30 * time.Minute

// ProviderStat tracks rolling resolution speed and recent health for one streaming source.
type ProviderStat struct {
	Name          string    `json:"name"`
	Successes     int       `json:"successes"`
	Failures      int       `json:"failures"`
	ConsecFails   int       `json:"consec_fails"`
	AvgLatencyMs  int64     `json:"avg_latency_ms"`
	LastSuccessAt time.Time `json:"last_success_at,omitempty"`
	LastFailureAt time.Time `json:"last_failure_at,omitempty"`
}

// SuccessRatePct returns integer percentage of successful resolutions (0..100).
func (s ProviderStat) SuccessRatePct() int {
	total := s.Successes + s.Failures
	if total <= 0 {
		return 100
	}
	return (s.Successes*100 + total/2) / total
}

type smartSourcesFile struct {
	Stats map[string]ProviderStat `json:"stats"`
}

var (
	smartSourcesMu          sync.RWMutex
	smartSourcesPath        string
	smartSourcesInitialized bool
	smartSourcesStats       = make(map[string]ProviderStat)
	smartSourcesNow         = time.Now
)

// InitSmartSources initializes persistent Smart Sources latency/health tracking under storagePath.
// Pass an empty string for pure in-memory tracking (e.g., isolated tests).
func InitSmartSources(storagePath string) {
	smartSourcesMu.Lock()
	defer smartSourcesMu.Unlock()

	smartSourcesStats = make(map[string]ProviderStat)
	smartSourcesInitialized = true
	storagePath = strings.TrimSpace(os.ExpandEnv(storagePath))
	if storagePath == "" {
		smartSourcesPath = ""
		return
	}
	smartSourcesPath = filepath.Join(storagePath, "provider_stats.json")
	data, err := os.ReadFile(smartSourcesPath)
	if err != nil {
		return
	}
	var parsed smartSourcesFile
	if err := json.Unmarshal(data, &parsed); err == nil && parsed.Stats != nil {
		for k, v := range parsed.Stats {
			canon := normalizeProviderName(k)
			if canon == "" {
				canon = strings.ToLower(strings.TrimSpace(k))
			}
			if canon == "" {
				continue
			}
			v.Name = canon
			smartSourcesStats[canon] = v
		}
	}
}

func disableSmartSourcesForTest() {
	smartSourcesMu.Lock()
	smartSourcesStats = make(map[string]ProviderStat)
	smartSourcesPath = ""
	smartSourcesInitialized = false
	smartSourcesMu.Unlock()
}

func saveSmartSourcesLocked() error {
	if smartSourcesPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(smartSourcesPath), 0o755); err != nil {
		return err
	}
	payload := smartSourcesFile{Stats: smartSourcesStats}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	tmp := smartSourcesPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, smartSourcesPath)
}

// RecordProviderOutcome updates rolling EMA latency and failure counters for provider name.
func RecordProviderOutcome(name string, latency time.Duration, ok bool) {
	smartSourcesMu.Lock()
	defer smartSourcesMu.Unlock()

	if !smartSourcesInitialized {
		return
	}
	canon := normalizeProviderName(name)
	if canon == "" {
		canon = strings.ToLower(strings.TrimSpace(name))
	}
	if canon == "" {
		return
	}

	ms := latency.Milliseconds()
	if ms < 1 {
		ms = 1
	}

	st := smartSourcesStats[canon]
	st.Name = canon
	now := smartSourcesNow()
	if ok {
		st.Successes++
		st.ConsecFails = 0
		st.LastSuccessAt = now
		if st.AvgLatencyMs <= 0 {
			st.AvgLatencyMs = ms
		} else {
			// EMA smoothing (70% prior, 30% latest) keeps ordering responsive without wild swings.
			st.AvgLatencyMs = (st.AvgLatencyMs*7 + ms*3) / 10
			if st.AvgLatencyMs < 1 {
				st.AvgLatencyMs = 1
			}
		}
	} else {
		st.Failures++
		st.ConsecFails++
		st.LastFailureAt = now
	}
	smartSourcesStats[canon] = st
	_ = saveSmartSourcesLocked()
}

func isSmartProviderCoolingDown(st ProviderStat, now time.Time) bool {
	return st.ConsecFails > 0 && !st.LastFailureAt.IsZero() && now.Sub(st.LastFailureAt) < smartFailureCooldown
}

// RankProvidersSmart orders names so healthy measured providers run fastest-first,
// unmeasured providers preserve original order, and recently failing providers move to the back.
func RankProvidersSmart(names []string) []string {
	if len(names) <= 1 {
		return append([]string(nil), names...)
	}

	smartSourcesMu.RLock()
	stats := make(map[string]ProviderStat, len(smartSourcesStats))
	for k, v := range smartSourcesStats {
		stats[k] = v
	}
	now := smartSourcesNow()
	smartSourcesMu.RUnlock()

	if len(stats) == 0 {
		return append([]string(nil), names...)
	}

	type rankedEntry struct {
		name  string
		orig  int
		tier  int   // 0 = healthy measured, 1 = unmeasured / cooled-off, 2 = recently failing
		latMs int64 // lower is faster within tier 0; ConsecFails within tier 2
	}

	entries := make([]rankedEntry, len(names))
	for i, n := range names {
		canon := normalizeProviderName(n)
		if canon == "" {
			canon = strings.ToLower(strings.TrimSpace(n))
		}
		re := rankedEntry{name: n, orig: i, tier: 1}
		if st, ok := stats[canon]; ok {
			switch {
			case isSmartProviderCoolingDown(st, now):
				re.tier = 2
				re.latMs = int64(st.ConsecFails)*100000 + st.AvgLatencyMs
			case st.Successes > 0 && st.ConsecFails == 0:
				re.tier = 0
				re.latMs = st.AvgLatencyMs
			}
		}
		entries[i] = re
	}

	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].tier != entries[j].tier {
			return entries[i].tier < entries[j].tier
		}
		if entries[i].tier != 1 && entries[i].latMs != entries[j].latMs {
			return entries[i].latMs < entries[j].latMs
		}
		return entries[i].orig < entries[j].orig
	})

	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.name
	}
	return out
}

// GetProviderStatsSnapshot returns a copy of current Smart Sources statistics keyed by provider name.
func GetProviderStatsSnapshot() map[string]ProviderStat {
	smartSourcesMu.RLock()
	defer smartSourcesMu.RUnlock()
	out := make(map[string]ProviderStat, len(smartSourcesStats))
	for k, v := range smartSourcesStats {
		out[k] = v
	}
	return out
}

// ResetSmartSourceStats clears all recorded provider latency & failure telemetry.
func ResetSmartSourceStats() error {
	smartSourcesMu.Lock()
	defer smartSourcesMu.Unlock()
	smartSourcesStats = make(map[string]ProviderStat)
	if smartSourcesPath != "" {
		_ = os.Remove(smartSourcesPath)
	}
	return nil
}
