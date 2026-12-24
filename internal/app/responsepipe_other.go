//go:build !linux

package app

import "net/http"

// SealResponsePipes: only Linux answers the page through pipes a helper process inherits.
func SealResponsePipes(next http.Handler) http.Handler { return next }
