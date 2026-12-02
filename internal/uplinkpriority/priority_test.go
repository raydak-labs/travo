package uplinkpriority

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/mock"
)

func TestValidate(t *testing.T) {
	valid := [][]string{
		{"wan", "wwan", "usbtether"},
		{"wwan", "wan", "usbtether"},
		{"usbtether", "wwan", "wan"},
	}
	for _, order := range valid {
		if err := Validate(order); err != nil {
			t.Errorf("Validate(%v) = %v, want nil", order, err)
		}
	}
	invalid := [][]string{
		nil,
		{},
		{"wan", "wwan"},
		{"wan", "wwan", "wan"},
		{"wan", "wwan", "lan"},
		{"wan", "wwan", "usbtether", "wan"},
	}
	for _, order := range invalid {
		if err := Validate(order); !errors.Is(err, ErrInvalid) {
			t.Errorf("Validate(%v) = %v, want ErrInvalid", order, err)
		}
	}
}

func TestReadOrderAndMetrics(t *testing.T) {
	if got := ReadOrder(nil); !slices.Equal(got, []string{"wan", "wwan", "usbtether"}) {
		t.Fatalf("nil travo: got %v", got)
	}
	if got := MetricFor(nil, "wan"); got != "10" {
		t.Fatalf("default wan metric = %q, want 10", got)
	}
	if got := MetricFor(nil, "wwan"); got != "20" {
		t.Fatalf("default wwan metric = %q, want 20", got)
	}
	if got := MetricFor(nil, "usbtether"); got != "30" {
		t.Fatalf("default usbtether metric = %q, want 30", got)
	}

	travo := []device.Section{{
		Name: Section, Type: Config,
		Lists: map[string][]string{Option: {"usbtether", "wwan", "wan"}},
	}}
	if got := ReadOrder(travo); !slices.Equal(got, []string{"usbtether", "wwan", "wan"}) {
		t.Fatalf("list travo: got %v", got)
	}
	if got := MetricFor(travo, "usbtether"); got != "10" {
		t.Fatalf("usbtether metric = %q, want 10", got)
	}
	if got := MetricFor(travo, "wwan"); got != "20" {
		t.Fatalf("wwan metric = %q, want 20", got)
	}
	if got := MetricFor(travo, "wan"); got != "30" {
		t.Fatalf("wan metric = %q, want 30", got)
	}

	// Scalar fallback and invalid fallback.
	scalar := []device.Section{{
		Name: Section, Type: Config,
		Options: map[string]string{Option: "wwan usbtether wan"},
	}}
	if got := ReadOrder(scalar); !slices.Equal(got, []string{"wwan", "usbtether", "wan"}) {
		t.Fatalf("scalar travo: got %v", got)
	}
	bad := []device.Section{{
		Name: Section, Type: Config,
		Lists: map[string][]string{Option: {"wan", "lan", "wwan"}},
	}}
	if got := ReadOrder(bad); !slices.Equal(got, []string{"wan", "wwan", "usbtether"}) {
		t.Fatalf("invalid travo: got %v", got)
	}
}

type errUCI struct {
	device.UCI
	err error
}

func (e errUCI) Show(context.Context, string) ([]device.Section, error) { return nil, e.err }

func TestLookupMetric(t *testing.T) {
	d := mock.New()
	m, err := LookupMetric(t.Context(), d, "usbtether")
	if err != nil || m != "30" {
		t.Fatalf("absent travo: (%q, %v), want (30, nil)", m, err)
	}
	_ = d.Load(t.Context(), Config, []device.Section{{
		Name: Section, Type: Config,
		Lists: map[string][]string{Option: {"usbtether", "wan", "wwan"}},
	}})
	for u, want := range map[string]string{"usbtether": "10", "wan": "20", "wwan": "30"} {
		m, err := LookupMetric(t.Context(), d, u)
		if err != nil || m != want {
			t.Fatalf("%s: (%q, %v), want (%s, nil)", u, m, err, want)
		}
	}
	wantErr := errors.New("uci boom")
	if _, err := LookupMetric(t.Context(), errUCI{err: wantErr}, "wwan"); !errors.Is(err, wantErr) {
		t.Fatalf("err UCI: got %v, want %v", err, wantErr)
	}
}

func TestReorderFailover(t *testing.T) {
	got := ReorderFailover([]string{"wan", "wwan"}, []string{"usbtether", "wwan", "wan"})
	if !slices.Equal(got, []string{"wwan", "wan"}) {
		t.Fatalf("got %v, want [wwan wan]", got)
	}
	got = ReorderFailover([]string{"wan", "usbtether", "wwan"}, []string{"wwan", "wan", "usbtether"})
	if !slices.Equal(got, []string{"wwan", "wan", "usbtether"}) {
		t.Fatalf("got %v, want [wwan wan usbtether]", got)
	}
}

func TestPlanSetIfDifferentAndOnlyExistingInterfaces(t *testing.T) {
	network := []device.Section{
		{Name: "wan", Type: "interface", Options: map[string]string{"proto": "dhcp", "metric": "20"}},
		{Name: "wwan", Type: "interface", Options: map[string]string{"proto": "dhcp", "metric": "20"}},
		// usbtether absent in /etc/config/network — must NOT be created
	}
	writes, err := Plan(nil, network, []string{"wwan", "wan", "usbtether"})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	// Expect travo.main created with list [wwan, wan, usbtether], and ONLY wwan metric updated (wan is already 20).
	want := []Write{
		{Op: "type", Config: Config, Section: Section, Value: Config},
		{Op: "list", Config: Config, Section: Section, Option: Option, Value: "wwan"},
		{Op: "list", Config: Config, Section: Section, Option: Option, Value: "wan"},
		{Op: "list", Config: Config, Section: Section, Option: Option, Value: "usbtether"},
		{Op: "set", Config: "network", Section: "wwan", Option: "metric", Value: "10"},
	}
	if !slices.Equal(writes, want) {
		t.Fatalf("writes =\n%#v\nwant\n%#v", writes, want)
	}
}
