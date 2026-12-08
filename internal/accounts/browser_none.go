//go:build !windows && !linux && !darwin

package accounts

func (s *Session) login(check bool) error { return ErrSession }
