//go:build windows || cgo

package gui

import (
	"bytes"
	"context"
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/view"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Everything the window receives from Go, method replies (replyTransport) and events
// (API.send), passes through Reply, so a nil slice reaches the page as [] and never as
// null (16 §8.2). The page's code may then call .map, .filter or .length on any list.
// TestArchGUIReplies keeps replies and events on this path.

// Reply returns v with every nil slice inside it (struct fields, pointers, map values,
// interfaces, elements) replaced by an empty one. v itself is never changed: the parts
// that change are copied, so a cached view model can be passed in. Left as they are: byte
// slices (JSON strings), values that marshal themselves, nil maps and nil pointers (the
// page reads them as "none"), and nil slices in omitempty fields, which JSON drops anyway.
// Fields of embedded exported structs are filled like their own; those of unexported
// embedded structs are not (Reply cannot set them on a copy).
func Reply(v any) any {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	p := planFor(rv.Type())
	if p == nil {
		return v
	}
	out, changed := p.fill(rv)
	if !changed {
		return v
	}
	return out.Interface()
}

// ReplyJSON is json.Marshal of Reply(v): the bytes the window receives for v.
func ReplyJSON(v any) ([]byte, error) { return json.Marshal(Reply(v)) }

var (
	jsonMarshaler = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
	plans         sync.Map   // reflect.Type → *fillPlan, nil when the type holds no slice to fill
	plansMu       sync.Mutex // serialises building plans
)

// planStored, set by a test, sees each plan as it is stored.
var planStored func(*fillPlan)

// fillPlan says, once per type, where its values can hold a slice to fill, so walking a
// reply follows pointers to plans and never looks a type up per value (16 §10: a Mod
// library reply of 1,354 rows is walked on every read).
type fillPlan struct {
	kind    reflect.Kind
	elem    *fillPlan // slice, array, pointer and map elements; nil: nothing to fill there
	fields  []fieldPlan
	slice   bool // a slice (not of bytes): nil is filled
	dynamic bool // an interface: the plan of the value inside
}

type fieldPlan struct {
	index     int
	omitEmpty bool
	plan      *fillPlan
}

// planFor returns t's plan, nil when no value of t holds a slice to fill.
func planFor(t reflect.Type) *fillPlan {
	if p, ok := plans.Load(t); ok {
		return p.(*fillPlan)
	}
	plansMu.Lock()
	defer plansMu.Unlock()
	building := map[reflect.Type]*fillPlan{}
	buildPlan(t, building)
	useful := map[*fillPlan]bool{}
	for _, bp := range building {
		useful[bp] = bp.useful(map[*fillPlan]bool{})
	}
	ok := func(p *fillPlan) bool { // a plan from an earlier build is already pruned
		if u, seen := useful[p]; seen {
			return u
		}
		return p != nil
	}
	// Trim every new plan before storing any: a stored plan is read without the lock (a
	// reply walking it while this build goes on), so it is never changed afterwards.
	for bt, bp := range building { // drop the parts that can fill nothing
		if bp == nil || !useful[bp] {
			building[bt] = nil
			continue
		}
		if !ok(bp.elem) {
			bp.elem = nil
		}
		bp.fields = slices.DeleteFunc(bp.fields, func(f fieldPlan) bool { return !ok(f.plan) })
	}
	for bt, bp := range building {
		plans.LoadOrStore(bt, bp)
		if planStored != nil {
			planStored(bp)
		}
	}
	p, _ := plans.Load(t)
	return p.(*fillPlan)
}

func buildPlan(t reflect.Type, building map[reflect.Type]*fillPlan) *fillPlan {
	if p, ok := plans.Load(t); ok {
		return p.(*fillPlan)
	}
	if p, ok := building[t]; ok {
		return p // a recursive type: the plan being built
	}
	if t.Implements(jsonMarshaler) || t.Implements(textMarshaler) {
		building[t] = nil
		return nil
	}
	p := &fillPlan{kind: t.Kind()}
	building[t] = p
	switch t.Kind() {
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			building[t] = nil
			return nil
		}
		p.slice = true
		p.elem = buildPlan(t.Elem(), building)
	case reflect.Array, reflect.Pointer, reflect.Map:
		p.elem = buildPlan(t.Elem(), building)
	case reflect.Interface:
		p.dynamic = true
	case reflect.Struct:
		for i := range t.NumField() {
			f := t.Field(i)
			name, opts, comma := strings.Cut(f.Tag.Get("json"), ",")
			if !f.IsExported() || (name == "-" && !comma) { // `json:"-,"` is a field named "-"
				continue
			}
			if fp := buildPlan(f.Type, building); fp != nil {
				p.fields = append(p.fields, fieldPlan{index: i, omitEmpty: hasOpt(opts, "omitempty"), plan: fp})
			}
		}
	default:
		building[t] = nil
		return nil
	}
	return p
}

func hasOpt(opts, want string) bool {
	for o := range strings.SplitSeq(opts, ",") {
		if o == want {
			return true
		}
	}
	return false
}

// useful: the plan can fill something (recursive plans built before their parts were
// known are pruned here).
func (p *fillPlan) useful(seen map[*fillPlan]bool) bool {
	if p == nil {
		return false
	}
	if p.slice || p.dynamic || seen[p] {
		return true // seen: a recursive type, kept to be safe
	}
	seen[p] = true
	if p.elem != nil && p.elem.useful(seen) {
		return true
	}
	for _, f := range p.fields {
		if f.plan.useful(seen) {
			return true
		}
	}
	return false
}

// fill returns v with its nil slices filled, and whether anything changed.
func (p *fillPlan) fill(v reflect.Value) (reflect.Value, bool) {
	switch p.kind {
	case reflect.Slice:
		if v.IsNil() {
			return reflect.MakeSlice(v.Type(), 0, 0), true
		}
		if p.elem == nil {
			return v, false
		}
		var out reflect.Value
		for i := range v.Len() {
			e, changed := p.elem.fill(v.Index(i))
			if !changed {
				continue
			}
			if !out.IsValid() {
				out = reflect.MakeSlice(v.Type(), v.Len(), v.Len())
				reflect.Copy(out, v)
			}
			out.Index(i).Set(e)
		}
		return out, out.IsValid()
	case reflect.Array:
		if p.elem == nil {
			return v, false
		}
		var out reflect.Value
		for i := range v.Len() {
			e, changed := p.elem.fill(v.Index(i))
			if !changed {
				continue
			}
			if !out.IsValid() {
				out = reflect.New(v.Type()).Elem()
				out.Set(v)
			}
			out.Index(i).Set(e)
		}
		return out, out.IsValid()
	case reflect.Pointer:
		if v.IsNil() || p.elem == nil {
			return v, false
		}
		e, changed := p.elem.fill(v.Elem())
		if !changed {
			return v, false
		}
		n := reflect.New(v.Type().Elem())
		n.Elem().Set(e)
		return n, true
	case reflect.Interface:
		if v.IsNil() {
			return v, false
		}
		inner := v.Elem()
		ip := planFor(inner.Type())
		if ip == nil {
			return v, false
		}
		e, changed := ip.fill(inner)
		if !changed {
			return v, false
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(e)
		return out, true
	case reflect.Map:
		if v.IsNil() || p.elem == nil {
			return v, false
		}
		var out reflect.Value
		it := v.MapRange()
		for it.Next() {
			e, changed := p.elem.fill(it.Value())
			if !changed {
				continue
			}
			if !out.IsValid() {
				out = reflect.MakeMapWithSize(v.Type(), v.Len())
				all := v.MapRange()
				for all.Next() {
					out.SetMapIndex(all.Key(), all.Value())
				}
			}
			out.SetMapIndex(it.Key(), e)
		}
		return out, out.IsValid()
	case reflect.Struct:
		var out reflect.Value
		for _, f := range p.fields {
			fv := v.Field(f.index)
			if f.omitEmpty && f.plan.slice && fv.IsNil() {
				continue // JSON drops it either way
			}
			e, changed := f.plan.fill(fv)
			if !changed {
				continue
			}
			if !out.IsValid() {
				out = reflect.New(v.Type()).Elem()
				out.Set(v)
			}
			out.Field(f.index).Set(e)
		}
		return out, out.IsValid()
	}
	return v, false
}

// replyTransport is Wails' HTTP transport with the replies to runtime calls encoded
// through Reply. Wails marshals a bound method's result inside its transport with no
// hook, so this one serves /wails/runtime itself, chunked requests included (the page's
// runtime splits bodies over about 2 MB for WebView2), and leaves everything else (start,
// stop, assets) to the embedded transport.
type replyTransport struct {
	*application.HTTPTransport
	handle func(context.Context, *application.RuntimeRequest) (any, error) // the message processor's
	chunks sync.Map                                                        // chunk id → *replyChunks
}

func newReplyTransport() *replyTransport {
	return &replyTransport{HTTPTransport: application.NewHTTPTransport()}
}

func (t *replyTransport) Start(ctx context.Context, mp *application.MessageProcessor) error {
	t.handle = mp.HandleRuntimeCallWithIDs
	return t.HTTPTransport.Start(ctx, mp)
}

func (t *replyTransport) Handler() func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/wails/runtime" {
				next.ServeHTTP(rw, r)
				return
			}
			body, ok := t.body(rw, r)
			if ok {
				t.call(rw, r, body)
			}
		})
	}
}

// Wails' request limits and headers (pkg/application/transport_http.go).
const (
	replyMaxBody   = 64 << 20
	replyMaxChunk  = 1 << 20
	replyMaxChunks = 1024
	replyChunkTTL  = 30 * time.Second
)

type replyChunks struct {
	mu    sync.Mutex
	parts map[int][]byte
	total int
	size  int
	at    time.Time
}

// body reads the request's body; for a chunk it stores the piece and reports false
// (answering 200) until the last piece has arrived.
func (t *replyTransport) body(rw http.ResponseWriter, r *http.Request) ([]byte, bool) {
	id := r.Header.Get("x-wails-chunk-id")
	limit := int64(replyMaxBody)
	if id != "" {
		limit = replyMaxChunk
	}
	b, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, limit))
	if err != nil {
		if size := (*http.MaxBytesError)(nil); errors.As(err, &size) { // as Wails answers a whole body; a chunk too
			http.Error(rw, "runtime request body exceeds "+strconv.FormatInt(size.Limit>>20, 10)+" MiB", http.StatusRequestEntityTooLarge)
			return nil, false
		}
		replyError(rw, err)
		return nil, false
	}
	if id == "" {
		return b, true
	}
	total, err1 := strconv.Atoi(r.Header.Get("x-wails-chunk-total"))
	index, err2 := strconv.Atoi(r.Header.Get("x-wails-chunk-index"))
	if err1 != nil || err2 != nil || total <= 0 || total > replyMaxChunks || index < 0 || index >= total {
		replyError(rw, errors.New("invalid chunk headers"))
		return nil, false
	}
	now := time.Now()
	t.chunks.Range(func(k, v any) bool { // drop uploads the page abandoned
		if c := v.(*replyChunks); now.Sub(c.at) > replyChunkTTL {
			t.chunks.Delete(k)
		}
		return true
	})
	v, _ := t.chunks.LoadOrStore(id, &replyChunks{parts: map[int][]byte{}, total: total, at: now})
	c := v.(*replyChunks)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.size+len(b) > replyMaxBody {
		t.chunks.Delete(id)
		http.Error(rw, "runtime request body exceeds "+strconv.Itoa(replyMaxBody>>20)+" MiB", http.StatusRequestEntityTooLarge)
		return nil, false
	}
	if c.total != total {
		t.chunks.Delete(id)
		replyError(rw, errors.New("inconsistent chunk total"))
		return nil, false
	}
	c.parts[index] = b
	c.size += len(b)
	if len(c.parts) < c.total {
		rw.WriteHeader(http.StatusOK)
		return nil, false
	}
	t.chunks.Delete(id)
	var all bytes.Buffer
	for i := range c.total {
		all.Write(c.parts[i])
	}
	return all.Bytes(), true
}

func (t *replyTransport) call(rw http.ResponseWriter, r *http.Request, body []byte) {
	var req struct {
		Object *int              `json:"object"`
		Method *int              `json:"method"`
		Args   *application.Args `json:"args"`
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			replyError(rw, err)
			return
		}
	} else { // WebKitGTK may send the call as query parameters
		q := r.URL.Query()
		if n, err := strconv.Atoi(q.Get("object")); err == nil {
			req.Object = &n
		}
		if n, err := strconv.Atoi(q.Get("method")); err == nil {
			req.Method = &n
		}
		if a := q.Get("args"); a != "" {
			req.Args = &application.Args{}
			_ = req.Args.UnmarshalJSON([]byte(a))
		}
	}
	if req.Args == nil {
		req.Args = &application.Args{} // Wails' own transport never passes nil: its logging reads it
	}
	if req.Object == nil || req.Method == nil {
		replyError(rw, errors.New("missing object or method"))
		return
	}
	window := 0
	if h := r.Header.Get("x-wails-window-id"); h != "" {
		n, err := strconv.Atoi(h)
		if err != nil {
			replyError(rw, fmt.Errorf("error decoding windowId value: %w", err))
			return
		}
		window = n
	}
	resp, err := t.handle(r.Context(), &application.RuntimeRequest{
		Object: *req.Object, Method: *req.Method, Args: req.Args,
		WebviewWindowID: uint32(window), WebviewWindowName: r.Header.Get("x-wails-window-name"),
		ClientID: r.Header.Get("x-wails-client-id"),
	})
	if err != nil {
		replyError(rw, err)
		return
	}
	if s, ok := resp.(string); ok {
		rw.Header().Set("Content-Type", "text/plain")
		_, _ = rw.Write([]byte(s))
		return
	}
	out := []byte("{}")
	if resp != nil {
		if out, err = ReplyJSON(resp); err != nil {
			replyError(rw, err)
			return
		}
	}
	rw.Header().Set("Content-Type", "application/json")
	_, _ = rw.Write(out)
}

// replyError answers as Wails does: a call error as JSON, anything else as text, 422.
func replyError(rw http.ResponseWriter, err error) {
	var cerr *application.CallError
	if errors.As(err, &cerr) {
		// The one place every call's error passes: a page's own handler shows it as it is.
		if text := view.ErrorText(cerr.Message); text != cerr.Message {
			said := *cerr
			said.Message, cerr = text, &said
		}
		if b, jerr := json.Marshal(cerr); jerr == nil {
			rw.Header().Set("Content-Type", "application/json")
			rw.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = rw.Write(b)
			return
		}
	}
	rw.Header().Set("Content-Type", "text/plain")
	rw.WriteHeader(http.StatusUnprocessableEntity)
	_, _ = rw.Write([]byte(err.Error()))
}
