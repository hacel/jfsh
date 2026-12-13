package jellyfin

import (
	"slices"
	"testing"

	"github.com/sj14/jellyfin-go/api"
)

func boolPtr(v bool) *bool                                   { return &v }
func int32Ptr(v int32) *int32                                { return &v }
func streamTypePtr(v api.MediaStreamType) *api.MediaStreamType { return &v }
func nullableStr(v string) api.NullableString                { return *api.NewNullableString(&v) }

func TestGetExternalSubtitleStreams(t *testing.T) {
	t.Parallel()

	itemID := "127ac3264ae6ff99c33b9bfce1f0b160"
	item := Item{
		Id: &itemID,
		MediaStreams: []api.MediaStream{
			{
				Type:       streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:      int32Ptr(0),
				IsExternal: boolPtr(false),
				Codec:      nullableStr("subrip"),
			},
			{
				Type:       streamTypePtr(api.MEDIASTREAMTYPE_AUDIO),
				Index:      int32Ptr(1),
				IsExternal: boolPtr(true),
				Codec:      nullableStr("aac"),
			},
			{
				Type:              streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:             int32Ptr(2),
				IsExternal:        boolPtr(true),
				Codec:             nullableStr("subrip"),
				Language:          nullableStr("eng"),
				Title:             nullableStr("Full"),
				DisplayTitle:      nullableStr("Full - English - Default - SRT - External"),
				IsDefault:         boolPtr(true),
				IsForced:          boolPtr(false),
				IsHearingImpaired: boolPtr(true),
			},
			{
				Type:         streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:        int32Ptr(3),
				IsExternal:   boolPtr(true),
				Codec:        nullableStr("ASS"),
				Language:     nullableStr("jpn"),
				DisplayTitle: nullableStr("Japanese - Forced - ASS - External"),
				IsForced:     boolPtr(true),
			},
			{
				Type:       streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:      int32Ptr(4),
				IsExternal: boolPtr(true),
				Codec:      nullableStr("ssa"),
				Language:   nullableStr("eng"),
			},
			{
				Type:         streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:        int32Ptr(5),
				IsExternal:   boolPtr(true),
				Codec:        nullableStr("webvtt"),
				Language:     nullableStr("spa"),
				DisplayTitle: nullableStr("Spanish - VTT - External"),
			},
			{
				Type:         streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:        int32Ptr(6),
				IsExternal:   boolPtr(true),
				Codec:        nullableStr("hdmv_pgs_subtitle"),
				Language:     nullableStr("eng"),
				DisplayTitle: nullableStr("English - PGSSUB - External"),
			},
			{
				Type:         streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:        int32Ptr(7),
				IsExternal:   boolPtr(true),
				Path:         nullableStr("/media/movie.en.sup"),
				Language:     nullableStr("eng"),
				DisplayTitle: nullableStr("English - SUP - External"),
			},
			{
				Type:         streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:        int32Ptr(8),
				IsExternal:   boolPtr(true),
				Codec:        nullableStr("dvdsub"),
				Path:         nullableStr(`C:\media\movie.en.mks`),
				Language:     nullableStr("eng"),
				DisplayTitle: nullableStr("English - DVDSUB - External"),
			},
			{
				Type:       streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:      int32Ptr(9),
				IsExternal: boolPtr(true),
				Codec:      nullableStr("dvdsub"),
				Path:       nullableStr("/media/movie.en.idx"),
			},
			{
				Type:                 streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:                int32Ptr(10),
				IsExternal:           boolPtr(true),
				Codec:                nullableStr("dvbsub"),
				IsTextSubtitleStream: boolPtr(false),
			},
			{
				Type:                 streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:                int32Ptr(11),
				IsExternal:           boolPtr(true),
				Codec:                nullableStr("ttml"),
				IsTextSubtitleStream: boolPtr(true),
				Language:             nullableStr("fra"),
				DisplayTitle:         nullableStr("French - TTML - External"),
			},
			{
				Type:          streamTypePtr(api.MEDIASTREAMTYPE_SUBTITLE),
				Index:         int32Ptr(12),
				IsExternal:    boolPtr(true),
				IsExternalUrl: *api.NewNullableBool(boolPtr(true)),
				DeliveryUrl:   nullableStr("https://subs.example/remote.ass"),
				Language:      nullableStr("deu"),
				DisplayTitle:  nullableStr("German - External"),
			},
		},
	}

	got := GetExternalSubtitleStreams("https://example.com/jellyfin/", item)
	want := []ExternalSubtitleStream{
		{
			Language:          "eng",
			Title:             "Full",
			DisplayTitle:      "Full - English - Default - SRT - External",
			URL:               "https://example.com/jellyfin/Videos/127ac3264ae6ff99c33b9bfce1f0b160/127ac3264ae6ff99c33b9bfce1f0b160/Subtitles/2/Stream.srt",
			IsDefault:         true,
			IsForced:          false,
			IsHearingImpaired: true,
		},
		{
			Language:     "jpn",
			Title:        "",
			DisplayTitle: "Japanese - Forced - ASS - External",
			URL:          "https://example.com/jellyfin/Videos/127ac3264ae6ff99c33b9bfce1f0b160/127ac3264ae6ff99c33b9bfce1f0b160/Subtitles/3/Stream.ass",
			IsForced:     true,
		},
		{
			Language:     "eng",
			Title:        "",
			DisplayTitle: "External 4",
			URL:          "https://example.com/jellyfin/Videos/127ac3264ae6ff99c33b9bfce1f0b160/127ac3264ae6ff99c33b9bfce1f0b160/Subtitles/4/Stream.ssa",
		},
		{
			Language:     "spa",
			Title:        "",
			DisplayTitle: "Spanish - VTT - External",
			URL:          "https://example.com/jellyfin/Videos/127ac3264ae6ff99c33b9bfce1f0b160/127ac3264ae6ff99c33b9bfce1f0b160/Subtitles/5/Stream.vtt",
		},
		{
			Language:     "eng",
			Title:        "",
			DisplayTitle: "English - PGSSUB - External",
			URL:          "https://example.com/jellyfin/Videos/127ac3264ae6ff99c33b9bfce1f0b160/127ac3264ae6ff99c33b9bfce1f0b160/Subtitles/6/Stream.pgssub",
		},
		{
			Language:     "eng",
			Title:        "",
			DisplayTitle: "English - SUP - External",
			URL:          "https://example.com/jellyfin/Videos/127ac3264ae6ff99c33b9bfce1f0b160/127ac3264ae6ff99c33b9bfce1f0b160/Subtitles/7/Stream.pgssub",
		},
		{
			Language:     "eng",
			Title:        "",
			DisplayTitle: "English - DVDSUB - External",
			URL:          "https://example.com/jellyfin/Videos/127ac3264ae6ff99c33b9bfce1f0b160/127ac3264ae6ff99c33b9bfce1f0b160/Subtitles/8/Stream.mks",
		},
		{
			Language:     "fra",
			Title:        "",
			DisplayTitle: "French - TTML - External",
			URL:          "https://example.com/jellyfin/Videos/127ac3264ae6ff99c33b9bfce1f0b160/127ac3264ae6ff99c33b9bfce1f0b160/Subtitles/11/Stream.srt",
		},
		{
			Language:     "deu",
			Title:        "",
			DisplayTitle: "German - External",
			URL:          "https://subs.example/remote.ass",
		},
	}

	if !slices.Equal(got, want) {
		t.Fatalf("GetExternalSubtitleStreams mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}
