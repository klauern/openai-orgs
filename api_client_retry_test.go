package openaiorgs

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
)

func retryTestClient(serverURL string) *Client {
	c := NewClient(serverURL, "")
	c.client.SetRetryCount(2).SetRetryWaitTime(time.Millisecond).SetRetryMaxWaitTime(time.Millisecond)
	return c
}

func TestSafeMethodRetriesStatusResponses(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var count atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if count.Add(1) < 3 {
					w.WriteHeader(status)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"data":[]}`))
			}))
			defer srv.Close()

			if _, err := Get[map[string]any](retryTestClient(srv.URL).client, "/", nil); err != nil {
				t.Fatalf("GET after transient %d responses: %v", status, err)
			}
			if got := count.Load(); got != 3 {
				t.Fatalf("GET request count = %d, want 3", got)
			}
		})
	}
}

func TestHEADRetriesTransientStatusResponses(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if count.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()

	resp, err := retryTestClient(srv.URL).client.R().Head("/")
	if err != nil {
		t.Fatalf("HEAD after transient responses: %v", err)
	}
	if resp.StatusCode() != http.StatusOK {
		t.Fatalf("HEAD status = %d, want %d", resp.StatusCode(), http.StatusOK)
	}
	if got := count.Load(); got != 3 {
		t.Fatalf("HEAD request count = %d, want 3", got)
	}
}

func TestSetRetryCountZeroDisablesRetries(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		count.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	client := retryTestClient(srv.URL)
	client.SetRetryCount(0)
	if _, err := Get[map[string]any](client.client, "/", nil); err == nil {
		t.Fatal("expected server error")
	}
	if got := count.Load(); got != 1 {
		t.Fatalf("request count = %d, want 1", got)
	}
}

func TestUnsafeMethodsAreNotRetried(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			var count atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				count.Add(1)
				w.WriteHeader(http.StatusInternalServerError)
			}))
			defer srv.Close()
			client := retryTestClient(srv.URL)
			if method == http.MethodPost {
				_, _ = Post[map[string]any](client.client, "/", map[string]string{"x": "y"})
			} else {
				_ = Delete(client.client, "/")
			}
			if got := count.Load(); got != 1 {
				t.Fatalf("%s request count = %d, want 1", method, got)
			}
		})
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestGETDoesNotRetryWrappedCertificateVerificationFailure(t *testing.T) {
	var count atomic.Int32
	client := retryTestClient("https://example.invalid")
	client.client.GetClient().Transport = roundTripperFunc(func(_ *http.Request) (*http.Response, error) {
		count.Add(1)
		return nil, fmt.Errorf("transport wrapper: %w", &tls.CertificateVerificationError{Err: errors.New("untrusted certificate")})
	})

	_, err := Get[map[string]any](client.client, "/", nil)
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); !ok {
		t.Fatalf("expected certificate verification failure, got %v", err)
	}
	if got := count.Load(); got != 1 {
		t.Fatalf("GET request count = %d, want 1", got)
	}
}

func TestGETRetriesTransportErrorsButPOSTDoesNot(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			var count atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if count.Add(1) == 1 {
					hijacker, ok := w.(http.Hijacker)
					if !ok {
						t.Error("server ResponseWriter does not support hijacking")
						return
					}
					conn, _, err := hijacker.Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					_ = conn.Close()
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"data":[]}`))
			}))
			defer srv.Close()
			client := retryTestClient(srv.URL)
			if method == http.MethodGet {
				if _, err := Get[map[string]any](client.client, "/", nil); err != nil {
					t.Fatalf("GET: %v", err)
				}
				if got := count.Load(); got != 2 {
					t.Fatalf("GET request count = %d, want 2", got)
				}
			} else {
				var err error
				if method == http.MethodPost {
					_, err = Post[map[string]any](client.client, "/", map[string]string{"x": "y"})
				} else {
					err = Delete(client.client, "/")
				}
				if err == nil {
					t.Fatalf("%s after dropped connection: expected error", method)
				}
				if got := count.Load(); got != 1 {
					t.Fatalf("%s request count = %d, want 1", method, got)
				}
			}
		})
	}
}

func TestGETRetryHonorsCancellationAndTimeout(t *testing.T) {
	t.Run("cancellation", func(t *testing.T) {
		var count atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			count.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()
		client := retryTestClient(srv.URL)
		client.client.SetRetryWaitTime(time.Second).SetRetryMaxWaitTime(time.Second)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		client.SetRequestContext(ctx)
		// Cancel after the response is classified for retry, not while it is in flight.
		client.client.AddRetryHook(func(resp *resty.Response, _ error) {
			if resp.StatusCode() == http.StatusServiceUnavailable {
				cancel()
			}
		})
		done := make(chan error, 1)
		go func() {
			_, err := client.client.R().ExpectContentType("application/json").
				Get("/")
			done <- err
		}()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("GET error = %v, want context.Canceled", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("request did not stop after cancellation")
		}
		if got := count.Load(); got != 1 {
			t.Fatalf("request count = %d, want 1", got)
		}
	})

	t.Run("client timeout", func(t *testing.T) {
		var count atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			count.Add(1)
			time.Sleep(100 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[]}`))
		}))
		defer srv.Close()
		client := retryTestClient(srv.URL)
		client.client.SetTimeout(20 * time.Millisecond)
		if _, err := Get[map[string]any](client.client, "/", nil); err == nil {
			t.Fatal("expected HTTP client timeout")
		}
		if got := count.Load(); got != 3 {
			t.Fatalf("request count = %d, want 3 (bounded retries)", got)
		}
	})
}
