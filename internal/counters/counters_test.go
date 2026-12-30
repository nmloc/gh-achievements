package counters

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/config"
)

func TestMaxStars_ignoresForks(t *testing.T) {
	stars, name := maxStars([]repo{
		{FullName: "me/fork", Fork: true, StargazersCount: 900},
		{FullName: "me/small", StargazersCount: 3},
		{FullName: "me/big", StargazersCount: 40},
	})
	if stars != 40 || name != "me/big" {
		t.Fatalf("maxStars = %d %s", stars, name)
	}
	if stars, name := maxStars(nil); stars != 0 || name != "" {
		t.Fatalf("maxStars(nil) = %d %q", stars, name)
	}
}

func TestMergedPRs_IsComplete(t *testing.T) {
	if !(MergedPRs{Total: 2, Refs: []string{"a", "b"}}).IsComplete() {
		t.Error("full listing reported incomplete")
	}
	if (MergedPRs{Total: 2241, Refs: make([]string, 1000)}).IsComplete() {
		t.Error("capped listing reported complete")
	}
}

func publicAgainst(t *testing.T, h http.HandlerFunc) *public {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &public{http: srv.Client(), base: srv.URL + "/"}
}

func TestPublic_mergedPRsTotal(t *testing.T) {
	p := publicAgainst(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/issues" || r.URL.Query().Get("q") != "author:octo is:pr is:merged" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"total_count": 42, "items": []}`))
	})
	prs, err := p.MergedPRs("octo")
	if err != nil || prs.Total != 42 || len(prs.Refs) != 0 || prs.IsComplete() {
		t.Fatalf("MergedPRs = %+v, %v", prs, err)
	}
}

func TestPublic_rateLimitTellsTheUserToSignIn(t *testing.T) {
	p := publicAgainst(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
	if _, err := p.MergedPRs("octo"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
}

func TestPublic_hasNoGraphQLFacts(t *testing.T) {
	if f, err := newPublic().Facts("octo", nil); f != nil || err != nil {
		t.Fatalf("Facts = %+v, %v", f, err)
	}
}

func TestNewWithToken_isAuthenticatedAndNeedsAToken(t *testing.T) {
	if _, err := NewWithToken(""); err == nil {
		t.Fatal("empty token accepted")
	}
	s, err := NewWithToken("gho_test")
	if err != nil || !s.IsAuthenticated() {
		t.Fatalf("NewWithToken = %v, %v", s, err)
	}
}

// go-gh reads the gh config once per process (config.Read is guarded by a sync.Once), so
// a GH_CONFIG_DIR set inside one test is ignored when an earlier test already read the
// real config. Replacing the config.Read seam makes the test independent of run order.
func TestNewWithToken_ignoresTheGhConfig(t *testing.T) {
	const badAPIHost = "github.com:\n    api_host: \"not a host!\"\n"
	original := config.Read
	t.Cleanup(func() { config.Read = original })
	config.Read = func(*config.Config) (*config.Config, error) {
		return config.ReadFromString("hosts:\n  " + badAPIHost), nil
	}
	if _, err := NewWithToken("gho_test"); err != nil {
		t.Fatalf("NewWithToken read the gh config: %v", err)
	}
}

// roundTripFunc answers every request without a network call.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// GH_DEBUG=api makes go-gh write a request log, with headers, to stderr. go-gh's httpretty
// sanitizer redacts Authorization today, so the token is not printed; the guarantee tested
// here is that a signed-in user's requests write no log at all, so no later change to the
// sanitizer can leak the token through this path.
func TestNewWithToken_writesNoRequestLogEvenWithGHDebug(t *testing.T) {
	const token = "gho_SECRET_FOR_TEST"
	t.Setenv("GH_DEBUG", "api")

	logPath := filepath.Join(t.TempDir(), "stderr")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	originalStderr := os.Stderr
	os.Stderr = logFile
	t.Cleanup(func() {
		os.Stderr = originalStderr
		_ = logFile.Close()
	})

	// NewWithToken hands http.DefaultTransport to go-gh, so faking it keeps the call offline.
	originalTransport := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"stargazers_count": 1}`)),
			Request:    req,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	s, err := NewWithToken(token)
	if err != nil {
		t.Fatalf("NewWithToken: %v", err)
	}
	if _, err := s.RepoStars("octo/repo"); err != nil {
		t.Fatalf("RepoStars: %v", err)
	}

	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(logged) != 0 {
		t.Fatalf("GH_DEBUG wrote a request log for a user token (token %q must never reach it):\n%s", token, logged)
	}
}

// fakeGitHubAPI answers every request New's clients make, with no gh config and no gh
// binary, and records the hosts they called.
func fakeGitHubAPI(t *testing.T, answer func(*http.Request) (int, string)) *[]string {
	t.Helper()
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "GH_HOST"} {
		t.Setenv(name, "")
	}
	t.Setenv("GH_PATH", filepath.Join(t.TempDir(), "no-gh"))
	originalRead, originalTransport := config.Read, http.DefaultTransport
	t.Cleanup(func() { config.Read, http.DefaultTransport = originalRead, originalTransport })
	config.Read = func(*config.Config) (*config.Config, error) { return config.ReadFromString(""), nil }
	hosts := &[]string{}
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		*hosts = append(*hosts, req.URL.Host)
		status, body := answer(req)
		if status == 0 {
			return nil, errors.New("network down")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}},
			Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})
	return hosts
}

func TestNew_usesGitHubComWhateverTheDefaultHost(t *testing.T) {
	// Regression: with GH_HOST set to an Enterprise server, counts went there while the
	// badges came from github.com.
	hosts := fakeGitHubAPI(t, func(*http.Request) (int, string) { return 200, `{"login": "octo", "stargazers_count": 7}` })
	t.Setenv("GH_HOST", "ghe.example.com")
	t.Setenv("GH_ENTERPRISE_TOKEN", "enterprise")
	t.Setenv("GH_TOKEN", "gho_test")
	s, login, err := New()
	if err != nil || login != "octo" || !s.IsAuthenticated() {
		t.Fatalf("New = %v, %q, %v", s, login, err)
	}
	if _, err := s.RepoStars("o/r"); err != nil {
		t.Fatal(err)
	}
	for _, h := range *hosts {
		if h != "api.github.com" {
			t.Errorf("called %s", h)
		}
	}
}

func TestNew_withoutATokenIsPublic(t *testing.T) {
	hosts := fakeGitHubAPI(t, func(*http.Request) (int, string) { return 200, `{}` })
	s, login, err := New()
	if s.IsAuthenticated() || login != "" || !errors.Is(err, ErrNotSignedIn) || len(*hosts) != 0 {
		t.Fatalf("New = %v, %q, %v, called %v", s, login, err, *hosts)
	}
}

func TestNew_aRejectedTokenFallsBackToPublicAndSaysSo(t *testing.T) {
	// Regression: an expired token failed every count instead of using public data.
	fakeGitHubAPI(t, func(*http.Request) (int, string) { return 401, `{"message": "Bad credentials"}` })
	t.Setenv("GH_TOKEN", "expired")
	s, login, err := New()
	if s.IsAuthenticated() || login != "" || !errors.Is(err, ErrTokenRejected) {
		t.Fatalf("New = %v, %q, %v", s, login, err)
	}
}

func TestNew_aTokenThatCannotReadTheUserStillCounts(t *testing.T) {
	// GitHub Actions' token answers 403 on /user but can search; a network failure says
	// nothing about the token either.
	for _, status := range []int{403, 0} {
		fakeGitHubAPI(t, func(*http.Request) (int, string) { return status, `{"message": "no"}` })
		t.Setenv("GH_TOKEN", "ghs_actions")
		s, login, err := New()
		if !s.IsAuthenticated() || login != "" || err == nil || errors.Is(err, ErrTokenRejected) || errors.Is(err, ErrNotSignedIn) {
			t.Errorf("status %d: New = %v, %q, %v", status, s, login, err)
		}
	}
}

func TestRepoStars_goneIsTellableFromAFailure(t *testing.T) {
	for status, want := range map[int]bool{404: true, 451: true, 403: false, 502: false} {
		fakeGitHubAPI(t, func(*http.Request) (int, string) { return status, `{"message": "no"}` })
		authed, err := NewWithToken("gho_test")
		if err != nil {
			t.Fatal(err)
		}
		for name, s := range map[string]Source{"authed": authed, "public": newPublic()} {
			if _, err := s.RepoStars("o/r"); err == nil || errors.Is(err, ErrRepoGone) != want {
				t.Errorf("%s, HTTP %d: %v", name, status, err)
			}
		}
	}
}

func TestMergedPRs_stopsPagingPastTheSearchCap(t *testing.T) {
	// Search lists 1000 at most, and an incomplete list cannot be calibrated: past the cap
	// the other nine pages cost about ten seconds and were thrown away.
	for total, wantCalls := range map[int]int{SearchCap + 1: 1, SearchCap: 2} {
		calls := 0
		fakeGitHubAPI(t, func(*http.Request) (int, string) {
			calls++
			return 200, fmt.Sprintf(`{"data": {"search": {"issueCount": %d, "pageInfo": {"hasNextPage": %t, "endCursor": "c"},
				"nodes": [{"number": %d, "mergedAt": "2020-01-01T00:00:00Z", "repository": {"nameWithOwner": "o/r"}}]}}}`, total, calls == 1, calls)
		})
		s, err := NewWithToken("gho_test")
		if err != nil {
			t.Fatal(err)
		}
		prs, err := s.MergedPRs("octo")
		if err != nil || prs.Total != total || prs.IsComplete() || calls != wantCalls {
			t.Errorf("total %d: %+v, %v after %d calls, want %d", total, prs, err, calls, wantCalls)
		}
	}
}

func TestMaxOwnedStars_asksOnceForTheMostStarred(t *testing.T) {
	for _, c := range []struct {
		body, repo string
		stars      int
		fails      bool
	}{
		{`{"data": {"repositoryOwner": {"repositories": {"nodes": [{"nameWithOwner": "octo/big", "stargazerCount": 40}]}}}}`, "octo/big", 40, false},
		{`{"data": {"repositoryOwner": {"repositories": {"nodes": []}}}}`, "", 0, false},
		{`{"data": {"repositoryOwner": null}}`, "", 0, true},
	} {
		hosts := fakeGitHubAPI(t, func(*http.Request) (int, string) { return 200, c.body })
		s, err := NewWithToken("gho_test")
		if err != nil {
			t.Fatal(err)
		}
		stars, repo, err := s.MaxOwnedStars("octo")
		if stars != c.stars || repo != c.repo || (err != nil) != c.fails || len(*hosts) != 1 {
			t.Errorf("%s: %d %q %v after %d calls", c.body, stars, repo, err, len(*hosts))
		}
	}
}
