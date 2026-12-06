package feedback

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"
)

func TestDeliveryRetainsKeyAndBytesOnTransportFailure(t *testing.T) {
	u, _ := officialDelivery("https://feedback.zixianz.com/report")
	snapshot := deliverySnapshot{id: "fixture-id", body: []byte(`{"title":"fixture"}`)}
	r := deliveryRequest{endpoint: u, agent: "RimArcho/test", snapshot: snapshot}
	attempts := 0
	check := func(req *http.Request) {
		t.Helper()
		attempts++
		data, err := io.ReadAll(req.Body)
		if err != nil || string(data) != string(snapshot.body) || req.Header.Get("Idempotency-Key") != snapshot.id ||
			req.Method != http.MethodPost || req.URL.Path != "/report/v2" || req.GetBody != nil {
			t.Fatalf("wrong request body, identity or path: %v", req.URL)
		}
	}
	res, err := r.attempt(context.Background(), func(req *http.Request) (*http.Response, error) {
		check(req)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{"))}, nil
	}, func(ctx context.Context) (deliveryResponse, error) {
		return r.roundTrip(ctx, func(req *http.Request) (*http.Response, error) {
			check(req)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(
				`{"issues":[{"number":41,"url":"https://github.invalid/fixture/41","token":"fixture-reply"}]}`))}, nil
		}, time.Second)
	})
	if err != nil || len(res.Issues) != 1 || res.Issues[0].Number != 41 || attempts != 2 {
		t.Fatalf("got %+v, %v, %d attempts", res, err, attempts)
	}
}

func TestDeliveryDoesNotFallbackOnReplyOrCertificateError(t *testing.T) {
	u, _ := officialDelivery("https://feedback.zixianz.com/report")
	r := deliveryRequest{endpoint: u, snapshot: deliverySnapshot{body: []byte("{}")}}
	for _, status := range []int{202, 400, 409, 429, 503} {
		res, err := r.attempt(context.Background(), func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"error":"fixture"}`))}, nil
		}, func(context.Context) (deliveryResponse, error) {
			t.Fatal("fallback on an HTTP outcome")
			return deliveryResponse{}, nil
		})
		if err != nil || res.status != status {
			t.Fatalf("got %d, %v", res.status, err)
		}
	}
	_, err := r.attempt(context.Background(), func(*http.Request) (*http.Response, error) {
		return nil, x509.UnknownAuthorityError{}
	}, func(context.Context) (deliveryResponse, error) {
		t.Fatal("fallback on a certificate error")
		return deliveryResponse{}, nil
	})
	var cert x509.UnknownAuthorityError
	if !errors.As(err, &cert) {
		t.Fatalf("wrong error: %v", err)
	}
}

func TestDeliveryKeepsThePendingDraftSnapshot(t *testing.T) {
	ctx := WithDeliveryIntent(context.Background(), t.Name())
	key, initial, err := pendingDelivery(ctx, []byte("first attachment"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { finishDelivery(key, initial.id) })
	_, retry, err := pendingDelivery(ctx, []byte("attachment changed in background"))
	if err != nil || retry.id != initial.id || string(retry.body) != "first attachment" {
		t.Fatalf("changed pending delivery: %+v %v", retry, err)
	}
}

func TestDeliveryHTTP3WithCertificateVerifiedOnLoopback(t *testing.T) {
	// Synthetic TLS identity and server; no real host or test home.
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(tlsServer.Close)
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http3.Server{TLSConfig: tlsServer.TLS.Clone(), Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil || string(b) != "{}" || r.ProtoMajor != 3 || r.Method != http.MethodPost ||
			r.Header.Get("Idempotency-Key") != "native-h3" || r.URL.Path != "/report/v2" {
			http.Error(w, "unexpected request", 400)
			return
		}
		w.Write([]byte(`{"issues":[{"number":51,"url":"https://github.invalid/fixture/51","token":"fixture"}]}`))
	})}
	done := make(chan error, 1)
	go func() { done <- server.Serve(conn) }()
	t.Cleanup(func() { _ = server.Close(); _ = conn.Close(); <-done })
	pool := x509.NewCertPool()
	pool.AddCert(tlsServer.Certificate())
	tr := h3Direct("127.0.0.1", "", nil)
	tr.TLSClientConfig.RootCAs = pool
	defer tr.Close()
	u := &url.URL{Scheme: "https", Host: conn.LocalAddr().String(), Path: "/report/v2"}
	r := deliveryRequest{endpoint: u, agent: "RimArcho/test", snapshot: deliverySnapshot{id: "native-h3", body: []byte("{}")}}
	result, err := r.roundTrip(context.Background(), strictClient(tr).Do, 4*time.Second)
	if err != nil || len(result.Issues) != 1 || result.Issues[0].Number != 51 {
		t.Fatalf("HTTP/3 delivery got %+v, %v", result, err)
	}
}
