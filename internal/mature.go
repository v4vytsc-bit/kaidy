package internal

import "strings"

// IsMatureContent reports whether metadata indicates adult / 18+ / explicit material.
func IsMatureContent(isAdult bool, rating string, genres []string) bool {
	if isAdult {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(rating)) {
	case "18+", "rx", "r+", "hentai", "erotica", "pornographic", "adult", "mature", "nsfw", "explicit":
		return true
	}
	for _, g := range genres {
		switch strings.ToLower(strings.TrimSpace(g)) {
		case "hentai", "erotica", "adult", "smut", "pornographic", "nsfw", "mature":
			return true
		}
	}
	return false
}

// IsMatureMedia reports whether a tracked Media entry is flagged as adult/mature.
func IsMatureMedia(m Media) bool {
	return IsMatureContent(m.IsAdult, "", m.Genres)
}

// IsMatureAnime reports whether an Anime indicates 18+ / adult / mature content.
func IsMatureAnime(a Anime) bool {
	return IsMatureContent(a.IsAdult, a.AgeRating, a.Genres)
}

// FilterAnimeEntries removes adult/mature entries when hideMature is true.
func FilterAnimeEntries(entries []Entry, hideMature bool) []Entry {
	if !hideMature {
		return entries
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if IsMatureMedia(e.Media) {
			continue
		}
		out = append(out, e)
	}
	return out
}
