package manga

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// AniListURL can be overridden in unit tests.
var AniListURL = "https://graphql.anilist.co"

type alMangaListResponse struct {
	Data struct {
		MediaListCollection struct {
			Lists []struct {
				Status  string `json:"status"`
				Entries []struct {
					Status   string  `json:"status"`
					Progress int     `json:"progress"`
					Score    float64 `json:"score"`
					Media    struct {
						ID           int      `json:"id"`
						Chapters     int      `json:"chapters"`
						Status       string   `json:"status"`
						AverageScore int      `json:"averageScore"`
						IsAdult      bool     `json:"isAdult"`
						Genres       []string `json:"genres"`
						Description  string   `json:"description"`
						StartDate    struct {
							Year int `json:"year"`
						} `json:"startDate"`
						Title struct {
							Romaji  string `json:"romaji"`
							English string `json:"english"`
							Native  string `json:"native"`
						} `json:"title"`
						CoverImage struct {
							Large      string `json:"large"`
							ExtraLarge string `json:"extraLarge"`
						} `json:"coverImage"`
					} `json:"media"`
				} `json:"entries"`
			} `json:"lists"`
		} `json:"MediaListCollection"`
	} `json:"data"`
}

// FetchAniListMangaList loads the signed-in user's AniList manga list.
func FetchAniListMangaList(ctx context.Context, client *http.Client, token string, userID int) ([]Manga, error) {
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("AniList login required to load tracked manga")
	}
	if client == nil {
		client = http.DefaultClient
	}
	if userID <= 0 {
		id, idErr := fetchViewerID(ctx, client, token)
		if idErr != nil || id <= 0 {
			return nil, fmt.Errorf("AniList login required to load tracked manga")
		}
		userID = id
	}

	gql := `query ($userId: Int) {
		MediaListCollection(userId: $userId, type: MANGA) {
			lists {
				status
				entries {
					status
					progress
					score(format: POINT_10_DECIMAL)
					media {
						id
						chapters
						status
						averageScore
						isAdult
						genres
						description(asHtml: false)
						startDate { year }
						title { romaji english native }
						coverImage { extraLarge large }
					}
				}
			}
		}
	}`
	payload, err := json.Marshal(map[string]any{
		"query":     gql,
		"variables": map[string]any{"userId": userID},
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, AniListURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("AniList manga list HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var parsed alMangaListResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	var out []Manga
	seen := make(map[int]bool)
	for _, list := range parsed.Data.MediaListCollection.Lists {
		for _, e := range list.Entries {
			m := e.Media
			if m.ID <= 0 || seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			title := strings.TrimSpace(m.Title.English)
			if title == "" {
				title = strings.TrimSpace(m.Title.Romaji)
			}
			if title == "" {
				title = strings.TrimSpace(m.Title.Native)
			}
			coverURL := m.CoverImage.ExtraLarge
			if coverURL == "" {
				coverURL = m.CoverImage.Large
			}
			rating := "PG-13"
			if m.IsAdult {
				rating = "18+"
			}
			listStatus := strings.ToUpper(strings.TrimSpace(e.Status))
			if listStatus == "" {
				listStatus = strings.ToUpper(strings.TrimSpace(list.Status))
			}
			out = append(out, Manga{
				ID:            fmt.Sprintf("al-manga:%d", m.ID),
				AnilistID:     m.ID,
				Title:         title,
				AltTitle:      strings.TrimSpace(m.Title.Romaji),
				Description:   strings.TrimSpace(m.Description),
				Status:        strings.ToUpper(strings.TrimSpace(m.Status)),
				ContentRating: rating,
				Genres:        m.Genres,
				CoverURL:      coverURL,
				TotalChapters: m.Chapters,
				Progress:      e.Progress,
				Score:         e.Score,
				ListStatus:    listStatus,
				Year:          m.StartDate.Year,
				Source:        "AniList",
			})
		}
	}
	return out, nil
}

func fetchViewerID(ctx context.Context, client *http.Client, token string) (int, error) {
	payload, _ := json.Marshal(map[string]any{"query": "query { Viewer { id } }"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, AniListURL, bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, err
	}
	var out struct {
		Data struct {
			Viewer struct {
				ID int `json:"id"`
			} `json:"Viewer"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return 0, err
	}
	return out.Data.Viewer.ID, nil
}

// UpdateAniListMangaProgress updates the user's chapter progress for an AniList manga entry.
func UpdateAniListMangaProgress(ctx context.Context, client *http.Client, token string, mediaID, chapter int) error {
	if strings.TrimSpace(token) == "" || mediaID <= 0 {
		return nil
	}
	if client == nil {
		client = http.DefaultClient
	}
	if chapter < 0 {
		chapter = 0
	}

	gql := `mutation ($mediaId: Int, $progress: Int, $status: MediaListStatus) {
		SaveMediaListEntry(mediaId: $mediaId, progress: $progress, status: $status) {
			id
			progress
			status
		}
	}`
	payload, err := json.Marshal(map[string]any{
		"query": gql,
		"variables": map[string]any{
			"mediaId":  mediaID,
			"progress": chapter,
			"status":   "CURRENT",
		},
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, AniListURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("AniList manga update HTTP %d", resp.StatusCode)
	}
	return nil
}
