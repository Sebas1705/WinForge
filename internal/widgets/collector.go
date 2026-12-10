package widgets

import (
	"context"
	"log"
	"time"
)

// Interval between two readings of the cards' data.
const Interval = 2 * time.Minute

// Collect writes the data of every card that is on.
func Collect(ctx context.Context, dir string, r Rainmeter, s Sources) error {
	cfg, err := Load(dir)
	if err != nil {
		return err
	}
	for _, id := range IDs {
		if card := cfg.Cards[id]; card.On {
			if err := r.WriteData(id, s.Collect(ctx, id, card, cfg.Language)); err != nil {
				log.Printf("winforge: widget %s: %v", id, err)
			}
		}
	}
	return nil
}

// Run collects until ctx ends. The settings are read again each time, so changes apply by themselves.
func Run(ctx context.Context, dir func() string, find func() (Rainmeter, error), s Sources, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if d := dir(); d != "" {
			if r, err := find(); err == nil {
				if err := Collect(ctx, d, r, s); err != nil {
					log.Printf("winforge: widgets: %v", err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
