// Package mpv provides functions for playing jellyfin items in mpv
package mpv

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/hacel/jfsh/internal/jellyfin"
)

type mpvVersion struct {
	major int
	minor int
	patch int
}

func (v mpvVersion) atLeast(major, minor, patch int) bool {
	if v.major != major {
		return v.major > major
	}
	if v.minor != minor {
		return v.minor > minor
	}
	return v.patch >= patch
}

func parseMpvVersion(output []byte) (mpvVersion, bool) {
	if idx := bytes.IndexByte(output, '\n'); idx != -1 {
		output = output[:idx]
	}
	fields := bytes.Fields(output)
	if len(fields) < 2 {
		return mpvVersion{minor: 38}, false
	}
	parts := strings.Split(strings.Split(strings.TrimPrefix(string(fields[1]), "v"), "-")[0], ".")
	if len(parts) != 3 {
		return mpvVersion{minor: 38}, false
	}
	var nums [3]int
	for i := range 3 {
		value, err := strconv.Atoi(parts[i])
		if err != nil {
			return mpvVersion{minor: 38}, false
		}
		nums[i] = value
	}
	return mpvVersion{major: nums[0], minor: nums[1], patch: nums[2]}, true
}

func detectMpvVersion() mpvVersion {
	output, err := exec.Command("mpv", "--version").CombinedOutput()
	if err != nil {
		slog.Debug("failed to get mpv version", "error", err)
		return mpvVersion{minor: 38}
	}
	v, ok := parseMpvVersion(output)
	if !ok {
		slog.Debug("failed to parse mpv version", "output", string(output))
		return v
	}
	slog.Debug("mpv version", "major", v.major, "minor", v.minor, "patch", v.patch)
	if !v.atLeast(0, 38, 0) {
		slog.Warn("You're using an mpv version older than 0.38.0. When loading an episode, previous episodes will not be prepended to the playlist. Consider updating.", "version", fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch))
	}
	return v
}

type request struct {
	Command any `json:"command"`
	ID      int `json:"request_id,omitempty"`
}

type message struct {
	Error      string `json:"error,omitempty"`
	ID         int    `json:"request_id,omitempty"`
	Event      string `json:"event,omitempty"`
	Name       string `json:"name,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Data       any    `json:"data,omitempty"`
	PlaylistID int    `json:"playlist_entry_id,omitempty"`
}

type mpv struct {
	conn    net.Conn
	scanner *bufio.Scanner
	cmd     *exec.Cmd
	socket  string
	version mpvVersion
}

func (c *mpv) close() {
	if c.conn != nil {
		if err := c.conn.Close(); err != nil {
			slog.Error("failed to close mpv socket connection", "err", err)
		}
	}
	if c.cmd != nil && c.cmd.Process != nil {
		if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
			slog.Error("failed to interrupt mpv process", "err", err)
		}
		if err := c.cmd.Wait(); err != nil {
			slog.Error("failed to wait for mpv process", "err", err)
		}
	}
	if err := os.Remove(c.socket); err != nil {
		slog.Error("failed to remove mpv socket", "err", err)
	}
}

func (c *mpv) send(command []any) error {
	req := request{Command: command, ID: rand.Intn(1000)}
	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal mpv command: %w", err)
	}
	_, err = c.conn.Write(append(data, '\n'))
	if err != nil {
		return fmt.Errorf("failed to write mpv command to socket: %w", err)
	}
	slog.Debug("sent", "request", req)
	return nil
}

func (c *mpv) observeProperty(id int, name string) error {
	return c.send([]any{"observe_property", id, name})
}

func (c *mpv) seekTo(pos float64) error {
	return c.send([]any{"seek", pos, "absolute+exact"})
}

func (c *mpv) prependFile(url, title string) error {
	if !c.version.atLeast(0, 38, 0) {
		slog.Warn("mpv version is < 0.38, refusing to prepend file", "url", url, "title", title)
		return nil
	}
	cmd := []any{"loadfile", url, "insert-at", 0, map[string]any{
		"force-media-title": title,
	}}
	return c.send(cmd)
}

func (c *mpv) appendFile(url, title string) error {
	cmd := []any{"loadfile", url, "append"}
	if c.version.atLeast(0, 38, 0) {
		cmd = append(cmd, 0)
	}
	cmd = append(cmd, map[string]any{
		"force-media-title": title,
	})
	return c.send(cmd)
}

func (c *mpv) playFile(url, title string, start float64) error {
	cmd := []any{"loadfile", url, "replace"}
	if c.version.atLeast(0, 38, 0) {
		cmd = append(cmd, 0)
	}
	cmd = append(cmd, map[string]any{
		"force-media-title": title,
		"start":             strconv.FormatFloat(start, 'f', 6, 64),
	})
	return c.send(cmd)
}

func subAddCommand(version mpvVersion, sub jellyfin.ExternalSubtitleStream) []any {
	flags := []string{"auto"}
	supportsAllFlags := version.atLeast(0, 41, 0)
	if supportsAllFlags {
		if sub.IsDefault {
			flags = append(flags, "default")
		}
		if sub.IsForced {
			flags = append(flags, "forced")
		}
	}
	if version.atLeast(0, 40, 0) && sub.IsHearingImpaired {
		flags = append(flags, "hearing-impaired")
	}
	title := sub.Title
	if !supportsAllFlags && sub.DisplayTitle != "" {
		title = sub.DisplayTitle
	}
	return []any{"sub-add", sub.URL, strings.Join(flags, "+"), title, sub.Language}
}

func (c *mpv) addSubtitle(sub jellyfin.ExternalSubtitleStream) error {
	return c.send(subAddCommand(c.version, sub))
}
