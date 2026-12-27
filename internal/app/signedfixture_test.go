package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/releasefeed"
	"os"
	"time"
)

// UseSignedFixture supplies already verified metadata and synthetic transport.
func UseSignedFixture(a *App, version string, archive []byte, corrupt bool) {
	v := releasefeed.Release{Version: version, Digest: fmt.Sprintf("%x", sha256.Sum256(archive)), Size: int64(len(archive)), Expires: time.Now().Unix() + 600}
	a.feedTest = &feedFixture{
		latest: func(context.Context) (releasefeed.Release, error) { return v, nil },
		src: packageSource{native: func(_ context.Context, id uint64, dst, sum string) error {
			if id != 3864250492 || sum != v.Digest {
				return releasefeed.ErrInvalid
			}
			if corrupt {
				return os.WriteFile(dst, []byte("bad"), 0600)
			}
			return os.WriteFile(dst, archive, 0600)
		}},
	}
}

func UsePreviewFixture(a *App, base, version string, archive []byte) {
	UseSignedFixture(a, base, archive, false)
	a.feedTest.preview = func(context.Context) (releasefeed.Release, error) {
		v, _ := a.feedTest.latest(context.Background())
		v.Product = releasefeed.Preview
		v.Version = version
		return v, nil
	}
}
