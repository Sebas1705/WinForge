package widgets

import (
	"context"
	"errors"
	"log"
	"reflect"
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
	views := collectAll(cfg, func(id string, card Card) View { return s.Collect(ctx, id, card, cfg.Language) })
	// Reading takes a while: a card changed in the meantime has already been drawn by whoever
	// changed it, and writing this reading would undo that.
	now, err := Load(dir)
	if err != nil {
		return err
	}
	for _, id := range IDs {
		view, on := views[id]
		if !on || now.Language != cfg.Language || !reflect.DeepEqual(now.Cards[id], cfg.Cards[id]) {
			continue
		}
		if err := errors.Join(r.WriteData(id, view), r.Redraw(id, cfg.Cards[id], view)); err != nil {
			log.Printf("winforge: widget %s: %v", id, err)
		}
	}
	return nil
}

// Right after sign-in the network and Docker are not up yet: the first readings come sooner.
const (
	earlyReadings = 3
	earlyInterval = 10 * time.Second
)

// startFor starts Rainmeter if some card of dir's settings is on; it then shows the cards it had.
func (r Rainmeter) startFor(dir string) error {
	cfg, err := Load(dir)
	if err != nil || !cfg.AnyOn() || r.Running == nil || r.Running() {
		return err
	}
	return r.Start()
}

// Run collects until ctx ends. The settings are read again each time, so changes apply by themselves.
func Run(ctx context.Context, dir func() string, find func() (Rainmeter, error), s Sources, every time.Duration) {
	for reading := 1; ; reading++ {
		if d := dir(); d != "" {
			if r, err := find(); err == nil {
				// Once, after sign-in: closing Rainmeter later is the person's choice.
				if reading == 1 {
					if err := r.startFor(d); err != nil {
						log.Printf("winforge: widgets: %v", err)
					}
				}
				if err := Collect(ctx, d, r, s); err != nil {
					log.Printf("winforge: widgets: %v", err)
				}
			}
		}
		wait := every
		if reading <= earlyReadings {
			wait = min(earlyInterval, every)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
