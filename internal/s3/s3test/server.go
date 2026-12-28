// Package s3test is a small S3 for tests. It lets them run the real AWS CLI without an
// account or a connection.
package s3test

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type Object struct {
	Key, VersionId string
	LastModified   string
	Size           int
	IsLatest       bool
	Data           []byte `xml:"-"`
}

type Server struct {
	Bucket string

	mu         sync.Mutex
	versioning string
	fail       string // an error code that every request gets
	objects    []Object
}

// Start runs the server and points the AWS CLI at it, with a profile called "test". It
// skips the test on a computer without the CLI.
func Start(t *testing.T) *Server {
	t.Helper()
	if _, err := exec.LookPath("aws"); err != nil {
		t.Skip("needs the AWS CLI")
	}
	s := &Server{Bucket: "my-backups", versioning: "Enabled"}
	h := httptest.NewServer(s)
	t.Cleanup(h.Close)
	config := filepath.Join(t.TempDir(), "config")
	text := "[profile test]\nregion = eu-central-1\naws_access_key_id = made-up\naws_secret_access_key = made-up\n" +
		"[profile expired]\nregion = eu-central-1\nsso_session = none\nsso_account_id = 111122223333\nsso_role_name = made-up\n" +
		"[sso-session none]\nsso_region = eu-central-1\nsso_start_url = http://127.0.0.1:9/start\n"
	if err := os.WriteFile(config, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, kv := range os.Environ() { // nothing of the person who runs the tests
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "AWS_") {
			t.Setenv(k, "")
			os.Unsetenv(k)
		}
	}
	t.Setenv("AWS_CONFIG_FILE", config)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "none"))
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_ENDPOINT_URL", h.URL)
	t.Setenv("AWS_MAX_ATTEMPTS", "1")
	return s
}

func (s *Server) Versioning(status string) { s.mu.Lock(); s.versioning = status; s.mu.Unlock() }
func (s *Server) Fail(code string)         { s.mu.Lock(); s.fail = code; s.mu.Unlock() }

func (s *Server) Objects() []Object {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.objects)
}

// Put adds a version as if it had been saved some time ago.
func (s *Server) Put(key string, data []byte, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects = append(s.objects, Object{key, fmt.Sprintf("v%d", len(s.objects)+1), at.UTC().Format("2006-01-02T15:04:05.000Z"), len(data), true, data})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	fail, versioning, objects := s.fail, s.versioning, slices.Clone(s.objects)
	s.mu.Unlock()
	refuse := func(status int, code string) {
		w.WriteHeader(status)
		fmt.Fprintf(w, "<Error><Code>%s</Code><Message>made up</Message></Error>", code)
	}
	q := r.URL.Query()
	switch {
	case fail != "":
		refuse(http.StatusForbidden, fail)
	case bucket != s.Bucket:
		refuse(http.StatusNotFound, "NoSuchBucket")
	case q.Has("versioning"):
		fmt.Fprintf(w, "<VersioningConfiguration><Status>%s</Status></VersioningConfiguration>", versioning)
	case q.Has("versions"):
		type result struct {
			XMLName xml.Name `xml:"ListVersionsResult"`
			Version []Object
		}
		var res result
		for _, o := range objects {
			if strings.HasPrefix(o.Key, q.Get("prefix")) {
				res.Version = append(res.Version, o)
			}
		}
		_ = xml.NewEncoder(w).Encode(res)
	case r.Method == http.MethodPut:
		s.Put(key, body, time.Now())
		if versioning == "Enabled" {
			w.Header().Set("x-amz-version-id", fmt.Sprintf("v%d", len(objects)+1))
		}
	case r.Method == http.MethodGet:
		for _, o := range objects {
			if o.Key == key && o.VersionId == q.Get("versionId") {
				_, _ = w.Write(o.Data)
				return
			}
		}
		refuse(http.StatusNotFound, "NoSuchVersion")
	default:
		refuse(http.StatusBadRequest, "BadRequest")
	}
}
