package internal

import "strings"

// LinkPriorities defines the order of priority for link domains
var LinkPriorities = []string{
	"video.wixstatic.com",
	"sharepoint.com",
	"wixmp.com",
	"dropbox.com",
	"wetransfer.com",
	"gogoanime.com",
	// Add more domains in order of priority
}

// PrioritizeLink takes an array of links and returns a single link based on priority
// and the configured StreamQuality (defaults to 1080p).
func PrioritizeLink(links []string) string {
	quality := DefaultStreamQuality
	if cfg := GetGlobalConfig(); cfg != nil && strings.TrimSpace(cfg.StreamQuality) != "" {
		quality = cfg.StreamQuality
	}
	return PrioritizeLinkForQuality(links, quality)
}

// PrioritizeLinkForQuality picks the best link matching the requested stream quality.
func PrioritizeLinkForQuality(links []string, quality string) string {
	if len(links) == 0 {
		return ""
	}

	bestLink := links[0]
	bestScore := linkSelectionScoreForQuality(bestLink, quality)
	for _, link := range links[1:] {
		score := linkSelectionScoreForQuality(link, quality)
		if score > bestScore {
			bestScore = score
			bestLink = link
		}
	}
	return bestLink
}

func linkSelectionScore(link string) int {
	return linkSelectionScoreForQuality(link, DefaultStreamQuality)
}

func linkSelectionScoreForQuality(link, quality string) int {
	score := 0
	for i, domain := range LinkPriorities {
		if strings.Contains(link, domain) {
			score += (len(LinkPriorities) - i) * 1000
			break
		}
	}
	score += linkQualityScore(link, quality)
	return score
}

func linkQualityScore(link, quality string) int {
	h := linkDetectedHeight(link)
	if h == 0 {
		return 0
	}
	target := TargetQualityHeight(quality)
	switch target {
	case 0: // best
		return h
	case -1: // worst
		return 2000 - h
	default:
		if h == target {
			return 5000
		}
		if h < target {
			return 2000 - (target - h)
		}
		return 1000 - (h - target)
	}
}

func linkDetectedHeight(link string) int {
	for _, q := range []struct {
		token  string
		height int
	}{
		{"1080p", 1080},
		{"720p", 720},
		{"480p", 480},
		{"360p", 360},
		{"240p", 240},
	} {
		if strings.Contains(link, q.token) {
			return q.height
		}
	}
	return 0
}
