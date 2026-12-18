package appstate

import "errors"

// MemSecrets is an in-memory credential store for tests.
type MemSecrets struct {
	m    map[string]string
	fail bool
}

func NewMemSecrets() *MemSecrets { return &MemSecrets{m: map[string]string{}} }

// Failing makes Set fail, like a machine with no usable credential store.
func (s *MemSecrets) Failing() *MemSecrets { s.fail = true; return s }

func (s *MemSecrets) Set(id, v string) error {
	if s.fail {
		return errors.New("no credential store")
	}
	s.m[id] = v
	return nil
}

func (s *MemSecrets) Get(id string) (string, error) {
	v, ok := s.m[id]
	if !ok {
		return "", ErrSecretNotFound
	}
	return v, nil
}

func (s *MemSecrets) Delete(id string) error { delete(s.m, id); return nil }

// Has reports whether the store holds a value for id.
func (s *MemSecrets) Has(id string) bool { _, ok := s.m[id]; return ok }
