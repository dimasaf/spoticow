package tui

import (
	"context"
	"os"

	tea "charm.land/bubbletea/v2"

	"spoticow/internal/player"
)

func Run(desktop bool) error {
	ctx, cancel := context.WithCancel(context.Background())
	m := &model{ctx: ctx, noColor: os.Getenv("NO_COLOR") != "", player: player.Desktop}
	if !desktop {
		web, err := player.NewWebClient()
		if err != nil {
			cancel()
			return err
		}
		defer web.Close()
		m.player = web.Request
	}
	m.events = player.WatchEvents(ctx, desktop)
	m.desktop = desktop
	defer cancel()
	defer m.close()
	_, err := tea.NewProgram(m).Run()
	return err
}
