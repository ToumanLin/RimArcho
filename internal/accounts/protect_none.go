//go:build !windows && !linux

package accounts

import "errors"

func protect(string, []byte) ([]byte, error) {
	return nil, errors.New("account sessions require Windows DPAPI or a Linux keyring")
}
func unprotect(string, []byte) ([]byte, error) { return nil, ErrSession }
func forgetKey(string)                         {}
func privateDir(string) error                  { return ErrSession }
