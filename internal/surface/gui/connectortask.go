//go:build windows || cgo

package gui

import (
	"context"
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// watchConnector shows RSC's own download, on its first use, as a background task the
// player can stop (16 §2.16).
func (s *API) watchConnector(stop func()) (step func(done, total int64), end func(error)) {
	id := s.beginSelf(view.TaskRSC, "", func() error { stop(); return nil })
	step = func(done, total int64) {
		s.tasks.Update(id, func(t *app.Task) {
			t.Phase, t.Frac = view.SizeText(done), 0
			if total > 0 {
				t.Phase, t.Frac = view.Tf("%s of %s", view.SizeText(done), view.SizeText(total)), float64(done)/float64(total)
			}
		})
	}
	return step, func(err error) {
		switch {
		case errors.Is(err, context.Canceled):
			s.tasks.Finish(id, app.TaskStopped, "")
		case err != nil:
			s.tasks.Update(id, func(t *app.Task) {
				t.Detail = err.Error()
				var d *app.ConnectorDownloadError
				if errors.As(err, &d) && d.ManualURL != "" {
					t.Detail = d.ManualURL + "\n" + t.Detail
				}
			})
			s.tasks.Finish(id, app.TaskFailed, view.RSCError(err))
		default:
			s.endSelf(id, nil, "")
		}
	}
}
