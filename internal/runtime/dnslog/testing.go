// Support for tests that live in another package and exercise the service
// through the HTTP layer. The tests of this package reach the fields directly;
// these three methods give the others the same view without exporting it.

package dnslog

import (
	"fmt"
	"time"
)

// SessionCount returns the number of allocations the service holds.
func (s *Service) SessionCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions)
}

// HasSession reports whether the service holds the allocation id.
func (s *Service) HasSession(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions[id] != nil
}

// HoldSessions drops every allocation the service holds and replaces them with
// count handles owned by owner, named "0" to "<count-1>" and expiring in an
// hour, without registering them: a test starts with a service that is nearly
// full.
func (s *Service) HoldSessions(count int, owner string) {
	expires := time.Now().Add(time.Hour)
	sessions := make(map[string]*session, count)
	for i := 0; i < count; i++ {
		id := fmt.Sprint(i)
		sessions[id] = &session{owner: owner, id: id, expires: expires}
	}
	s.mu.Lock()
	s.sessions = sessions
	s.mu.Unlock()
}
