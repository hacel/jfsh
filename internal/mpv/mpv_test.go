package mpv

import (
	"reflect"
	"testing"

	"github.com/hacel/jfsh/internal/jellyfin"
)

func TestParseMpvVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		output        string
		want          mpvVersion
		wantOK        bool
		wantAtLeast38 bool
	}{
		{
			name:          "release with v prefix",
			output:        "mpv v0.41.0 Copyright © 2000-2026 mpv/MPlayer/mplayer2 projects\n",
			want:          mpvVersion{major: 0, minor: 41, patch: 0},
			wantOK:        true,
			wantAtLeast38: true,
		},
		{
			name:          "git build with suffix",
			output:        "mpv 0.40.1-12-gabcdef0\n",
			want:          mpvVersion{major: 0, minor: 40, patch: 1},
			wantOK:        true,
			wantAtLeast38: true,
		},
		{
			name:   "old mpv below 0.38",
			output: "mpv 0.37.0 Copyright\n",
			want:   mpvVersion{major: 0, minor: 37, patch: 0},
			wantOK: true,
		},
		{
			name:          "unparseable version defaults to 0.38.0",
			output:        "mpv UNKNOWN\n",
			want:          mpvVersion{minor: 38},
			wantOK:        false,
			wantAtLeast38: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, ok := parseMpvVersion([]byte(test.output))
			if got != test.want || ok != test.wantOK {
				t.Fatalf("parseMpvVersion(%q) = (%+v, %v), want (%+v, %v)", test.output, got, ok, test.want, test.wantOK)
			}
			if got.atLeast(0, 38, 0) != test.wantAtLeast38 {
				t.Fatalf("atLeast(0, 38, 0) = %v, want %v", got.atLeast(0, 38, 0), test.wantAtLeast38)
			}
		})
	}
}

func TestSubAddCommand(t *testing.T) {
	t.Parallel()

	untitledSub := jellyfin.ExternalSubtitleStream{
		Language:          "eng",
		DisplayTitle:      "English - Default - Forced - Hearing Impaired - ASS - External",
		URL:               "https://example.com/Videos/id/id/Subtitles/2/Stream.ass",
		IsDefault:         true,
		IsForced:          true,
		IsHearingImpaired: true,
	}

	tests := []struct {
		name    string
		version mpvVersion
		sub     jellyfin.ExternalSubtitleStream
		want    []any
	}{
		{
			name:    "mpv 0.41 untitled forwards all flags and omits title",
			version: mpvVersion{major: 0, minor: 41, patch: 0},
			sub:     untitledSub,
			want:    []any{"sub-add", untitledSub.URL, "auto+default+forced+hearing-impaired", "", "eng"},
		},
		{
			name:    "mpv 0.41 titled preserves stream title and flags",
			version: mpvVersion{major: 0, minor: 41, patch: 0},
			sub: jellyfin.ExternalSubtitleStream{
				Language:     "jpn",
				Title:        "Signs & Songs",
				DisplayTitle: "Signs & Songs - Japanese - Forced - ASS - External",
				URL:          "https://example.com/Videos/id/id/Subtitles/3/Stream.ass",
				IsForced:     true,
			},
			want: []any{"sub-add", "https://example.com/Videos/id/id/Subtitles/3/Stream.ass", "auto+forced", "Signs & Songs", "jpn"},
		},
		{
			name:    "mpv 0.40 forwards only hearing-impaired and falls back to display title",
			version: mpvVersion{major: 0, minor: 40, patch: 0},
			sub:     untitledSub,
			want:    []any{"sub-add", untitledSub.URL, "auto+hearing-impaired", untitledSub.DisplayTitle, "eng"},
		},
		{
			name:    "mpv 0.39 uses plain auto and display title",
			version: mpvVersion{major: 0, minor: 39, patch: 0},
			sub:     untitledSub,
			want:    []any{"sub-add", untitledSub.URL, "auto", untitledSub.DisplayTitle, "eng"},
		},
		{
			name:    "default fallback version 0.38 uses plain auto and display title",
			version: mpvVersion{minor: 38},
			sub:     untitledSub,
			want:    []any{"sub-add", untitledSub.URL, "auto", untitledSub.DisplayTitle, "eng"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := subAddCommand(test.version, test.sub)
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("subAddCommand() = %#v, want %#v", got, test.want)
			}
		})
	}
}
