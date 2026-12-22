package buildinfo

import (
	"fmt"
	"strconv"
	"strings"
)

// Injected at build time via -ldflags "-X github.com/qingzhou/qingzhou-tunnel/internal/buildinfo.<Var>=...".
var (
	Version   = "0.1.0"
	Commit    = "dev"
	BuildTime = ""
)

// Info summarizes build metadata exposed by server and agent.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"build_time,omitempty"`
}

func Current() Info {
	return Info{
		Version:   Normalize(Version),
		Commit:    Commit,
		BuildTime: BuildTime,
	}
}

func Full() string {
	v := Normalize(Version)
	parts := []string{"v" + v}
	if Commit != "" && Commit != "dev" {
		parts = append(parts, "commit "+Commit)
	}
	if BuildTime != "" {
		parts = append(parts, "built "+BuildTime)
	}
	return strings.Join(parts, " ")
}

// Normalize strips a leading 'v' or 'V' and whitespace.
func Normalize(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if v == "" {
		return "0.0.0"
	}
	return v
}

// parseCore parses the numeric X.Y.Z portion of a semver-like string.
// Returns (nums, ok). Pre-release / build suffixes after '-' or '+' are ignored for core order.
func parseCore(v string) ([3]int, bool) {
	var out [3]int
	v = Normalize(v)
	if v == "dev" || v == "test" {
		return out, false
	}
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	segs := strings.Split(v, ".")
	if len(segs) == 0 || len(segs) > 4 {
		return out, false
	}
	for i := 0; i < len(segs) && i < 3; i++ {
		n, err := strconv.Atoi(segs[i])
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Compare returns -1 if a < b, 0 if a == b, and 1 if a > b.
func Compare(a, b string) int {
	pa, okA := parseCore(a)
	pb, okB := parseCore(b)
	if !okA && !okB {
		return strings.Compare(Normalize(a), Normalize(b))
	}
	if !okA {
		return -1
	}
	if !okB {
		return 1
	}
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

// IsOutdated reports whether current is strictly older than latest.
// Empty or unknown current versions are treated as outdated when latest is a valid version.
func IsOutdated(current, latest string) bool {
	if _, ok := parseCore(latest); !ok {
		return false
	}
	if strings.TrimSpace(current) == "" {
		return true
	}
	if _, ok := parseCore(current); !ok {
		return true
	}
	return Compare(current, latest) < 0
}

func FormatBanner(name string) string {
	return fmt.Sprintf("%s %s", name, Full())
}
