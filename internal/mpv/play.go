package mpv

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/hacel/jfsh/internal/config"
	"github.com/hacel/jfsh/internal/jellyfin"
)

func secondsToTicks(seconds float64) int64 {
	return int64(seconds * 10_000_000)
}

func ticksToSeconds(ticks int64) float64 {
	return float64(ticks) / 10_000_000
}

func Play(session *config.Session, items []jellyfin.Item, index int) error {
	mpv, err := createMpv()
	if err != nil {
		return fmt.Errorf("failed to create mpv client: %w", err)
	}
	defer mpv.close()

	// makes mpv report position and pause state
	if err := mpv.observeProperty(1, "time-pos"); err != nil {
		// NOTE: is this a fatal error?
		return fmt.Errorf("failed to observe time-pos: %w", err)
	}
	if err := mpv.observeProperty(2, "pause"); err != nil {
		return fmt.Errorf("failed to observe pause: %w", err)
	}

	// keeps track of the playlist index of items as they get loaded into mpv
	playlistIDs := make([]int, 0, len(items))

	// load file specified by index
	url, err := jellyfin.GetStreamingURL(session.Host, items[index])
	if err != nil {
		return fmt.Errorf("failed to build streaming url: %w", err)
	}
	start := ticksToSeconds(jellyfin.GetResumePosition(items[index]))
	title := jellyfin.GetMediaTitle(items[index])
	if err := mpv.playFile(url, title, start); err != nil {
		return fmt.Errorf("failed to play file: %w", err)
	}
	playlistIDs = append(playlistIDs, index)

	// append to playlist the files after the index
	for i := index + 1; i < len(items); i++ {
		url, err := jellyfin.GetStreamingURL(session.Host, items[i])
		if err != nil {
			slog.Error("failed to build streaming url", "err", err, "item", items[i].GetName())
			continue
		}
		title := jellyfin.GetMediaTitle(items[i])
		if err := mpv.appendFile(url, title); err != nil {
			slog.Error("failed to append file to playlist", "err", err)
		}
		playlistIDs = append(playlistIDs, i)
	}

	// prepend to playlist the files before the index
	for i := index - 1; i >= 0; i-- {
		url, err := jellyfin.GetStreamingURL(session.Host, items[i])
		if err != nil {
			slog.Error("failed to build streaming url", "err", err, "item", items[i].GetName())
			continue
		}
		title := jellyfin.GetMediaTitle(items[i])
		if err := mpv.prependFile(url, title); err != nil {
			slog.Error("failed to prepend file to playlist", "err", err)
		}
		playlistIDs = append(playlistIDs, i)
	}

	pos := float64(0)
	paused := false
	lastProgressUpdate := time.Now()
	item := items[index]
	playing := false
	reportProgress := func(logger *slog.Logger) {
		if err := session.Client.ReportPlaybackProgress(item, secondsToTicks(pos), paused); err != nil {
			logger.Error("failed to report playback progress", "err", err)
			return
		}
		logger.Info("reported progress", "item", item.GetName(), "pos", pos, "paused", paused)
		lastProgressUpdate = time.Now()
	}
	reportStopped := func(logger *slog.Logger) {
		if !playing {
			return
		}
		playing = false
		if err := session.Client.ReportPlaybackStopped(item, secondsToTicks(pos)); err != nil {
			logger.Error("failed to report playback stopped", "err", err)
		} else {
			logger.Info("reported playback stopped", "item", item.GetName(), "pos", pos)
		}
	}
	defer func() {
		reportStopped(slog.Default())
	}()
	skippableSegments := make(map[float64]float64)
	for mpv.scanner.Scan() {
		line := mpv.scanner.Text()
		if line == "" {
			continue
		}
		var msg message
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			slog.Error("failed to unmarshal mpv msg", "line", line, "err", err)
			continue
		}
		logger := slog.With("msg", msg)

		switch msg.Event {
		case "property-change":
			switch msg.Name {
			case "time-pos":
				if msg.Data == nil {
					continue
				}
				data, ok := msg.Data.(float64)
				if !ok {
					logger.Error("failed to parse time-pos data as float64")
					continue
				}
				pos = data

				for segStart, segEnd := range skippableSegments {
					if pos >= segStart && pos < segEnd {
						if err := mpv.seekTo(segEnd); err != nil {
							logger.Error("failed to seek to end of skippable segment", "err", err)
						} else {
							delete(skippableSegments, segStart)
							logger.Info("seeked to end of skippable segment", "pos", segEnd)
						}
						break
					}
				}

				// debounced progress reporting
				if playing && time.Since(lastProgressUpdate) > 3*time.Second {
					reportProgress(logger)
				}

			case "pause":
				if msg.Data == nil {
					continue
				}
				data, ok := msg.Data.(bool)
				if !ok {
					logger.Error("failed to parse pause data as bool")
					continue
				}
				if data == paused {
					continue
				}
				paused = data
				if playing {
					reportProgress(logger)
				}
			}

		case "start-file":
			// figure out what item is being played
			id := msg.PlaylistID - 1
			if id < 0 || id >= len(playlistIDs) {
				logger.Error("start-file event for unknown playlist id")
				return fmt.Errorf("start-file event for unknown playlist id: %d, did you load something manually?", msg.PlaylistID)
			}
			item = items[playlistIDs[id]]
			pos = 0
			if id == 0 {
				pos = start
			}
			playing = true
			lastProgressUpdate = time.Now()
			logger.Info("received", "index", playlistIDs[id], "item", item.GetName())

			// report playback start
			if err := session.Client.ReportPlaybackStart(item, secondsToTicks(pos), paused); err != nil {
				logger.Error("failed to report playback start", "err", err)
			} else {
				logger.Info("reported playback start", "item", item.GetName(), "pos", pos, "paused", paused)
			}

			// get skippable segments
			clear(skippableSegments)
			logger.Debug("requesting skippable segments", "types", session.SkipSegments)
			segments, err := session.Client.GetMediaSegments(item, session.SkipSegments)
			if err != nil {
				logger.Error("failed to get skippable segments", "err", err)
			}
			if len(segments) == 0 {
				logger.Info("no skippable segments found")
			}
			for start, end := range segments {
				startSeconds, endSeconds := ticksToSeconds(start), ticksToSeconds(end)
				skippableSegments[startSeconds] = endSeconds
				logger.Info("added skippable segment", "start", start, "end", end)
			}

		case "file-loaded":
			for _, subtitle := range jellyfin.GetExternalSubtitleStreams(session.Host, item) {
				if err := mpv.addSubtitle(subtitle); err != nil {
					logger.Error("failed to add subtitle", "err", err, "title", subtitle.DisplayTitle, "language", subtitle.Language)
				} else {
					logger.Info("added subtitle", "title", subtitle.DisplayTitle, "language", subtitle.Language)
				}
			}

		case "seek":
			logger.Info("received", "item", item.GetName())
			lastProgressUpdate = time.Time{}

		case "end-file", "shutdown":
			logger.Info("received", "item", item.GetName())
			reportStopped(logger)
		default:
			logger.Debug("ignored")
		}
	}
	if err := mpv.scanner.Err(); err != nil {
		return fmt.Errorf("failed to read mpv output: %w", err)
	}
	return nil
}
