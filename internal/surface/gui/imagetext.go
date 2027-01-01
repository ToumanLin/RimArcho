//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// imageReads is the window's one reading of description images (16 §4.3); a new one ends
// the one before.
type imageReads struct {
	mu     sync.Mutex
	id     uint64
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (r *imageReads) begin() (context.Context, uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.id++
	r.cancel = cancel
	r.wg.Add(1)
	return ctx, r.id
}

func (r *imageReads) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
}

// ImageTexts is what is known of a description's images: only this computer's cache.
func (s *API) ImageTexts(urls []string) (view.ImageTexts, error) {
	r, err := s.detachedReader()
	if err != nil {
		return view.ImageTexts{}, err
	}
	defer r.Close()
	return view.BuildImageTexts(r, urls), nil
}

// ReadImageTexts reads the text of the images, because the player asked. Each result is an
// "image-text" event with the returned number; the last has end set.
func (s *API) ReadImageTexts(urls []string) (uint64, error) {
	r, err := s.detachedReader()
	if err != nil {
		return 0, err
	}
	ctx, id := s.images.begin()
	go func() {
		defer s.images.wg.Done()
		defer r.Close()
		n := 0
		err := r.ReadImageTexts(ctx, urls, func(t app.ImageText) {
			n++
			s.send("image-text", map[string]any{"id": id, "n": n, "text": view.ImageTextOf(t)})
		})
		end := map[string]any{"id": id, "end": true}
		if err != nil && !errors.Is(err, context.Canceled) {
			end["error"] = view.Humanize(nil, err.Error())
		}
		s.send("image-text", end)
	}()
	return id, nil
}

// StopImageTexts ends the reading; what was read stays.
func (s *API) StopImageTexts() { s.images.stop() }

// InstallImageText downloads the reader; the page asked the player first.
func (s *API) InstallImageText() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return settingQueued(s.queueSettingTaskLocked(view.TaskImageText, nil, "")), nil
}

// TranslateOpened says which part of the text was opened, from 0, and the status line.
type TranslateOpened struct {
	Part  int    `json:"part"`
	Parts int    `json:"parts"`
	Said  string `json:"said"`
}

// TranslateText opens Bing Translator in the browser with part (from 0) of text. This click
// is the only thing that sends the text anywhere.
func (s *API) TranslateText(text string, part int) (TranslateOpened, error) {
	parts := view.TranslateParts(text)
	if len(parts) == 0 {
		return TranslateOpened{}, errors.New(view.T("No text to translate"))
	}
	if part < 0 || part >= len(parts) {
		part = 0
	}
	if err := s.OpenURL(view.TranslateURL(parts[part], view.Lang())); err != nil {
		return TranslateOpened{}, err
	}
	return TranslateOpened{Part: part, Parts: len(parts), Said: view.TranslateSaid(part, len(parts))}, nil
}
