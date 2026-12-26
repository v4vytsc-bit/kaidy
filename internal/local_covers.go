package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type localCoverMeta struct {
	CoverImage   string `json:"coverImage,omitempty"`
	TitleEnglish string `json:"titleEnglish,omitempty"`
	TitleRomaji  string `json:"titleRomaji,omitempty"`
	Episodes     int    `json:"episodes,omitempty"`
	MalID        int    `json:"malId,omitempty"`
}

const localCoversCacheFileName = "local_covers_cache.json"

var localCoversFetcher = fetchAniListCoversBatch

func localCoversCachePath(storagePath string) string {
	return filepath.Join(os.ExpandEnv(storagePath), localCoversCacheFileName)
}

func loadLocalCoversCache(storagePath string) map[int]localCoverMeta {
	cache := make(map[int]localCoverMeta)
	data, err := os.ReadFile(localCoversCachePath(storagePath))
	if err != nil || len(data) == 0 {
		return cache
	}
	if err := json.Unmarshal(data, &cache); err != nil {
		return make(map[int]localCoverMeta)
	}
	return cache
}

func saveLocalCoversCache(storagePath string, cache map[int]localCoverMeta) {
	if IsPrivateSession() || len(cache) == 0 {
		return
	}
	path := localCoversCachePath(storagePath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	payload, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(path), localCoversCacheFileName+".*.tmp")
	if err != nil {
		return
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(payload); err != nil {
		tmpFile.Close()
		_ = os.Remove(tmpPath)
		return
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return
	}
	_ = os.Rename(tmpPath, path)
}

func applyLocalCoverMetaToEntries(entries []Entry, cache map[int]localCoverMeta) []int {
	var missing []int
	seen := make(map[int]struct{})
	for i := range entries {
		id := entries[i].Media.ID
		if id <= 0 {
			continue
		}
		if meta, ok := cache[id]; ok {
			if entries[i].CoverImage == "" && meta.CoverImage != "" {
				entries[i].CoverImage = meta.CoverImage
			}
			if entries[i].Media.Episodes == 0 && meta.Episodes > 0 {
				entries[i].Media.Episodes = meta.Episodes
			}
			if entries[i].Media.MalID == 0 && meta.MalID > 0 {
				entries[i].Media.MalID = meta.MalID
			}
			if entries[i].Media.Title.English == "" && meta.TitleEnglish != "" {
				entries[i].Media.Title.English = meta.TitleEnglish
			}
			if entries[i].Media.Title.Romaji == "" && meta.TitleRomaji != "" {
				entries[i].Media.Title.Romaji = meta.TitleRomaji
			}
		}
		if entries[i].CoverImage == "" {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				missing = append(missing, id)
			}
		}
	}
	return missing
}

func hydrateLocalAnimeListCovers(storagePath string, list *AnimeList, fetchMissing bool, timeout time.Duration) {
	if list == nil {
		return
	}
	cache := loadLocalCoversCache(storagePath)
	missing := applyLocalCoverMetaToEntries(list.Watching, cache)
	if !fetchMissing || len(missing) == 0 {
		return
	}

	fetched, err := localCoversFetcher(missing, timeout)
	if err != nil {
		Log(fmt.Sprintf("Local cover batch lookup failed: %v", err))
		return
	}
	if len(fetched) == 0 {
		return
	}

	for id, meta := range fetched {
		if meta.CoverImage != "" {
			cache[id] = meta
		}
	}
	saveLocalCoversCache(storagePath, cache)
	_ = applyLocalCoverMetaToEntries(list.Watching, cache)
}

func fetchAniListCoversBatch(ids []int, timeout time.Duration) (map[int]localCoverMeta, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if timeout <= 0 {
		timeout = 4 * time.Second
	}

	results := make(map[int]localCoverMeta, len(ids))
	const batchSize = 50
	const query = `
query ($ids: [Int]) {
	Page(page: 1, perPage: 50) {
		media(id_in: $ids, type: ANIME) {
			id
			idMal
			episodes
			title {
				romaji
				english
			}
			coverImage {
				large
			}
		}
	}
}`

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		bodyBytes, err := json.Marshal(map[string]interface{}{
			"query": query,
			"variables": map[string]interface{}{
				"ids": ids[start:end],
			},
		})
		if err != nil {
			return results, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://graphql.anilist.co", bytes.NewReader(bodyBytes))
		if err != nil {
			return results, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")

		resp, err := sharedHTTPClient.Do(req)
		if err != nil {
			return results, err
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if readErr != nil {
			return results, readErr
		}
		if resp.StatusCode != http.StatusOK {
			return results, fmt.Errorf("AniList cover batch HTTP %d", resp.StatusCode)
		}

		var parsed struct {
			Data struct {
				Page struct {
					Media []struct {
						ID       int `json:"id"`
						IDMal    int `json:"idMal"`
						Episodes int `json:"episodes"`
						Title    struct {
							Romaji  string `json:"romaji"`
							English string `json:"english"`
						} `json:"title"`
						CoverImage struct {
							Large string `json:"large"`
						} `json:"coverImage"`
					} `json:"media"`
				} `json:"Page"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return results, err
		}
		for _, m := range parsed.Data.Page.Media {
			if m.ID <= 0 {
				continue
			}
			results[m.ID] = localCoverMeta{
				CoverImage:   strings.TrimSpace(m.CoverImage.Large),
				TitleEnglish: strings.TrimSpace(m.Title.English),
				TitleRomaji:  strings.TrimSpace(m.Title.Romaji),
				Episodes:     m.Episodes,
				MalID:        m.IDMal,
			}
		}
	}

	return results, nil
}
