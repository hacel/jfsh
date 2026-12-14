package jellyfin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/sj14/jellyfin-go/api"
)

// ErrUnauthorized reports that Jellyfin rejected the session token with HTTP 401.
var ErrUnauthorized = errors.New("unauthorized")

func wrapRequestError(response *http.Response, err error) error {
	if err != nil && response != nil && response.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("%w: %w", ErrUnauthorized, err)
	}
	return err
}

func itemQueryResult(operation string, res *api.BaseItemDtoQueryResult, response *http.Response, err error) ([]Item, error) {
	if err != nil {
		attrs := []any{"operation", operation, "error_type", fmt.Sprintf("%T", err)}
		if response != nil {
			attrs = append(attrs, "status_code", response.StatusCode)
		}
		slog.Error("item query failed", attrs...)
		return nil, wrapRequestError(response, err)
	}
	slog.Debug("item query completed", "operation", operation, "item_count", len(res.Items))
	return res.Items, nil
}

func (c *Client) GetResume(userID string) ([]Item, error) {
	res, response, err := c.LibraryAPI.GetResumeItems(context.Background()).
		UserId(userID).
		IncludeItemTypes([]api.BaseItemKind{api.BASEITEMKIND_MOVIE, api.BASEITEMKIND_EPISODE, api.BASEITEMKIND_VIDEO}).
		Fields([]api.ItemFields{api.ITEMFIELDS_MEDIA_STREAMS}).
		Execute()
	return itemQueryResult("resume", res, response, err)
}

func (c *Client) GetNextUp() ([]Item, error) {
	res, response, err := c.ShowAPI.GetNextUp(context.Background()).
		Fields([]api.ItemFields{api.ITEMFIELDS_MEDIA_STREAMS}).
		EnableTotalRecordCount(false).
		EnableResumable(false).
		EnableRewatching(false).
		Execute()
	return itemQueryResult("next_up", res, response, err)
}

func (c *Client) GetRecentlyAdded() ([]Item, error) {
	res, response, err := c.LibraryAPI.GetItems(context.Background()).
		Recursive(true).
		IncludeItemTypes([]api.BaseItemKind{api.BASEITEMKIND_MOVIE, api.BASEITEMKIND_SERIES, api.BASEITEMKIND_VIDEO}).
		Fields([]api.ItemFields{api.ITEMFIELDS_MEDIA_STREAMS}).
		Limit(100).
		SortBy([]api.ItemSortBy{api.ITEMSORTBY_DATE_CREATED}).
		SortOrder([]api.SortOrder{api.SORTORDER_DESCENDING}).
		Execute()
	return itemQueryResult("recently_added", res, response, err)
}

func (c *Client) GetItem(itemID, userID string) (Item, error) {
	item, response, err := c.LibraryAPI.GetItem(context.Background(), itemID).
		UserId(userID).
		Execute()
	if err != nil {
		return Item{}, wrapRequestError(response, err)
	}
	return *item, nil
}

func (c *Client) GetLibraries(userID string) ([]Item, error) {
	res, response, err := c.UserViewAPI.GetUserViews(context.Background()).
		UserId(userID).
		Execute()
	items, err := itemQueryResult("libraries", res, response, err)
	if err != nil {
		return nil, err
	}
	var libraries []Item
	for _, item := range items {
		switch item.GetCollectionType() {
		case "", api.COLLECTIONTYPE_UNKNOWN, api.COLLECTIONTYPE_MOVIES, api.COLLECTIONTYPE_TVSHOWS, api.COLLECTIONTYPE_HOMEVIDEOS, api.COLLECTIONTYPE_MUSICVIDEOS:
			libraries = append(libraries, item)
		}
	}
	return libraries, nil
}

func (c *Client) GetLibraryItems(parent Item, userID string) ([]Item, error) {
	req := c.LibraryAPI.GetItems(context.Background()).
		UserId(userID).
		ParentId(parent.GetId()).
		SortBy([]api.ItemSortBy{api.ITEMSORTBY_SORT_NAME}).
		SortOrder([]api.SortOrder{api.SORTORDER_ASCENDING})
	switch parent.GetCollectionType() {
	case api.COLLECTIONTYPE_MOVIES:
		req = req.Recursive(true).
			IncludeItemTypes([]api.BaseItemKind{api.BASEITEMKIND_MOVIE})
	case api.COLLECTIONTYPE_TVSHOWS:
		req = req.Recursive(true).
			IncludeItemTypes([]api.BaseItemKind{api.BASEITEMKIND_SERIES})
	default:
		req = req.Recursive(false).
			IncludeItemTypes([]api.BaseItemKind{
				api.BASEITEMKIND_MOVIE,
				api.BASEITEMKIND_SERIES,
				api.BASEITEMKIND_VIDEO,
				api.BASEITEMKIND_MUSIC_VIDEO,
				api.BASEITEMKIND_FOLDER,
			}).
			Fields([]api.ItemFields{api.ITEMFIELDS_CHILD_COUNT})
	}
	res, response, err := req.Execute()
	return itemQueryResult("library_items", res, response, err)
}

func (c *Client) GetSeasons(series Item, userID string) ([]Item, error) {
	res, response, err := c.ShowAPI.GetSeasons(context.Background(), series.GetId()).
		UserId(userID).
		Fields([]api.ItemFields{api.ITEMFIELDS_CHILD_COUNT}).
		EnableUserData(true).
		Execute()
	items, err := itemQueryResult("seasons", res, response, err)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].GetSeriesId() == "" {
			items[i].SetSeriesId(series.GetId())
		}
	}
	return items, nil
}

func (c *Client) GetEpisodes(item Item) ([]Item, error) {
	seriesID := item.GetSeriesId()
	if item.GetType() == api.BASEITEMKIND_SERIES {
		seriesID = item.GetId()
	} else if seriesID == "" {
		seriesID = item.GetParentId()
	}
	req := c.ShowAPI.GetEpisodes(context.Background(), seriesID).
		Fields([]api.ItemFields{api.ITEMFIELDS_MEDIA_STREAMS})
	if item.GetType() == api.BASEITEMKIND_SEASON {
		req = req.SeasonId(item.GetId())
	}
	res, response, err := req.Execute()
	return itemQueryResult("episodes", res, response, err)
}

func (c *Client) Search(query string) ([]Item, error) {
	res, response, err := c.LibraryAPI.GetItems(context.Background()).
		SearchTerm(query).
		Recursive(true).
		IncludeItemTypes([]api.BaseItemKind{api.BASEITEMKIND_MOVIE, api.BASEITEMKIND_SERIES, api.BASEITEMKIND_VIDEO}).
		Fields([]api.ItemFields{api.ITEMFIELDS_MEDIA_STREAMS}).
		Limit(100).
		Execute()
	return itemQueryResult("search", res, response, err)
}

func (c *Client) ReportPlaybackStart(item Item, ticks int64, paused bool) error {
	response, err := c.SessionAPI.ReportPlaybackStart(context.Background()).PlaybackStartInfo(api.PlaybackStartInfo{
		ItemId:        item.Id,
		PositionTicks: *api.NewNullableInt64(&ticks),
		IsPaused:      &paused,
	}).Execute()
	return wrapRequestError(response, err)
}

func (c *Client) ReportPlaybackStopped(item Item, ticks int64) error {
	response, err := c.SessionAPI.ReportPlaybackStopped(context.Background()).PlaybackStopInfo(api.PlaybackStopInfo{
		ItemId:        item.Id,
		PositionTicks: *api.NewNullableInt64(&ticks),
	}).Execute()
	return wrapRequestError(response, err)
}

func (c *Client) ReportPlaybackProgress(item Item, ticks int64, paused bool) error {
	response, err := c.SessionAPI.ReportPlaybackProgress(context.Background()).PlaybackProgressInfo(api.PlaybackProgressInfo{
		ItemId:        item.Id,
		PositionTicks: *api.NewNullableInt64(&ticks),
		IsPaused:      &paused,
	}).Execute()
	return wrapRequestError(response, err)
}

// GetMediaSegments returns a map of start ticks to end ticks of media segments
//
//   - item: the item to get media segments for
//   - types: array of media segment types to include. If empty, returns nil.
func (c *Client) GetMediaSegments(item Item, types []string) (map[int64]int64, error) {
	if len(types) == 0 {
		return nil, nil
	}
	// cast []string to []api.MediaSegmentType
	mediaSegmentTypes := make([]api.MediaSegmentType, len(types))
	for i, t := range types {
		mediaSegmentTypes[i] = api.MediaSegmentType(t)
	}
	res, response, err := c.MediaSegmentAPI.GetItemSegments(context.Background(), item.GetId()).IncludeSegmentTypes(mediaSegmentTypes).Execute()
	if err != nil {
		return nil, wrapRequestError(response, err)
	}
	segments := make(map[int64]int64, len(res.Items))
	for _, segment := range res.Items {
		segments[segment.GetStartTicks()] = segment.GetEndTicks()
	}
	return segments, nil
}

func (c *Client) MarkAsWatched(item Item) error {
	_, response, err := c.UserDataAPI.MarkPlayedItem(context.Background(), item.GetId()).Execute()
	return wrapRequestError(response, err)
}

func (c *Client) MarkAsUnwatched(item Item) error {
	_, response, err := c.UserDataAPI.MarkUnplayedItem(context.Background(), item.GetId()).Execute()
	return wrapRequestError(response, err)
}

func (c *Client) Logout() error {
	_, err := c.SessionAPI.ReportSessionEnded(context.Background()).Execute()
	return err
}
