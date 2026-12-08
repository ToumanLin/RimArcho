//go:build !windows && !linux && !darwin

package accounts

import "errors"

func protect(string, []byte) ([]byte, error) {
	return nil, errors.New("account sessions require Windows DPAPI, a Linux keyring or the macOS keychain")
}
func unprotect(string, []byte) ([]byte, error) { return nil, ErrSession }
func forgetKey(string)                         {}
func privateDir(string) error                  { return ErrSession }
