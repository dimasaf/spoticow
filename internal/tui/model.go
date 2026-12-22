package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"spoticow/internal/lyrics"
	"spoticow/internal/player"
)

const maxQueuedControls = 8

type poll struct{}
type pulse time.Time

type model struct {
	player            func(context.Context, string) (player.Playback, error)
	ctx               context.Context
	events            <-chan player.Event
	pollTimer         *time.Timer
	sleeping, desktop bool
	width, height     int
	help, noColor     bool
	support           tea.ImageSupportMsg
	art, frame        int
	lastFrame         time.Time

	player.Sample
	now                    time.Time
	busy, ticking, loading bool
	queue                  []string
	queueOverflow          bool
	lyrics.Result
	lyrics       lyrics.Client
	cancelLyrics context.CancelFunc
	scroll       int
}

func (m *model) waitPlayer() tea.Msg {
	select {
	case <-m.ctx.Done():
		return nil
	case <-m.pollTimer.C:
		return poll{}
	case event, ok := <-m.events:
		if !ok {
			return eventsClosed{}
		}
		return event
	}
}

type eventsClosed struct{}

func (m *model) Init() tea.Cmd {
	m.pollTimer = time.NewTimer(0)
	return tea.Batch(tea.RequestImageSupport, m.waitPlayer)
}

// Polls are disposable. User actions must stay ordered, even across a slow poll.
func (m *model) request(action string) tea.Cmd {
	if m.busy {
		if action != "" {
			if len(m.queue) >= maxQueuedControls {
				m.queueOverflow = true
				return nil
			}
			m.queue = append(m.queue, action)
		}
		return nil
	}
	m.busy = true
	parent := m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, 4*time.Second)
		defer cancel()
		p, err := m.player(ctx, action)
		return player.Sample{Playback: p, At: time.Now(), Err: err}
	}
}

func (m *model) reload(refresh bool) tea.Cmd {
	if m.cancelLyrics != nil {
		m.cancelLyrics()
		m.cancelLyrics = nil
	}
	m.Result = lyrics.Result{Generation: m.Generation + 1}
	m.scroll = 0
	p, gen := m.Playback, m.Generation
	m.loading = p.Title != "" && p.Artist != "" && p.Duration >= time.Second && p.Duration <= time.Hour
	if !m.loading {
		return nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelLyrics = cancel
	return func() tea.Msg {
		defer cancel()
		result := m.lyrics.Lookup(ctx, p, refresh)
		result.Generation = gen
		return result
	}
}

func (m *model) position() time.Duration {
	pos := m.Position
	if m.Playing && m.Err == nil {
		pos += m.now.Sub(m.At)
	}
	return min(max(pos, 0), m.Duration)
}

func (m *model) receive(s player.Sample) tea.Cmd {
	m.busy = false
	if s.Err != nil {
		m.queue = nil
		m.queueOverflow = false
		m.Err = s.Err
		if player.NoPlayback(s.Err) {
			m.Playback = player.Playback{}
			return m.reload(false)
		}
		return nil
	}
	s.Title, s.Artist = lyrics.Clean(s.Title), lyrics.Clean(s.Artist)
	changed := !m.SameTrack(s.Playback)
	m.Sample, m.now = s, s.At
	var load, next tea.Cmd
	if changed {
		m.frame = 0
		load = m.reload(false)
	}
	if len(m.queue) > 0 {
		action := m.queue[0]
		m.queue = m.queue[1:]
		next = m.request(action)
	} else {
		m.queueOverflow = false
	}
	return tea.Batch(load, next)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
	case tea.ImageSupportMsg:
		m.support = v
	case eventsClosed:
		m.events = nil
		m.sleeping = false
		m.pollTimer.Reset(0)
		cmd = m.waitPlayer
	case player.Event:
		m.sleeping = v == player.Sleep || m.sleeping && v != player.Wake
		if m.sleeping {
			m.pollTimer.Stop()
		} else if !errors.Is(m.Err, player.ErrDenied) {
			m.pollTimer.Reset(0)
		}
		cmd = m.waitPlayer
	case poll:
		if !m.sleeping && !errors.Is(m.Err, player.ErrDenied) {
			cmd = m.request("")
		}
		if m.pollTimer != nil {
			cmd = tea.Batch(cmd, m.waitPlayer)
		}
	case player.Sample:
		cmd = m.receive(v)
		if m.pollTimer != nil && !m.sleeping && !m.busy && !errors.Is(v.Err, player.ErrDenied) {
			m.pollTimer.Reset(player.PollDelay(v, m.desktop && m.events != nil))
		}
	case lyrics.Result:
		if v.Generation == m.Generation {
			m.Result, m.loading = v, false
		}
	case pulse:
		m.ticking = false
		if t := time.Time(v); t.After(m.now) {
			m.now = t
		}
		if m.Playing && m.showArt() && m.now.Sub(m.lastFrame) >= 200*time.Millisecond {
			m.frame = (m.frame + 1) % 4
			m.lastFrame = m.now
		}
	case tea.KeyPressMsg:
		key := v.String()
		if v.Text != "" {
			key = v.Text
		}
		switch key {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "?":
			m.help = !m.help
		case "esc":
			m.help = false
		case "a":
			m.art = (m.art + 1) % 3
			m.frame = 0
		case "r":
			cmd = tea.Batch(m.reload(true), m.request(""))
		case "up":
			m.scroll = max(0, m.scroll-1)
		case "down":
			if m.scroll+1 < len(m.Plain) {
				m.scroll++
			}
		case " ", "space":
			cmd = m.request("toggle")
		case "left":
			cmd = m.request("back")
		case "right":
			cmd = m.request("forward")
		case "0":
			cmd = m.request("restart")
		case "p":
			cmd = m.request("previous")
		case "n":
			cmd = m.request("next")
		}
	}
	if !m.sleeping && !m.ticking && m.Playing && m.Err == nil && !m.help && (len(m.Lines) > 0 || m.showArt()) {
		m.ticking = true
		cmd = tea.Batch(cmd, tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg { return pulse(t) }))
	}
	return m, cmd
}
