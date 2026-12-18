package v1

import (
	"testing"
	"time"
)

func TestSubtitleQuotaFixedWindow(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	q := newSubtitleQuota(2, time.Hour)

	for i := 0; i < 2; i++ {
		if ok, _ := q.allow("user-a", now); !ok {
			t.Fatalf("download %d denied, want allowed", i+1)
		}
	}
	if ok, retry := q.allow("user-a", now); ok {
		t.Fatal("third download should be denied")
	} else if retry <= 0 || retry > time.Hour {
		t.Fatalf("retry after = %v", retry)
	}
	// Another account has its own allowance.
	if ok, _ := q.allow("user-b", now); !ok {
		t.Fatal("separate user should not be affected")
	}
	// Window reset.
	if ok, _ := q.allow("user-a", now.Add(time.Hour)); !ok {
		t.Fatal("window should have reset")
	}
}

func TestSubtitleQuotaSweep(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	q := newSubtitleQuota(2, time.Minute)
	q.allow("a", now)
	q.allow("b", now)
	q.sweep(now.Add(2 * time.Minute))
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.entries) != 0 {
		t.Fatalf("%d entries after sweep, want 0", len(q.entries))
	}
}

func TestSubtitleQuotaNilIsPermissive(t *testing.T) {
	var q *subtitleQuota
	if ok, _ := q.allow("user", time.Now()); !ok {
		t.Fatal("nil quota must not block (handler tests build Handlers directly)")
	}
	q.sweep(time.Now())
}

func TestFetchSubtitleRespectsQuota(t *testing.T) {
	h := subtitleTestHandlers()
	h.subtitleQuota = newSubtitleQuota(1, time.Hour)
	body := `{"provider":"bare","external_id":"42","language":"id","tmdb_id":1,"season":1,"episode":3}`

	first := postSubtitleFile(h, body)
	if first.Code != 200 {
		t.Fatalf("first status = %d, want 200", first.Code)
	}
	second := postSubtitleFile(h, body)
	if second.Code != 429 {
		t.Fatalf("second status = %d, want 429", second.Code)
	}
	if second.Header().Get("X-Subtitle-Reason") != "user_quota" {
		t.Fatalf("reason = %q", second.Header().Get("X-Subtitle-Reason"))
	}
}
