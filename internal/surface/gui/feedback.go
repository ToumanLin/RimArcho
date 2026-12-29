//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// feedbackState keeps the attachments read last, so typing only composes (16 §2.14 Feedback),
// and the open feature requests read this visit, for the similar ones as the player types.
type feedbackState struct {
	mu       sync.Mutex
	at       *view.FeedbackAttach
	requests []view.FeedbackRequest
	readAt   time.Time
	retries  map[string]view.SuspectRetry
}

// feedbackNeeds is Can it run as last built, without building it: the problems attachment and
// the diagnoses to pick from need it, and nothing on the Feedback page should start a check.
func (s *API) feedbackNeeds() *view.Needs {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, _ := s.cachedNeedsLocked(); c != nil {
		return c.n
	}
	return nil
}

// readFeedbackAttach reads what goes with a report under the options. It shares the game
// log's reader: the Game log section is that page's error groups.
func (s *API) readFeedbackAttach(o view.FeedbackOptions) (*view.FeedbackAttach, error) {
	s.logRead.mu.Lock()
	defer s.logRead.mu.Unlock()
	defer s.free.soon()
	var r *app.App
	var st *app.LoadoutState
	if lr, err := s.logSession(); err == nil {
		r = lr
		st, _ = r.Loadout() // no game yet: only the basic lines
	} else {
		dr, err := s.detachedReader()
		if err != nil {
			return nil, err
		}
		defer dr.Close()
		r = dr
	}
	return view.FeedbackAttachments(r, st, o, s.feedbackNeeds()), nil
}

// FeedbackAttach reads what can go with the problem shown (its template's attachments and the
// ticked ones) and keeps it for FeedbackCompose.
func (s *API) FeedbackAttach(p view.FeedbackProblem) (*view.FeedbackAttach, error) {
	at, err := s.readFeedbackAttach(p.Options())
	if err != nil {
		return nil, err
	}
	s.feedback.mu.Lock()
	s.feedback.at = at
	s.feedback.mu.Unlock()
	return at, nil
}

// FeedbackTemplates are the report kinds with their questions, in the player's language.
func (s *API) FeedbackTemplates() []view.FeedbackTemplate { return view.FeedbackTemplates() }

// FeedbackChoices are the diagnoses and Mods "Which diagnosis" and "which Mod" offer.
func (s *API) FeedbackChoices() view.FeedbackChoices {
	st, _ := s.a.Loadout()
	return view.FeedbackChoicesOf(st, s.feedbackNeeds())
}

// SuspectChoices are the Workshop Mods Feedback's "Report a suspicious mod" offers (16 §2.14).
func (s *API) SuspectChoices() (view.SuspectChoices, error) {
	r, err := s.detachedReader()
	if err != nil {
		return view.SuspectChoices{}, err
	}
	defer r.Close()
	st, err := r.Loadout()
	if err != nil {
		return view.SuspectChoices{}, err
	}
	return view.SuspectChoicesOf(st), nil
}

// SuspectPreview is the report of a suspicious Mod before sending (16 §2.14, §4.5): exactly
// what is sent, the note included. mod is a Workshop ID or a reference. Read-only.
func (s *API) SuspectPreview(mod, note string) (*view.SuspectPreview, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return view.BuildSuspect(r, view.SuspectRef(mod), note)
}

// SuspectUpload is separate from report-only sends. Neither the note nor
// the preview nor any credential belongs in the on-disk task record.
func (s *API) SuspectUpload(mod, note, body string) (string, error) {
	return s.startSuspectUpload(view.SuspectRef(mod), note, body, view.SuspectRetry{})
}

func (s *API) startSuspectUpload(ref, note, body string, retry view.SuspectRetry) (string, error) {
	a, err := s.detachedReader()
	if err != nil {
		return "", err
	}
	if !cmds.PlayerSuspectUpload(a) {
		a.Close()
		return "", errors.New(view.T("These files cannot be uploaded. You can still send the report."))
	}
	if retry.Number != 0 && !retry.Available(a.Home) {
		a.Close()
		return "", errors.New(view.T("Nothing to retry"))
	}
	ctx, cancel := context.WithCancel(context.Background())
	id := s.beginSelf(view.TaskSuspectUpload, ref, func() error { cancel(); return nil })
	go func() {
		defer a.Close()
		defer cancel()
		progress := func(done, total int64) {
			if total <= 0 {
				return
			}
			s.tasks.Update(id, func(t *app.Task) {
				t.Frac = float64(done) / float64(total)
				t.Phase = view.SizeText(done) + " / " + view.SizeText(total)
			})
		}
		var err error
		if retry.Number > 0 {
			err = a.RetrySuspectUpload(ctx, retry.Number, progress)
		} else {
			_, err = view.UploadSuspect(ctx, a, ref, note, body, progress)
		}
		if err == nil {
			s.tasks.Finish(id, app.TaskDone, view.T("Report and files sent for review"))
			return
		}
		s.finishSuspectUpload(id, a.Home, retry, err)
	}()
	return id, nil
}

func (s *API) finishSuspectUpload(id, home string, retry view.SuspectRetry, err error) {
	var accepted *app.SuspectUploadError
	if retry.Number == 0 && !errors.As(err, &accepted) && !errors.Is(err, app.ErrSuspectReceipt) {
		if s.tasks.StopAsked(id) {
			s.tasks.Finish(id, app.TaskStopped, view.T("Stopped"))
		} else {
			s.tasks.Finish(id, app.TaskFailed, err.Error())
		}
		return
	}
	reason, next := view.SuspectFailure(home, retry, err)
	if next.Available(home) {
		s.feedback.mu.Lock()
		if s.feedback.retries == nil {
			s.feedback.retries = map[string]view.SuspectRetry{}
		}
		for key, r := range s.feedback.retries {
			if !r.Available(home) {
				delete(s.feedback.retries, key)
			}
		}
		s.feedback.retries[id] = next
		s.feedback.mu.Unlock()
	}
	s.tasks.Finish(id, app.TaskPartial, reason)
}

// SuspectSend sends the report the player saw to the feedback relay; it changes nothing in
// RimArcho.
func (s *API) SuspectSend(mod, note, body string) (*view.SuspectPreview, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return view.SendSuspect(context.Background(), r, view.SuspectRef(mod), note, body)
}

// FeedbackRefNums are the reference numbers a translation fix names (ctrl+\), as the window
// recorded them: the page shows each code's current text beside the player's wording.
func (s *API) FeedbackRefNums(codes []string) []view.RefNum {
	s.mu.Lock()
	defer s.mu.Unlock()
	return view.RefNums(s.a, codes)
}

// FeedbackCompose is the issue's body and link for the problem shown with the attachments
// read last; the page calls it as the player types.
func (s *API) FeedbackCompose(p view.FeedbackProblem) feedback.Result {
	s.feedback.mu.Lock()
	at := s.feedback.at
	s.feedback.mu.Unlock()
	return view.ComposeProblem(p, at)
}

// FeedbackSend files each problem as its own issue (a follow-up as a comment on its report's) through the feedback relay (send, offered
// when FeedbackAttach says send), each with its own attachments read again now. The contact
// goes to the relay only. Issues filed before a failure come back with it.
func (s *API) FeedbackSend(ps []view.FeedbackProblem, contact string) ([]feedback.Sent, error) {
	ats := make([]*view.FeedbackAttach, len(ps))
	for i, p := range ps {
		at, err := s.readFeedbackAttach(p.Options())
		if err != nil {
			return nil, err
		}
		if at.Pending {
			return nil, errors.New(view.T("The game log is still being analysed…"))
		}
		ats[i] = at
	}
	sent, err := view.SendFeedbackProblems(context.Background(), s.a, ps, ats, contact)
	for i, x := range sent {
		if i < len(ps) {
			view.RecordProblemSent(s.a, x, ps[i])
		}
	}
	if sent == nil {
		sent = []feedback.Sent{}
	}
	return sent, err
}

// feedbackRequestsAgain is how long the open feature requests read stand within a visit.
const feedbackRequestsAgain = 10 * time.Minute

// FeedbackSimilar are the open feature requests most like text, read through the relay the
// first time a feature request is written (and again after feedbackRequestsAgain). A relay
// that cannot be reached gives none, quietly.
func (s *API) FeedbackSimilar(text string) []view.FeedbackRequest {
	s.feedback.mu.Lock()
	rs, at := s.feedback.requests, s.feedback.readAt
	s.feedback.mu.Unlock()
	if at.IsZero() || time.Since(at) > feedbackRequestsAgain {
		got, _ := join(&s.flight, "FeedbackRequests", func() ([]view.FeedbackRequest, error) {
			return view.FeedbackRequests(context.Background(), s.a)
		})
		rs = got
		s.feedback.mu.Lock()
		s.feedback.requests, s.feedback.readAt = got, time.Now()
		s.feedback.mu.Unlock()
	}
	out := view.SimilarFeedbackRequests(text, rs)
	if out == nil {
		out = []view.FeedbackRequest{}
	}
	return out
}

// FeedbackPlus gives open feature request n this computer's +1 and returns its new count.
func (s *API) FeedbackPlus(n int) (int, error) {
	c, err := view.PlusFeedbackRequest(context.Background(), s.a, n)
	if err != nil {
		return 0, err
	}
	s.feedback.mu.Lock()
	for i := range s.feedback.requests {
		if s.feedback.requests[i].Number == n {
			s.feedback.requests[i].Plus, s.feedback.requests[i].Given = c, true
		}
	}
	s.feedback.mu.Unlock()
	return c, nil
}

// FeedbackReports is Feedback › My reports as recorded, without asking the relay.
func (s *API) FeedbackReports() view.FeedbackReports { return view.ReadFeedbackReports(s.a) }

// feedbackAgain is how long a relay answer stands: entering Feedback again within it
// shows the recorded replies without asking the relay (16 §8.9).
const feedbackAgain = time.Minute

// FeedbackCheck asks the relay for replies (the Feedback page opened) and updates the
// sidebar's dot. Entries while a check is on its way join it; within feedbackAgain of the
// last one the recorded replies stand.
func (s *API) FeedbackCheck() view.FeedbackReports {
	r, _ := join(&s.flight, "FeedbackCheck", func() (view.FeedbackReports, error) {
		s.mu.Lock()
		recent := !s.feedbackAt.IsZero() && time.Since(s.feedbackAt) < feedbackAgain
		s.mu.Unlock()
		if recent {
			return view.ReadFeedbackReports(s.a), nil
		}
		r := view.CheckFeedbackReplies(context.Background(), s.a)
		s.mu.Lock()
		s.feedbackAt = time.Now()
		s.mu.Unlock()
		return r, nil
	})
	s.send("feedback-replies", map[string]any{"unseen": r.Unseen})
	return r
}

// FeedbackSeen marks the replies shown on the page as seen; the dot goes.
func (s *API) FeedbackSeen() {
	view.SeenFeedbackReplies(s.a)
	s.send("feedback-replies", map[string]any{"unseen": 0})
}

// replyEvery is how often the window asks the relay for replies while it stays open, after the
// start-up check (GitHub #82: anonymous players learn of a reply only from the dot). The
// relay allows 120 status reads an hour per sender; one check reads each open report once.
var replyEvery = 3 * time.Hour

// checkFeedbackReplies is the start-up check (16 §2.14), then one every replyEvery while the
// window is open (16 §2.16.1 A20): quiet; only the dot on the sidebar's Feedback and on My
// reports shows it, and a new verdict on a suspicious Mod report is said once on the status
// line (16 §4.5). Settings › network › check for replies off skips it, checked each time; a
// check the Feedback page made within the hour stands.
func (s *API) checkFeedbackReplies() {
	s.autoWG.Add(1)
	go func() {
		defer s.autoWG.Done()
		s.replyCheck(false)
		timer := time.NewTimer(replyEvery)
		defer timer.Stop()
		for {
			select {
			case <-s.branchCtx.Done():
				return
			case <-timer.C:
				s.replyCheck(true)
				timer.Reset(replyEvery)
			}
		}
	}()
}

// replyCheck is one background check; again: a later one, which a recent check of the page's
// makes unneeded.
func (s *API) replyCheck(again bool) {
	if !view.RepliesOn(s.a) {
		return
	}
	if again {
		s.mu.Lock()
		recent := !s.feedbackAt.IsZero() && time.Since(s.feedbackAt) < time.Hour
		s.mu.Unlock()
		if recent {
			return
		}
	}
	r := view.CheckFeedbackReplies(s.branchCtx, s.a)
	if s.branchCtx.Err() != nil {
		return
	}
	if r.Unseen > 0 {
		s.send("feedback-replies", map[string]any{"unseen": r.Unseen})
	}
	// a new verdict on a suspicious Mod report: once on the status line (16 §4.5)
	for _, n := range view.AnnounceSuspectVerdicts(s.a) {
		s.send("suspect-verdict", n)
	}
}

// Community is RimArcho's public pages for the settings page.
func (s *API) Community() []view.CommunityLink { return view.CommunityLinks() }
