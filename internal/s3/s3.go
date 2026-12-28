// Package s3 keeps copies of a vault file in the user's own S3 bucket. The file is
// encrypted before it gets here.
//
// It runs the AWS CLI that the user has installed and signed in to, so OpsLocker never
// sees or saves AWS keys.
package s3

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Target is a bucket and how to reach it.
type Target struct {
	Bucket  string `json:"bucket"`
	Profile string `json:"profile"` // of the AWS CLI; empty for its default
	Region  string `json:"region"`  // empty for the one of the AWS profile
}

// Copy is one version of a vault file in the bucket.
type Copy struct {
	Key     string    `json:"key"`
	Version string    `json:"version"`
	Name    string    `json:"name"` // of the profile when it was first saved here
	At      time.Time `json:"at"`
	Size    int64     `json:"size"`
}

const (
	folder    = "opslocker/"
	ext       = ".oplk"
	keptShown = 20 // versions of each vault that List returns
)

// ErrSignIn is known to the page, which then offers to sign in. See s3.tsx.
var (
	ErrSignIn = errors.New("sign in to AWS first")
	ErrNoCLI  = errors.New("install the AWS CLI first, from aws.amazon.com/cli, and set up a profile in it")
)

var (
	bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	regionName = regexp.MustCompile(`^[a-z0-9-]{0,32}$`)
	versionID  = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	keyEnd     = regexp.MustCompile(`-[0-9a-f]{12}\.oplk$`)
)

func (t Target) Check() error {
	switch {
	case !bucketName.MatchString(t.Bucket):
		return errors.New("type only the name of the bucket, such as my-opslocker-backup")
	case !regionName.MatchString(t.Region):
		return errors.New("the region should look like eu-central-1")
	case len(t.Profile) > 200 || strings.ContainsFunc(t.Profile, unicode.IsControl):
		return errors.New("choose an AWS profile")
	}
	return nil
}

// NewKey is where the copies of one vault go. The random part keeps two vaults with the
// same name apart. The name helps to find it again on another computer.
func NewKey(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '_' {
			return r
		}
		return '-'
	}, name)
	id := make([]byte, 6)
	_, _ = rand.Read(id) // never fails
	return folder + name + "-" + hex.EncodeToString(id) + ext
}

func validKey(key string) bool {
	return strings.HasPrefix(key, folder) && keyEnd.MatchString(key) && !strings.ContainsFunc(key, unicode.IsControl)
}

// find looks where installers put the CLI, because an app that was not started from a
// terminal does not have the user's PATH.
func find() (string, error) {
	if p, err := exec.LookPath("aws"); err == nil {
		return p, nil
	}
	places := []string{"/opt/homebrew/bin/aws", "/usr/local/bin/aws", "/usr/bin/aws", "/snap/bin/aws"}
	if runtime.GOOS == "windows" {
		places = []string{filepath.Join(os.Getenv("ProgramFiles"), "Amazon", "AWSCLIV2", "aws.exe")}
	}
	for _, p := range places {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", ErrNoCLI
}

func run(ctx context.Context, limit time.Duration, args ...string) ([]byte, error) {
	bin, err := find()
	if err != nil {
		return nil, err
	}
	ctx, stop := context.WithTimeout(ctx, limit)
	defer stop()
	cmd := exec.CommandContext(ctx, bin, args...)
	// Some AWS profiles start another program from the same place to get their keys.
	path := filepath.Dir(bin) + string(os.PathListSeparator) + os.Getenv("PATH")
	cmd.Env = append(os.Environ(), "PATH="+path, "AWS_PAGER=", "AWS_CLI_AUTO_PROMPT=off")
	cmd.WaitDelay = time.Second
	quiet(cmd)
	var out, problem bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &problem
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, errors.New("AWS did not answer in time; check your connection and try again")
	}
	if err != nil {
		return nil, explain(problem.String(), err)
	}
	return out.Bytes(), nil
}

// explain says what to do about the usual problems.
func explain(text string, err error) error {
	has := func(parts ...string) bool {
		return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(text, p) })
	}
	switch {
	case has("SSO Token", "SSO session", "Token has expired", "Token for ", "ExpiredToken", "RequestExpired", "Unable to locate credentials", "session has expired"):
		return ErrSignIn
	case has("could not be found") && has("config profile"):
		return errors.New("the AWS CLI does not have that profile")
	case has("NoSuchBucket"):
		return errors.New("there is no bucket with that name")
	case has("AccessDenied", "(403)", "Forbidden", "AllAccessDisabled"):
		return errors.New("AWS refused this; check the bucket's name and what your AWS profile is allowed to do")
	case has("InvalidAccessKeyId", "SignatureDoesNotMatch", "InvalidClientTokenId"):
		return errors.New("AWS does not accept the keys of that profile")
	case has("Could not connect to the endpoint", "Connect timeout", "Read timeout", "Connection was closed"):
		return errors.New("could not reach AWS; check your connection and the region")
	case has("NoSuchKey", "NoSuchVersion"):
		return errors.New("that backup is no longer in the bucket")
	case has("sso_start_url", "sso_region", "Missing the following required SSO"):
		return errors.New("this AWS profile does not use SSO; sign in to it in a terminal, as you usually do")
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return errors.New("the AWS CLI said: " + last[:min(len(last), 300)])
	}
	return errors.New("the AWS CLI did not work: " + err.Error())
}

func (t Target) call(ctx context.Context, limit time.Duration, into any, op string, args ...string) error {
	if err := t.Check(); err != nil {
		return err
	}
	all := []string{"s3api", op, "--bucket=" + t.Bucket, "--output=json", "--cli-connect-timeout=10", "--cli-read-timeout=60"}
	out, err := run(ctx, limit, append(t.login(all), args...)...)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return nil // some answers are empty
	}
	if json.Unmarshal(out, into) != nil {
		return errors.New("could not read the answer of the AWS CLI")
	}
	return nil
}

func (t Target) login(args []string) []string {
	if t.Profile != "" {
		args = append(args, "--profile="+t.Profile)
	}
	if t.Region != "" {
		args = append(args, "--region="+t.Region)
	}
	return args
}

const short, long = time.Minute, 10 * time.Minute

// Ready checks that the bucket can be reached and keeps old versions. Without that, one
// bad backup would replace the only good one.
func (t Target) Ready(ctx context.Context) error {
	var v struct{ Status string }
	if err := t.call(ctx, short, &v, "get-bucket-versioning"); err != nil {
		return err
	}
	if v.Status != "Enabled" {
		return errors.New("turn on versioning for this bucket first, so that it keeps your older backups")
	}
	return nil
}

// Upload adds a version of the file at path.
func (t Target) Upload(ctx context.Context, key, path string) error {
	if !validKey(key) {
		return errors.New("set up the S3 backup again")
	}
	var v struct{ VersionId string }
	err := t.call(ctx, long, &v, "put-object", "--key="+key, "--body="+path, "--content-type=application/octet-stream", "--checksum-algorithm=SHA256")
	if err == nil && (v.VersionId == "" || v.VersionId == "null") {
		return errors.New("it was saved, but versioning is off in this bucket; turn it on so that it keeps your older backups")
	}
	return err
}

// List returns the copies in the bucket, the newest first.
func (t Target) List(ctx context.Context) ([]Copy, error) {
	var v struct {
		Versions []struct {
			Key, VersionId string
			LastModified   time.Time
			Size           int64
		}
	}
	if err := t.call(ctx, short, &v, "list-object-versions", "--prefix="+folder); err != nil {
		return nil, err
	}
	copies := []Copy{}
	for _, o := range v.Versions {
		if !validKey(o.Key) || !versionID.MatchString(o.VersionId) {
			continue // not made by OpsLocker
		}
		name := keyEnd.ReplaceAllString(strings.TrimPrefix(o.Key, folder), "")
		copies = append(copies, Copy{o.Key, o.VersionId, name, o.LastModified, o.Size})
	}
	slices.SortStableFunc(copies, func(a, b Copy) int { return cmp.Or(b.At.Compare(a.At), strings.Compare(a.Key, b.Key)) })
	seen := map[string]int{}
	return slices.DeleteFunc(copies, func(c Copy) bool { seen[c.Key]++; return seen[c.Key] > keptShown }), nil
}

// Download writes one copy to path.
func (t Target) Download(ctx context.Context, key, version, path string) error {
	if !validKey(key) || !versionID.MatchString(version) {
		return errors.New("choose a backup from the list")
	}
	return t.call(ctx, long, &struct{}{}, "get-object", "--key="+key, "--version-id="+version, "--checksum-mode=ENABLED", path)
}

// Profiles returns the names of the AWS CLI's profiles.
func Profiles(ctx context.Context) ([]string, error) {
	out, err := run(ctx, short, "configure", "list-profiles")
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			names = append(names, l)
		}
	}
	return names, nil
}

// SignIn opens AWS's sign-in page in the browser and waits for the user.
func SignIn(ctx context.Context, profile string) error {
	t := Target{Bucket: "none", Profile: profile}
	if err := t.Check(); err != nil {
		return err
	}
	_, err := run(ctx, 5*time.Minute, t.login([]string{"sso", "login"})...)
	return err
}
