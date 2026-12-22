package failover

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"

	"github.com/raydak-labs/travo/internal/atomicfile"
	"github.com/raydak-labs/travo/internal/device"
)

// applyOption on the travo_failover policy names the enable that wrote the config.
const applyOption = "travo_apply"

// DefaultSettings: off, wan before wwan.
var DefaultSettings = Settings{Uplinks: []string{"wan", "wwan"}}

func defaultSettings() Settings {
	return Settings{Enabled: DefaultSettings.Enabled, Uplinks: slices.Clone(DefaultSettings.Uplinks)}
}

// choice is failover.json. A rollback restores only the UCI configs (#427), so a choice made
// by an enable counts only while the committed config carries its Apply; otherwise Previous
// does. Apply is empty once the reconciler has settled it, and for every other save.
type choice struct {
	Settings
	Apply    string    `json:"apply,omitempty"`
	Previous *Settings `json:"previous,omitempty"`
}

func (s *Service) loadChoice() (choice, error) {
	var c choice
	err := atomicfile.ReadJSON(s.Path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		return choice{Settings: defaultSettings()}, nil
	}
	return c, err
}

// LoadSettings reads the choice in effect; absence is the default, a torn file is an error.
func (s *Service) LoadSettings(ctx context.Context) (Settings, error) {
	c, err := s.loadChoice()
	if err != nil {
		return Settings{}, err
	}
	set, err := s.effective(ctx, c)
	if err != nil {
		return Settings{}, err
	}
	if set.Uplinks == nil {
		set.Uplinks = []string{}
	}
	return set, set.Validate()
}

func (s *Service) effective(ctx context.Context, c choice) (Settings, error) {
	if c.Apply == "" {
		return c.Settings, nil
	}
	current, err := s.UCI.Show(ctx, Config)
	if err != nil && !errors.Is(err, device.ErrNotFound) {
		return Settings{}, fmt.Errorf("failover settings: %w", err)
	}
	applied := slices.ContainsFunc(current, func(sec device.Section) bool {
		return sec.Name == Policy && sec.Options[applyOption] == c.Apply
	})
	switch {
	case applied:
		return c.Settings, nil
	case c.Previous == nil:
		return defaultSettings(), nil
	}
	return *c.Previous, nil
}

// saveSettings records a choice that no rollback takes back.
func (s *Service) saveSettings(st Settings) error {
	return atomicfile.WriteJSON(s.Path, choice{Settings: st}, 0o600)
}

// saveDisabled turns the choice off. An unsettled one stays tied to its apply, so a rollback
// of a pending order change still brings the old order back.
func (s *Service) saveDisabled() error {
	c, err := s.loadChoice()
	if err != nil {
		c = choice{Settings: defaultSettings()}
	}
	c.Enabled = false
	if c.Previous != nil {
		c.Previous.Enabled = false
	}
	return atomicfile.WriteJSON(s.Path, c, 0o600)
}

// previousChoice is what a rollback of the next enable returns to. "Enabled" without a
// running mwan3 is not in effect: an older Travo saved it for enables that rolled back (#427).
func (s *Service) previousChoice(ctx context.Context) (Settings, error) {
	set, err := s.LoadSettings(ctx)
	if err != nil {
		slog.Warn("failover: settings unreadable; a rollback leaves failover off", "err", err)
		return defaultSettings(), nil
	}
	if set.Enabled {
		if set.Enabled, err = s.Services.ServiceRunning(ctx, Package); err != nil {
			return Settings{}, err
		}
	}
	return set, nil
}

// stageChoice ties set to the running transaction, under its lock: the config gets a new
// apply id, which also makes an enable of sections Disable kept stage something (#421).
// The file is written before the commit, so no crash leaves a choice without its previous.
func (s *Service) stageChoice(ctx context.Context, set, previous Settings) error {
	id := rand.Text()
	if err := s.UCI.Set(ctx, Config, Policy, applyOption, id); err != nil {
		return err
	}
	return atomicfile.WriteJSON(s.Path, choice{Settings: set, Apply: id, Previous: &previous}, 0o600)
}

// settle drops the apply id once no transaction can restore the config any more, so a later
// change of the mwan3 config does not bring the previous choice back.
func (s *Service) settle(ctx context.Context) error {
	c, err := s.loadChoice()
	if err != nil || c.Apply == "" {
		return err
	}
	set, err := s.effective(ctx, c)
	if err != nil {
		return err
	}
	return s.saveSettings(set)
}
