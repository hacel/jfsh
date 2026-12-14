package jellyfin

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/sj14/jellyfin-go/api"
)

func TestItemQueriesIncludeVideos(t *testing.T) {
	t.Parallel()

	queries := make(chan url.Values, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries <- r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Items":[{"Id":"video-id","Name":"Video","Type":"Video"}],"TotalRecordCount":1,"StartIndex":0}`))
	}))
	defer server.Close()

	client, err := newClient(server.URL, "MediaBrowser Token=\"token\"")
	if err != nil {
		t.Fatalf("newClient returned error: %v", err)
	}

	tests := []struct {
		name  string
		fetch func() ([]Item, error)
	}{
		{
			name:  "recently added",
			fetch: client.GetRecentlyAdded,
		},
		{
			name: "search",
			fetch: func() ([]Item, error) {
				return client.Search("Video")
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			items, err := test.fetch()
			if err != nil {
				t.Fatalf("fetch returned error: %v", err)
			}
			if !slices.Equal((<-queries)["includeItemTypes"], []string{"Movie", "Series", "Video"}) {
				t.Fatalf("includeItemTypes does not include Movie, Series, and Video")
			}
			if len(items) != 1 || items[0].GetType() != api.BASEITEMKIND_VIDEO {
				t.Fatalf("fetch returned items %v, want one Video item", items)
			}
		})
	}
}

func TestItemQueryResultLogging(t *testing.T) {
	originalLogger := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(originalLogger)
	})
	privateErr := errors.New("request to https://secret.example/Items?searchTerm=private-search failed")
	tests := []struct {
		name       string
		res        *api.BaseItemDtoQueryResult
		response   *http.Response
		err        error
		wantItems  int
		want       map[string]any
		withoutKey []string
	}{
		{
			name:      "success",
			res:       &api.BaseItemDtoQueryResult{Items: []api.BaseItemDto{{}}},
			wantItems: 1,
			want: map[string]any{
				"level":      "DEBUG",
				"msg":        "item query completed",
				"operation":  "search",
				"item_count": float64(1),
			},
			withoutKey: []string{"error_type", "status_code"},
		},
		{
			name:     "http error",
			response: &http.Response{StatusCode: http.StatusForbidden},
			err:      privateErr,
			want: map[string]any{
				"level":       "ERROR",
				"msg":         "item query failed",
				"operation":   "search",
				"error_type":  "*errors.errorString",
				"status_code": float64(http.StatusForbidden),
			},
			withoutKey: []string{"item_count"},
		},
		{
			name: "transport error",
			err:  privateErr,
			want: map[string]any{
				"level":      "ERROR",
				"msg":        "item query failed",
				"operation":  "search",
				"error_type": "*errors.errorString",
			},
			withoutKey: []string{"item_count", "status_code"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			logOutput := &bytes.Buffer{}
			slog.SetDefault(slog.New(slog.NewJSONHandler(logOutput, &slog.HandlerOptions{Level: slog.LevelDebug})))
			items, err := itemQueryResult("search", test.res, test.response, test.err)
			if err != test.err {
				t.Fatalf("itemQueryResult returned error %v, want %v", err, test.err)
			}
			if len(items) != test.wantItems {
				t.Fatalf("itemQueryResult returned %d items, want %d", len(items), test.wantItems)
			}

			var entry map[string]any
			if err := json.Unmarshal(logOutput.Bytes(), &entry); err != nil {
				t.Fatalf("failed to decode log entry: %v", err)
			}
			for key, want := range test.want {
				if entry[key] != want {
					t.Errorf("log attribute %q = %v, want %v", key, entry[key], want)
				}
			}
			for _, key := range test.withoutKey {
				if _, ok := entry[key]; ok {
					t.Errorf("log unexpectedly contains attribute %q", key)
				}
			}
			for _, content := range []string{"secret.example", "private-search"} {
				if strings.Contains(logOutput.String(), content) {
					t.Errorf("log unexpectedly contains private content %q", content)
				}
			}
		})
	}
}

func TestUnauthorizedErrorWrapping(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	client, err := newClient(server.URL, "MediaBrowser Token=\"expired\"")
	if err != nil {
		t.Fatalf("newClient: %v", err)
	}
	if _, err := client.GetNextUp(); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("GetNextUp err = %v, want ErrUnauthorized", err)
	}
}

func TestGetSeasonsAndSeasonEpisodes(t *testing.T) {
	t.Parallel()

	var seasonQuery, episodeQuery, allEpisodesQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/Shows/series-1/Seasons":
			seasonQuery = r.URL.Query()
			_, _ = w.Write([]byte(`{"Items":[{"Id":"season-1","Name":"Season 1","Type":"Season","IndexNumber":1,"ChildCount":10}]}`))
		case "/Shows/series-1/Episodes":
			if r.URL.Query().Get("seasonId") != "" {
				episodeQuery = r.URL.Query()
			} else {
				allEpisodesQuery = r.URL.Query()
			}
			_, _ = w.Write([]byte(`{"Items":[{"Id":"ep-1","Name":"Pilot","Type":"Episode","SeriesId":"series-1"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := newClient(server.URL, "MediaBrowser Token=\"token\"")
	if err != nil {
		t.Fatalf("newClient: %v", err)
	}

	seriesID := "series-1"
	seriesKind := api.BASEITEMKIND_SERIES
	seasons, err := client.GetSeasons(Item{Id: &seriesID, Type: &seriesKind}, "user-1")
	if err != nil {
		t.Fatalf("GetSeasons: %v", err)
	}
	if len(seasons) != 1 || seasons[0].GetSeriesId() != "series-1" {
		t.Fatalf("unexpected seasons: %+v", seasons)
	}
	if seasonQuery.Get("userId") != "user-1" || seasonQuery.Get("enableUserData") != "true" || !slices.Equal(seasonQuery["fields"], []string{"ChildCount"}) {
		t.Fatalf("unexpected GetSeasons query: %v", seasonQuery)
	}

	episodes, err := client.GetEpisodes(seasons[0])
	if err != nil {
		t.Fatalf("GetEpisodes(season): %v", err)
	}
	if len(episodes) != 1 || episodeQuery.Get("seasonId") != "season-1" {
		t.Fatalf("expected seasonId=season-1 query, got %v (episodes=%d)", episodeQuery, len(episodes))
	}

	if _, err := client.GetEpisodes(episodes[0]); err != nil {
		t.Fatalf("GetEpisodes(episode): %v", err)
	}
	if allEpisodesQuery == nil || allEpisodesQuery.Get("seasonId") != "" {
		t.Fatalf("expected episode playback query without seasonId, got %v", allEpisodesQuery)
	}
}

func TestGetLibrariesLibraryItemsAndItem(t *testing.T) {
	t.Parallel()

	queries := map[string]url.Values{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/UserViews":
			queries["views"] = r.URL.Query()
			_, _ = w.Write([]byte(`{"Items":[
				{"Id":"lib-movies","Name":"Movies","Type":"CollectionFolder","CollectionType":"movies"},
				{"Id":"lib-shows","Name":"TV Shows","Type":"CollectionFolder","CollectionType":"tvshows"},
				{"Id":"lib-home","Name":"Home Videos","Type":"CollectionFolder","CollectionType":"homevideos"},
				{"Id":"lib-mv","Name":"Music Videos","Type":"CollectionFolder","CollectionType":"musicvideos"},
				{"Id":"lib-mixed","Name":"Mixed","Type":"CollectionFolder"},
				{"Id":"lib-boxsets","Name":"Collections","Type":"CollectionFolder","CollectionType":"boxsets"},
				{"Id":"lib-playlists","Name":"Playlists","Type":"CollectionFolder","CollectionType":"playlists"},
				{"Id":"lib-folders","Name":"Folders","Type":"CollectionFolder","CollectionType":"folders"},
				{"Id":"lib-music","Name":"Music","Type":"CollectionFolder","CollectionType":"music"},
				{"Id":"lib-books","Name":"Books","Type":"CollectionFolder","CollectionType":"books"}
			]}`))
		case "/Items":
			queries[r.URL.Query().Get("parentId")] = r.URL.Query()
			_, _ = w.Write([]byte(`{"Items":[{"Id":"child-1","Name":"Child","Type":"Movie"}]}`))
		case "/Items/movie-1":
			queries["item"] = r.URL.Query()
			_, _ = w.Write([]byte(`{"Id":"movie-1","Name":"Primer","Type":"Movie","MediaStreams":[{"Type":"Subtitle","Index":1,"IsExternal":true,"Codec":"srt"}]}`))
		case "/Items/expired":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := newClient(server.URL, "MediaBrowser Token=\"token\"")
	if err != nil {
		t.Fatalf("newClient: %v", err)
	}

	libs, err := client.GetLibraries("user-1")
	if err != nil {
		t.Fatalf("GetLibraries: %v", err)
	}
	if queries["views"].Get("userId") != "user-1" {
		t.Fatalf("expected userId=user-1, got %v", queries["views"])
	}
	var gotIDs []string
	for _, lib := range libs {
		gotIDs = append(gotIDs, lib.GetId())
	}
	if !slices.Equal(gotIDs, []string{"lib-movies", "lib-shows", "lib-home", "lib-mv", "lib-mixed"}) {
		t.Fatalf("filtered libraries = %v", gotIDs)
	}

	if _, err := client.GetLibraryItems(libs[0], "user-1"); err != nil {
		t.Fatalf("GetLibraryItems(movies): %v", err)
	}
	if q := queries["lib-movies"]; q.Get("recursive") != "true" || !slices.Equal(q["includeItemTypes"], []string{"Movie"}) || len(q["fields"]) != 0 || q.Get("sortBy") != "SortName" {
		t.Fatalf("unexpected movies query: %v", q)
	}

	if _, err := client.GetLibraryItems(libs[1], "user-1"); err != nil {
		t.Fatalf("GetLibraryItems(tvshows): %v", err)
	}
	if q := queries["lib-shows"]; q.Get("recursive") != "true" || !slices.Equal(q["includeItemTypes"], []string{"Series"}) || len(q["fields"]) != 0 {
		t.Fatalf("unexpected tvshows query: %v", q)
	}

	if _, err := client.GetLibraryItems(libs[2], "user-1"); err != nil {
		t.Fatalf("GetLibraryItems(homevideos): %v", err)
	}
	if q := queries["lib-home"]; q.Get("recursive") != "false" || !slices.Equal(q["fields"], []string{"ChildCount"}) || !slices.Equal(q["includeItemTypes"], []string{"Movie", "Series", "Video", "MusicVideo", "Folder"}) {
		t.Fatalf("unexpected homevideos query: %v", q)
	}

	fullItem, err := client.GetItem("movie-1", "user-1")
	if err != nil {
		t.Fatalf("GetItem: %v", err)
	}
	if queries["item"].Get("userId") != "user-1" || len(fullItem.GetMediaStreams()) != 1 {
		t.Fatalf("unexpected GetItem result: query=%v streams=%d", queries["item"], len(fullItem.GetMediaStreams()))
	}
	if _, err := client.GetItem("expired", "user-1"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("GetItem(expired) err = %v, want ErrUnauthorized", err)
	}
}
