package looks

import (
	"context"
	"path"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/menubg"
)

// The game's own textures (21 §2): for the content paths the plan's Mods supply, what the
// game (Core or a DLC) has at the same path. They are no provider: the load order and the
// choices never name them; they are shown to compare with.

// contentKey is a file's content path: lower case, without its extension.
func (f *File) contentKey() string {
	return strings.ToLower(strings.TrimSuffix(f.Tex, path.Ext(f.Tex)))
}

// ReadGame finds the game's textures at the index's paths and keeps them with it. The
// game's archives are only read; one that cannot be read is Game().Problem, not an error.
func (idx *Index) ReadGame(ctx context.Context, gameRoot string) error {
	want := map[string]bool{}
	for _, l := range idx.Looks {
		for _, p := range l.Providers {
			for _, f := range p.Slots {
				want[f.contentKey()] = true
			}
		}
	}
	g, err := menubg.ReadGameTextures(ctx, gameRoot, func(key string) bool { return want[key] })
	if err == nil {
		idx.game.Store(g)
	}
	return err
}

// Game is what ReadGame kept; nil before it.
func (idx *Index) Game() *menubg.GameTextures { return idx.game.Load() }

// GameCurrent: ReadGame ran and the game's archives are still the ones it read.
func (idx *Index) GameCurrent(gameRoot string) bool {
	g := idx.game.Load()
	return g != nil && g.Stamp == menubg.TextureStamp(gameRoot)
}

// GameTexture is the game's own texture that slot of l replaces; nil when it has none there.
func (idx *Index) GameTexture(l *Look, slot string) *menubg.Texture {
	g := idx.game.Load()
	if g == nil {
		return nil
	}
	for _, p := range l.Providers {
		if f := p.Slots[slot]; f != nil {
			return g.ByKey[f.contentKey()]
		}
	}
	return nil
}
