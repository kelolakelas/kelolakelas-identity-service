package email

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestResendLocalApplicationEmails(t *testing.T) {
	var count atomic.Int32
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.Method != "POST" || r.URL.Path != "/emails" || r.Header.Get("Authorization") != "Bearer dummy-fixture-key" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			From    string
			To      []string
			Subject string
			Html    string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.From != "fixture@example.test" || len(body.To) != 1 || body.To[0] != "parent@example.test" || body.Subject == "" || body.Html == "" {
			t.Errorf("invalid fixture payload: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"fixture-message"}`))
	}))
	defer sink.Close()
	svc, err := NewResendEmailServiceWithEndpoint("dummy-fixture-key", "fixture@example.test", "https://app.example.test", sink.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SendInvitationEmail("parent@example.test", "fixture-token", "Fixture Tenant"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SendPasswordResetEmail("parent@example.test", "fixture-token"); err != nil {
		t.Fatal(err)
	}
	if count.Load() != 2 {
		t.Fatalf("measured sends=%d", count.Load())
	}
}

func TestResendRejectsRedirectAndKeepsDefaults(t *testing.T) {
	var leaks atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaks.Add(1) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", target.URL)
		w.WriteHeader(307)
	}))
	defer redirect.Close()
	svc, err := NewResendEmailServiceWithEndpoint("dummy-fixture-key", "fixture@example.test", "https://app.example.test", redirect.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SendPasswordResetEmail("parent@example.test", "fixture-token"); err == nil {
		t.Fatal("redirect accepted")
	}
	if leaks.Load() != 0 {
		t.Fatal("redirect leaked request")
	}
	t.Setenv("RESEND_BASE_URL", target.URL)
	prod := NewResendEmailService("dummy-fixture-key", "fixture@example.test", "").(*ResendEmailService)
	if prod.client.BaseURL.String() != "https://api.resend.com/" {
		t.Fatal("default endpoint changed")
	}
}
