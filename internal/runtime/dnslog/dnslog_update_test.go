package dnslog

import (
	"errors"
	"testing"
)

func TestUpdateActivatesConfigurationReturnedByPersist(t *testing.T) {
	t.Parallel()

	s := &Service{}
	old := ConfigValue{Enabled: false}
	next := ConfigValue{Enabled: true, Server: "https://dnslog.example", Domain: "dnslog.example"}

	if err := s.Update(func() (ConfigValue, ConfigValue, error) {
		return old, next, nil
	}); err != nil {
		t.Fatal(err)
	}
	if s.config == nil || *s.config != next {
		t.Fatalf("active config = %v, want %+v", s.config, next)
	}
}

func TestUpdatePersistFailureKeepsConfigurationAndSessions(t *testing.T) {
	t.Parallel()

	s := &Service{}
	old := ConfigValue{Enabled: true, Server: "https://dnslog.example", Domain: "dnslog.example"}
	if err := s.Update(func() (ConfigValue, ConfigValue, error) {
		return ConfigValue{}, old, nil
	}); err != nil {
		t.Fatal(err)
	}
	s.sessions = map[string]*session{"allocation": {}}

	persistErr := errors.New("database unavailable")
	err := s.Update(func() (ConfigValue, ConfigValue, error) {
		return old, ConfigValue{Enabled: false}, persistErr
	})
	if !errors.Is(err, persistErr) {
		t.Fatalf("Update error = %v, want %v", err, persistErr)
	}
	if s.config == nil || *s.config != old {
		t.Fatalf("active config = %v, want unchanged %+v", s.config, old)
	}
	if len(s.sessions) != 1 {
		t.Fatalf("sessions were cleared after failed persist: %d", len(s.sessions))
	}
}
