package wifiprofiles

import (
	"errors"
	"log/slog"
	"time"

	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/wifi"
)

// SaveResult is what happened to the credentials of a Join that was kept. It is empty
// when there was nothing to save.
type SaveResult string

const (
	Saved      SaveResult = "saved"
	SaveLimit  SaveResult = "limit"
	SaveFailed SaveResult = "failed"
)

// expiryGrace keeps the credentials for a confirm that beats the watchdog at the very end
// of the confirm window.
const expiryGrace = 30 * time.Second

// heldJoin is a Join waiting for its outcome. It lives in memory only: after a daemon
// restart a confirmed Join stays connected but is not saved (docs/adr/0009).
type heldJoin struct {
	id     string
	req    wifi.JoinRequest
	expire *time.Timer
}

// Joined takes the answer of a Join: a kept one is saved now, a pending one is held until
// Settled reports its outcome or the confirm window is over.
func (s *Service) Joined(req wifi.JoinRequest, st txn.Status) SaveResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch st.State {
	case txn.Confirmed:
		return s.keep(req)
	case txn.Pending:
		s.drop()
		held := &heldJoin{id: st.ID, req: req}
		window := time.Duration(st.WindowSeconds) * time.Second
		held.expire = time.AfterFunc(window+expiryGrace, func() { s.expire(held) })
		s.held = held
	}
	return ""
}

// Settled takes the state of any transaction. It saves the held Join when that Join was
// kept and forgets its credentials when it was undone.
func (s *Service) Settled(st txn.Status) SaveResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held == nil || s.held.id != st.ID || st.State == txn.Pending {
		return ""
	}
	req := s.held.req
	s.drop()
	if st.State != txn.Confirmed {
		return ""
	}
	return s.keep(req)
}

func (s *Service) expire(held *heldJoin) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held == held {
		s.held = nil
	}
}

func (s *Service) drop() {
	if s.held != nil {
		s.held.expire.Stop()
		s.held = nil
	}
}

func (s *Service) keep(req wifi.JoinRequest) SaveResult {
	err := s.upsert(req)
	switch {
	case err == nil:
		return Saved
	case errors.Is(err, ErrLimit):
		return SaveLimit
	default:
		slog.Warn("kept WiFi join not saved", "err", err)
		return SaveFailed
	}
}

// upsert replaces the credentials of a saved uplink in place, or adds it at the lowest priority.
func (s *Service) upsert(req wifi.JoinRequest) error {
	req, err := wifi.ValidateJoinRequest(req)
	if err != nil {
		return err
	}
	d, err := s.load()
	if err != nil {
		return err
	}
	p := newProfile(req)
	i := d.find(p.selector())
	if i < 0 {
		_, err = s.add(d, p)
		return err
	}
	p.ID = d.Profiles[i].ID
	if d.Profiles[i] == p {
		return nil
	}
	d.Profiles[i] = p
	return s.write(d)
}
