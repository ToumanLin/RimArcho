//go:build windows || cgo

package gui

import (
	"bytes"
	"context"
	"encoding"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Everything the window receives from Go, method replies (replyTransport) and events
// (API.send), passes through Reply, so a nil slice reaches the page as [] and never as
// null (16 §8.2). The page's code may then call .map, .filter or .length on any list.
// TestArchGUIReplies keeps replies and events on this path.

// Reply returns v with every nil slice inside it (struct fields, pointers, map values,
// interfaces, elements) replaced by an empty one. v itself is never changed: the parts
// that change are copied, so a cached view model can be passed in. Byte slices, which
// JSON writes as strings, and values that marshal themselves are left as they are; so
// are nil maps and nil pointers, which the page reads as "none".
func Reply(v any) any {
	if v == nil {
		return nil
	}
	out, changed := fillSlices(reflect.ValueOf(v))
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
	sliceTypes    sync.Map // reflect.Type → bool: holdsSlice's answers
)

// holdsSlice tells whether a value of type t can contain a slice Reply would fill.
func holdsSlice(t reflect.Type) bool {
	if v, ok := sliceTypes.Load(t); ok {
		return v.(bool)
	}
	sliceTypes.Store(t, true) // a recursive type asks again while being worked out
	r := holdsSliceUncached(t)
	sliceTypes.Store(t, r)
	return r
}

func holdsSliceUncached(t reflect.Type) bool {
	if t.Implements(jsonMarshaler) || t.Implements(textMarshaler) {
		return false
	}
	switch t.Kind() {
	case reflect.Slice:
		return t.Elem().Kind() != reflect.Uint8
	case reflect.Array, reflect.Pointer, reflect.Map:
		return holdsSlice(t.Elem())
	case reflect.Interface:
		return true
	case reflect.Struct:
		for i := range t.NumField() {
			if f := t.Field(i); jsonField(f) && holdsSlice(f.Type) {
				return true
			}
		}
	}
	return false
}

// jsonField: encoding/json writes the field (exported, or an embedded struct whose
// exported fields it promotes) and Reply can set it on a copy.
func jsonField(f reflect.StructField) bool {
	return f.IsExported() && f.Tag.Get("json") != "-"
}

// fillSlices returns v with its nil slices filled, and whether anything changed.
func fillSlices(v reflect.Value) (reflect.Value, bool) {
	if !v.IsValid() || !holdsSlice(v.Type()) {
		return v, false
	}
	t := v.Type()
	switch v.Kind() {
	case reflect.Slice:
		if v.IsNil() {
			return reflect.MakeSlice(t, 0, 0), true
		}
		var out reflect.Value
		for i := range v.Len() {
			e, changed := fillSlices(v.Index(i))
			if !changed {
				continue
			}
			if !out.IsValid() {
				out = reflect.MakeSlice(t, v.Len(), v.Len())
				reflect.Copy(out, v)
			}
			out.Index(i).Set(e)
		}
		return out, out.IsValid()
	case reflect.Array:
		var out reflect.Value
		for i := range v.Len() {
			e, changed := fillSlices(v.Index(i))
			if !changed {
				continue
			}
			if !out.IsValid() {
				out = reflect.New(t).Elem()
				out.Set(v)
			}
			out.Index(i).Set(e)
		}
		return out, out.IsValid()
	case reflect.Pointer:
		if v.IsNil() {
			return v, false
		}
		e, changed := fillSlices(v.Elem())
		if !changed {
			return v, false
		}
		p := reflect.New(t.Elem())
		p.Elem().Set(e)
		return p, true
	case reflect.Interface:
		if v.IsNil() {
			return v, false
		}
		e, changed := fillSlices(v.Elem())
		if !changed {
			return v, false
		}
		out := reflect.New(t).Elem()
		out.Set(e)
		return out, true
	case reflect.Map:
		if v.IsNil() {
			return v, false
		}
		var out reflect.Value
		it := v.MapRange()
		for it.Next() {
			e, changed := fillSlices(it.Value())
			if !changed {
				continue
			}
			if !out.IsValid() {
				out = reflect.MakeMapWithSize(t, v.Len())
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
		for i := range t.NumField() {
			if !jsonField(t.Field(i)) {
				continue
			}
			e, changed := fillSlices(v.Field(i))
			if !changed {
				continue
			}
			if !out.IsValid() {
				out = reflect.New(t).Elem()
				out.Set(v)
			}
			out.Field(i).Set(e)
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
	if c.total != total || c.size+len(b) > replyMaxBody {
		t.chunks.Delete(id)
		replyError(rw, errors.New("inconsistent or oversized chunks"))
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
	window, _ := strconv.Atoi(r.Header.Get("x-wails-window-id"))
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
