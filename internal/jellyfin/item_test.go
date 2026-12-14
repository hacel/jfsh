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

func TestSeasonAndEpisodeFormatting(t *testing.T) {
	t.Parallel()

	kindPtr := func(k api.BaseItemKind) *api.BaseItemKind { return &k }
	float32Ptr := func(v float32) *float32 { return &v }
	float64Ptr := func(v float64) *float64 { return &v }
	int64Ptr := func(v int64) *int64 { return &v }

	seasonWithUnplayed := Item{
		Type:           kindPtr(api.BASEITEMKIND_SEASON),
		Name:           nullableStr("Season 2"),
		ChildCount:     *api.NewNullableInt32(int32Ptr(13)),
		ProductionYear: *api.NewNullableInt32(int32Ptr(2009)),
		UserData: *api.NewNullableUserItemDataDto(&api.UserItemDataDto{
			UnplayedItemCount: *api.NewNullableInt32(int32Ptr(5)),
		}),
	}
	if got := GetItemTitle(seasonWithUnplayed); got != "Season 2 [5]" {
		t.Fatalf("GetItemTitle(season) = %q, want %q", got, "Season 2 [5]")
	}
	if got := GetItemDescription(seasonWithUnplayed); got != "13 episodes | 2009" {
		t.Fatalf("GetItemDescription(season) = %q, want %q", got, "13 episodes | 2009")
	}

	watchedSeason := Item{
		Type:       kindPtr(api.BASEITEMKIND_SEASON),
		Name:       nullableStr("Season 1"),
		ChildCount: *api.NewNullableInt32(int32Ptr(1)),
		UserData: *api.NewNullableUserItemDataDto(&api.UserItemDataDto{
			Played:            boolPtr(true),
			UnplayedItemCount: *api.NewNullableInt32(int32Ptr(0)),
		}),
	}
	if got := GetItemTitle(watchedSeason); got != "Season 1" {
		t.Fatalf("GetItemTitle(watchedSeason) = %q, want %q", got, "Season 1")
	}
	if got := GetItemDescription(watchedSeason); got != "1 episode" {
		t.Fatalf("GetItemDescription(watchedSeason) = %q, want %q", got, "1 episode")
	}

	bareSeason := Item{
		Type: kindPtr(api.BASEITEMKIND_SEASON),
		Name: nullableStr("Specials"),
	}
	if got := GetItemDescription(bareSeason); got != "Season" {
		t.Fatalf("GetItemDescription(bareSeason) = %q, want %q", got, "Season")
	}

	ep := Item{
		Type:              kindPtr(api.BASEITEMKIND_EPISODE),
		SeriesName:        nullableStr("Breaking Bad"),
		Name:              nullableStr("Pilot"),
		ParentIndexNumber: *api.NewNullableInt32(int32Ptr(1)),
		IndexNumber:       *api.NewNullableInt32(int32Ptr(1)),
		CommunityRating:   *api.NewNullableFloat32(float32Ptr(8.9)),
		RunTimeTicks:      *api.NewNullableInt64(int64Ptr(58 * 600_000_000)),
		UserData: *api.NewNullableUserItemDataDto(&api.UserItemDataDto{
			PlayedPercentage: *api.NewNullableFloat64(float64Ptr(45)),
		}),
	}
	if got := GetEpisodeTitle(ep); got != "S01E01 - Pilot [45%]" {
		t.Fatalf("GetEpisodeTitle(ep) = %q, want %q", got, "S01E01 - Pilot [45%]")
	}
	if got := GetEpisodeDescription(ep); got != "Rating: 8.9 | Runtime: 58m" {
		t.Fatalf("GetEpisodeDescription(ep) = %q, want %q", got, "Rating: 8.9 | Runtime: 58m")
	}

	epNoNums := Item{
		Type:         kindPtr(api.BASEITEMKIND_EPISODE),
		Name:         nullableStr("Bonus Feature"),
		RunTimeTicks: *api.NewNullableInt64(int64Ptr(12 * 600_000_000)),
	}
	if got := GetEpisodeTitle(epNoNums); got != "Bonus Feature" {
		t.Fatalf("GetEpisodeTitle(epNoNums) = %q, want %q", got, "Bonus Feature")
	}
	if got := GetEpisodeDescription(epNoNums); got != "Runtime: 12m" {
		t.Fatalf("GetEpisodeDescription(epNoNums) = %q, want %q", got, "Runtime: 12m")
	}
}

func TestLibraryFolderAndMusicVideoFormatting(t *testing.T) {
	t.Parallel()

	kindPtr := func(k api.BaseItemKind) *api.BaseItemKind { return &k }
	collPtr := func(c api.CollectionType) api.NullableCollectionType { return *api.NewNullableCollectionType(&c) }
	int64Ptr := func(v int64) *int64 { return &v }

	moviesLib := Item{
		Type:           kindPtr(api.BASEITEMKIND_COLLECTION_FOLDER),
		Name:           nullableStr("4K Movies"),
		CollectionType: collPtr(api.COLLECTIONTYPE_MOVIES),
	}
	if !IsContainer(moviesLib) || GetItemTitle(moviesLib) != "4K Movies" || GetItemDescription(moviesLib) != "Movies" {
		t.Fatalf("unexpected movies library formatting: container=%v title=%q desc=%q", IsContainer(moviesLib), GetItemTitle(moviesLib), GetItemDescription(moviesLib))
	}

	mixedLib := Item{
		Type: kindPtr(api.BASEITEMKIND_COLLECTION_FOLDER),
		Name: nullableStr("Archive"),
	}
	if GetItemDescription(mixedLib) != "Mixed" {
		t.Fatalf("mixed library desc = %q, want Mixed", GetItemDescription(mixedLib))
	}

	folder := Item{
		Type:       kindPtr(api.BASEITEMKIND_FOLDER),
		Name:       nullableStr("2025"),
		ChildCount: *api.NewNullableInt32(int32Ptr(4)),
	}
	if !IsContainer(folder) || GetItemTitle(folder) != "2025" || GetItemDescription(folder) != "Folder | 4 items" {
		t.Fatalf("unexpected folder formatting: container=%v title=%q desc=%q", IsContainer(folder), GetItemTitle(folder), GetItemDescription(folder))
	}

	mv := Item{
		Type:         kindPtr(api.BASEITEMKIND_MUSIC_VIDEO),
		Name:         nullableStr("Live Session"),
		RunTimeTicks: *api.NewNullableInt64(int64Ptr(4 * 600_000_000)),
	}
	if IsContainer(mv) || GetItemTitle(mv) != "Live Session" || GetItemDescription(mv) != "Music Video | Runtime: 4m" {
		t.Fatalf("unexpected music video formatting: container=%v title=%q desc=%q", IsContainer(mv), GetItemTitle(mv), GetItemDescription(mv))
	}
}
