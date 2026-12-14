package jellyfin

import (
	"fmt"
	"log/slog"
	"path"
	"strings"

	"github.com/sj14/jellyfin-go/api"
)

// Helpers to try to contain BaseItemDto implementation from leaking out of the package without casting it to something else
// NOTE: just cast it to something else?

// Item is a type alias just because it looks nicer
type Item = api.BaseItemDto

func getItemRuntime(ticks int64) string {
	minutes := ticks / 600_000_000
	if minutes < 60 {
		return fmt.Sprintf("%dm", minutes)
	}
	hours := minutes / 60
	minutes -= hours * 60
	return fmt.Sprintf("%dh%dm", hours, minutes)
}

func GetResumePosition(item Item) (ticks int64) {
	if data, ok := item.GetUserDataOk(); ok {
		ticks = data.GetPlaybackPositionTicks()
	}
	return
}

func GetStreamingURL(host string, item Item) (string, error) {
	host, err := NormalizeHost(host)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/videos/%s/stream?static=true", host, *item.Id), nil
}

func GetMediaTitle(item Item) string {
	title := item.GetPath()
	switch item.GetType() {
	case api.BASEITEMKIND_MOVIE:
		title = fmt.Sprintf("%s (%d)", item.GetName(), item.GetProductionYear())
	case api.BASEITEMKIND_EPISODE:
		title = fmt.Sprintf("%s - S%d:E%d - %s (%d)", item.GetSeriesName(), item.GetParentIndexNumber(), item.GetIndexNumber(), item.GetName(), item.GetProductionYear())
	}
	if title == "" {
		title = item.GetName()
	}
	return title
}

func GetItemTitle(item Item) string {
	str := &strings.Builder{}
	switch item.GetType() {
	case api.BASEITEMKIND_MOVIE:
		fmt.Fprintf(str, "%s (%d)", item.GetName(), item.GetProductionYear())
		if data, ok := item.GetUserDataOk(); ok && data.GetPlayedPercentage() > 0 {
			fmt.Fprintf(str, " [%.f%%]", data.GetPlayedPercentage())
		}
	case api.BASEITEMKIND_EPISODE:
		fmt.Fprintf(str, "%s S%.2dE%.2d (%d)", item.GetSeriesName(), item.GetParentIndexNumber(), item.GetIndexNumber(), item.GetProductionYear())
		if data, ok := item.GetUserDataOk(); ok && data.GetPlayedPercentage() > 0 {
			fmt.Fprintf(str, " [%.f%%]", data.GetPlayedPercentage())
		}
	case api.BASEITEMKIND_SERIES:
		fmt.Fprintf(str, "%s (%d)", item.GetName(), item.GetProductionYear())
		if data, ok := item.GetUserDataOk(); ok {
			fmt.Fprintf(str, " [%d]", data.GetUnplayedItemCount())
		}
	case api.BASEITEMKIND_SEASON:
		str.WriteString(item.GetName())
		if data, ok := item.GetUserDataOk(); ok && data.GetUnplayedItemCount() > 0 {
			fmt.Fprintf(str, " [%d]", data.GetUnplayedItemCount())
		}
	case api.BASEITEMKIND_COLLECTION_FOLDER, api.BASEITEMKIND_USER_VIEW, api.BASEITEMKIND_FOLDER:
		str.WriteString(item.GetName())
	case api.BASEITEMKIND_VIDEO, api.BASEITEMKIND_MUSIC_VIDEO:
		if year := item.GetProductionYear(); year > 0 {
			fmt.Fprintf(str, "%s (%d)", item.GetName(), year)
		} else {
			str.WriteString(item.GetName())
		}
		if data, ok := item.GetUserDataOk(); ok && data.GetPlayedPercentage() > 0 {
			fmt.Fprintf(str, " [%.f%%]", data.GetPlayedPercentage())
		}
	}
	return str.String()
}

func GetEpisodeTitle(item Item) string {
	str := &strings.Builder{}
	_, hasSeason := item.GetParentIndexNumberOk()
	_, hasEpisode := item.GetIndexNumberOk()
	if hasSeason || hasEpisode {
		fmt.Fprintf(str, "S%.2dE%.2d", item.GetParentIndexNumber(), item.GetIndexNumber())
		if name := item.GetName(); name != "" {
			fmt.Fprintf(str, " - %s", name)
		}
	} else {
		str.WriteString(item.GetName())
	}
	if data, ok := item.GetUserDataOk(); ok && data.GetPlayedPercentage() > 0 {
		fmt.Fprintf(str, " [%.f%%]", data.GetPlayedPercentage())
	}
	return str.String()
}

func GetItemDescription(item Item) string {
	str := &strings.Builder{}
	switch item.GetType() {
	case api.BASEITEMKIND_MOVIE:
		fmt.Fprintf(str, "Movie  | Rating: %.1f | Runtime: %s", item.GetCommunityRating(), getItemRuntime(item.GetRunTimeTicks()))
	case api.BASEITEMKIND_SERIES:
		fmt.Fprintf(str, "Series | Rating: %.1f", item.GetCommunityRating())
	case api.BASEITEMKIND_SEASON:
		var parts []string
		if count := item.GetChildCount(); count == 1 {
			parts = append(parts, "1 episode")
		} else if count > 1 {
			parts = append(parts, fmt.Sprintf("%d episodes", count))
		}
		if year := item.GetProductionYear(); year > 0 {
			parts = append(parts, fmt.Sprintf("%d", year))
		}
		if len(parts) == 0 {
			return "Season"
		}
		return strings.Join(parts, " | ")
	case api.BASEITEMKIND_EPISODE:
		fmt.Fprintf(str, "%s", item.GetName())
	case api.BASEITEMKIND_COLLECTION_FOLDER, api.BASEITEMKIND_USER_VIEW:
		switch item.GetCollectionType() {
		case api.COLLECTIONTYPE_MOVIES:
			return "Movies"
		case api.COLLECTIONTYPE_TVSHOWS:
			return "TV Shows"
		case api.COLLECTIONTYPE_HOMEVIDEOS:
			return "Home Videos"
		case api.COLLECTIONTYPE_MUSICVIDEOS:
			return "Music Videos"
		default:
			return "Mixed"
		}
	case api.BASEITEMKIND_FOLDER:
		if count := item.GetChildCount(); count == 1 {
			return "Folder | 1 item"
		} else if count > 1 {
			return fmt.Sprintf("Folder | %d items", count)
		}
		return "Folder"
	case api.BASEITEMKIND_VIDEO:
		fmt.Fprintf(str, "Video  | Rating: %.1f | Runtime: %s", item.GetCommunityRating(), getItemRuntime(item.GetRunTimeTicks()))
	case api.BASEITEMKIND_MUSIC_VIDEO:
		parts := []string{"Music Video"}
		if rating := item.GetCommunityRating(); rating > 0 {
			parts = append(parts, fmt.Sprintf("Rating: %.1f", rating))
		}
		if ticks := item.GetRunTimeTicks(); ticks > 0 {
			parts = append(parts, fmt.Sprintf("Runtime: %s", getItemRuntime(ticks)))
		}
		return strings.Join(parts, " | ")
	}
	return str.String()
}

func GetEpisodeDescription(item Item) string {
	var parts []string
	if rating := item.GetCommunityRating(); rating > 0 {
		parts = append(parts, fmt.Sprintf("Rating: %.1f", rating))
	}
	if ticks := item.GetRunTimeTicks(); ticks > 0 {
		parts = append(parts, fmt.Sprintf("Runtime: %s", getItemRuntime(ticks)))
	}
	return strings.Join(parts, " | ")
}

func IsMovie(item Item) bool {
	return item.GetType() == api.BASEITEMKIND_MOVIE
}

func IsSeries(item Item) bool {
	return item.GetType() == api.BASEITEMKIND_SERIES
}

func IsSeason(item Item) bool {
	return item.GetType() == api.BASEITEMKIND_SEASON
}

func IsContainer(item Item) bool {
	switch item.GetType() {
	case api.BASEITEMKIND_COLLECTION_FOLDER, api.BASEITEMKIND_USER_VIEW, api.BASEITEMKIND_FOLDER, api.BASEITEMKIND_SERIES, api.BASEITEMKIND_SEASON:
		return true
	}
	return false
}

func IsEpisode(item Item) bool {
	return item.GetType() == api.BASEITEMKIND_EPISODE
}

func IsVideo(item Item) bool {
	return item.GetType() == api.BASEITEMKIND_VIDEO
}

func Watched(item Item) bool {
	if data, ok := item.GetUserDataOk(); ok {
		return data.GetPlayed()
	}
	return false
}

type ExternalSubtitleStream struct {
	Language          string
	Title             string
	DisplayTitle      string
	URL               string
	IsDefault         bool
	IsForced          bool
	IsHearingImpaired bool
}

func GetExternalSubtitleStreams(host string, item Item) []ExternalSubtitleStream {
	host = strings.TrimRight(host, "/")
	var subtitles []ExternalSubtitleStream
	for _, stream := range item.GetMediaStreams() {
		if stream.GetType() != api.MEDIASTREAMTYPE_SUBTITLE || !stream.GetIsExternal() {
			continue
		}

		var subURL string
		if stream.GetIsExternalUrl() && stream.GetDeliveryUrl() != "" {
			subURL = stream.GetDeliveryUrl()
		} else {
			codec := strings.ToLower(stream.GetCodec())
			if codec == "" {
				if ext := path.Ext(strings.ReplaceAll(stream.GetPath(), "\\", "/")); ext != "" {
					codec = strings.ToLower(ext[1:])
				}
			}

			var format string
			switch {
			case codec == "srt" || codec == "subrip":
				format = "srt"
			case codec == "ass" || codec == "ssa":
				format = codec
			case codec == "vtt" || codec == "webvtt":
				format = "vtt"
			case strings.Contains(codec, "pgs") || codec == "sup":
				// Jellyfin 10.11/12.x passes through raw PGS on "pgssub" (and 12.2+ serves it with range support).
				format = "pgssub"
			case (strings.Contains(codec, "dvdsub") || strings.Contains(codec, "vobsub")) &&
				strings.HasSuffix(strings.ToLower(stream.GetPath()), ".mks"):
				format = "mks"
			case stream.GetIsTextSubtitleStream():
				format = "srt"
			default:
				slog.Debug("skipping unsupported external subtitle format", "item", item.GetName(), "index", stream.GetIndex(), "codec", codec)
				continue
			}

			subURL = fmt.Sprintf("%s/Videos/%s/%s/Subtitles/%d/Stream.%s", host, item.GetId(), item.GetId(), stream.GetIndex(), format)
		}

		displayTitle := stream.GetDisplayTitle()
		if displayTitle == "" {
			displayTitle = fmt.Sprintf("External %d", stream.GetIndex())
		}

		subtitles = append(subtitles, ExternalSubtitleStream{
			Language:          stream.GetLanguage(),
			Title:             stream.GetTitle(),
			DisplayTitle:      displayTitle,
			URL:               subURL,
			IsDefault:         stream.GetIsDefault(),
			IsForced:          stream.GetIsForced(),
			IsHearingImpaired: stream.GetIsHearingImpaired(),
		})
	}
	return subtitles
}
