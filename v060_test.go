package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var sourceDir string // the templates live here; tests run in a temporary folder

func TestMain(m *testing.M) {
	sourceDir, _ = os.Getwd()
	dir, _ := os.MkdirTemp("", "uu-test")
	_ = os.Chdir(dir)
	// No test may ask, change or reboot the machine it runs on. The real
	// apt-get update also took long enough to make other tests time out.
	stubs := filepath.Join(dir, "stubs")
	_ = os.Mkdir(stubs, 0755)
	for _, name := range []string{"apt", "apt-get", "apt-mark", "snap", "reboot", "do-release-upgrade", "needrestart", "pro"} {
		_ = os.WriteFile(filepath.Join(stubs, name), []byte("#!/bin/sh\nexit 0\n"), 0755)
	}
	_ = os.Setenv("PATH", stubs+":"+os.Getenv("PATH"))
	os.Exit(m.Run())
}

const aptSample = `Reading package lists...
Building dependency tree...
The following packages will be upgraded:
  libssl3t64 openssl
2 upgraded, 1 newly installed, 0 to remove and 3 not upgraded.
Need to get 3,412 kB of archives.
dlstatus:1:0:Retrieving file 1 of 3
dlstatus:2:33.3333:Retrieving file 2 of 3
dlstatus:3:66.6667:Retrieving file 3 of 3 (1,024 kB/s 2s remaining)
pmstatus:dpkg-exec:0:Running dpkg
pmstatus:libssl3t64:amd64:10:Preparing libssl3t64:amd64
pmstatus:libssl3t64:amd64:30:Unpacking libssl3t64:amd64
pmstatus:openssl:60:Configuring openssl
pmstatus:man-db:amd64:90:Running post-installation trigger man-db
`

func TestAptTracker(t *testing.T) {
	p := &Progress{Stage: "prepare", Percent: 2}
	tr := newTracker(p)
	shown := 0
	var stages []string
	for _, l := range strings.Split(aptSample, "\n") {
		if tr.feed(l) {
			shown++
		}
		stages = append(stages, p.Stage)
	}
	if p.Size != "3,412 kB" || tr.res.Upgraded != 2 || tr.res.Installed != 1 {
		t.Fatalf("size/summary: %+v %+v", p, tr.res)
	}
	if p.Total != 3 || p.Done != 3 {
		t.Fatalf("download count %d/%d", p.Done, p.Total)
	}
	if p.Stage != "cleanup" || p.Pkg != "man-db" || p.Percent < 85 || p.Percent > 99 {
		t.Fatalf("end state %+v", p)
	}
	joined := strings.Join(stages, ",")
	for _, s := range []string{"download", "install", "configure", "cleanup"} {
		if !strings.Contains(joined, s) {
			t.Fatalf("stage %s missing: %s", s, joined)
		}
	}
	if shown != 7 { // only normal lines reach the log
		t.Fatalf("shown %d", shown)
	}
}

func TestAptErrors(t *testing.T) {
	cases := map[string]string{
		"E: Could not get lock /var/lib/dpkg/lock-frontend. It is held by process 123 (unattended-upgr)": "dpkg_locked",
		"E: dpkg was interrupted, you must manually run 'dpkg --configure -a' to correct the problem.":   "dpkg_interrupted",
		"E: You don't have enough free space in /var/cache/apt/archives/.":                               "disk_full",
		"E: Failed to fetch http://archive.ubuntu.com/x.deb  Temporary failure resolving 'archive'":      "network",
		"E: Something else": "generic",
	}
	for line, want := range cases {
		tr := newTracker(&Progress{})
		tr.feed(line)
		if tr.res.ErrorCode != want {
			t.Errorf("%q → %q, want %q", line, tr.res.ErrorCode, want)
		}
	}
	tr := newTracker(&Progress{})
	for _, l := range []string{"Errors were encountered while processing:", " nginx-common", " nginx:amd64", "E: Sub-process /usr/bin/dpkg returned an error code (1)"} {
		tr.feed(l)
	}
	if strings.Join(tr.res.Failed, ",") != "nginx-common,nginx" {
		t.Fatalf("failed list %v", tr.res.Failed)
	}
	if !strings.Contains(tr.res.ErrorLine, "Sub-process") {
		t.Fatalf("generic line kept: %q", tr.res.ErrorLine)
	}

	tr = newTracker(&Progress{})
	for _, l := range []string{
		"update-initramfs: failed for /boot/initrd.img-7.0.0-56-generic",
		"gzip: stdout: No space left on device",
		"dpkg: error processing package linux-image-7.0.0-56-generic (--configure):",
		" installed linux-image-7.0.0-56-generic package post-installation script subprocess returned error exit status 1",
		"E: Sub-process /usr/bin/dpkg returned an error code (1)",
	} {
		tr.feed(l)
	}
	if tr.res.ErrorCode != "disk_full" && tr.res.ErrorCode != "generic" {
		t.Fatalf("code %s", tr.res.ErrorCode)
	}
	if !strings.Contains(tr.res.ErrorLine, "No space left") || strings.Contains(tr.res.ErrorLine, "Sub-process /usr/bin/dpkg returned") {
		t.Fatalf("cause hidden: %q", tr.res.ErrorLine)
	}
}

func TestSchedule(t *testing.T) {
	loc := time.UTC
	mon3 := time.Date(2026, 12, 14, 3, 5, 0, 0, loc) // Monday
	s := Schedule{Enabled: true, Days: []int{0}, Time: "03:00"}
	if !dueUpdate(s, "", mon3) || dueUpdate(s, "2026-12-14", mon3) {
		t.Fatal("due on Monday after 03:00, once a day")
	}
	if dueUpdate(s, "", mon3.Add(-10*time.Minute)) || dueUpdate(s, "", mon3.AddDate(0, 0, 1)) {
		t.Fatal("not before the time / not on Tuesday")
	}
	if got := nextRun(s, "2026-12-14", mon3); got != "2026-12-21 03:00" {
		t.Fatalf("next run %q", got)
	}
	r := Schedule{AutoReboot: true, RebootFrom: "23:00", RebootTo: "01:00"}
	if !dueReboot(r, true, "", time.Date(2026, 12, 14, 0, 30, 0, 0, loc)) || dueReboot(r, true, "", time.Date(2026, 12, 14, 2, 0, 0, 0, loc)) || dueReboot(r, false, "", time.Date(2026, 12, 14, 23, 30, 0, 0, loc)) {
		t.Fatal("reboot window across midnight")
	}
	var empty Schedule
	normalizeSchedule(&empty)
	if empty.Time != "03:00" || len(empty.Days) != 7 || empty.Enabled {
		t.Fatalf("defaults %+v", empty)
	}
}

func TestHomeosTicket(t *testing.T) {
	hlMu.Lock()
	hlInit = true
	hl = homeosLink{Enabled: true, Secret: "hos_test_secret"}
	hlMu.Unlock()
	now := time.Now()
	good := func(nonce string) string {
		return signTicket("hos_test_secret", map[string]any{"iss": "homeos", "user": "homeos", "iat": now.Unix(), "exp": now.Unix() + 60, "nonce": nonce})
	}
	if err := verifyTicket(good("0123456789abcdef01"), now); err != nil {
		t.Fatal(err)
	}
	if err := verifyTicket(good("0123456789abcdef01"), now); err == nil {
		t.Fatal("replay accepted")
	}
	bad := signTicket("wrong", map[string]any{"iss": "homeos", "iat": now.Unix(), "exp": now.Unix() + 60, "nonce": "0123456789abcdef02"})
	if err := verifyTicket(bad, now); err != errBadSignature {
		t.Fatal("wrong code must be a bad signature")
	}
	old := signTicket("hos_test_secret", map[string]any{"iss": "homeos", "iat": now.Unix() - 300, "exp": now.Unix() - 240, "nonce": "0123456789abcdef03"})
	if err := verifyTicket(old, now); err == nil {
		t.Fatal("expired accepted")
	}
	long := signTicket("hos_test_secret", map[string]any{"iss": "homeos", "iat": now.Unix(), "exp": now.Unix() + 600, "nonce": "0123456789abcdef04"})
	if err := verifyTicket(long, now); err == nil {
		t.Fatal("too long lifetime accepted")
	}
	for in, want := range map[string]string{"/?embed=homeos": "/?embed=homeos", "//evil.com": "/", "/api/x": "/", "https://x": "/", "/\\x": "/"} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q", in, got)
		}
	}

	// Full HTTP flow: good ticket → session cookie + redirect to next.
	credMu.Lock()
	creds = authConfig{Username: "admin", PasswordHash: hashPassword("secret-pass")}
	credMu.Unlock()
	q := "/api/auth/homeos?ticket=" + good("0123456789abcdef05") + "&next=%2F%3Fembed%3Dhomeos"
	rec := httptest.NewRecorder()
	handleHomeosSSO(rec, httptest.NewRequest(http.MethodGet, q, nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/?embed=homeos" || !strings.Contains(rec.Header().Get("Set-Cookie"), sessionCookieName+"=") {
		t.Fatalf("flow: %d %v", rec.Code, rec.Header())
	}
	rec = httptest.NewRecorder()
	handleHomeosSSO(rec, httptest.NewRequest(http.MethodGet, "/api/auth/homeos?ticket="+bad+"&next=%2F%3Fembed%3Dhomeos", nil))
	if loc := rec.Header().Get("Location"); loc != "/login?embed=homeos" {
		t.Fatalf("bad ticket → %q", loc)
	}
}

func TestBackupCodes(t *testing.T) {
	credMu.Lock()
	codes, hashes := newBackupCodes()
	creds = authConfig{Username: "admin", PasswordHash: "x", TOTPEnabled: true, BackupCodes: hashes}
	credMu.Unlock()
	useBackupCode := func(code string) bool { ok, backup := useSecondFactor(code); return ok && backup }
	if len(codes) != 10 || len(codes[0]) != 9 {
		t.Fatalf("codes %v", codes)
	}
	if !useBackupCode(strings.ToUpper(codes[3])) || useBackupCode(codes[3]) {
		t.Fatal("a backup code works exactly once (case-insensitive)")
	}
	if useBackupCode("abcd-efgh") {
		t.Fatal("unknown code accepted")
	}
}

func TestTokens(t *testing.T) {
	tokMu.Lock()
	tokLoaded = true
	tokens = []apiToken{{ID: "a", Name: "kuma", Hash: hashToken("uu_good")}}
	tokMu.Unlock()
	h := requireAPIAuth(handleV1Status)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	req.Header.Set("Authorization", "Bearer uu_good")
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"app":"ubuntu-update"`) {
		t.Fatalf("token GET: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/status", nil)
	req.Header.Set("Authorization", "Bearer uu_good")
	rec = httptest.NewRecorder()
	h(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("token POST must be refused: %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	req.Header.Set("Authorization", "Bearer uu_bad")
	rec = httptest.NewRecorder()
	h(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", rec.Code)
	}
}

func TestChangelogParse(t *testing.T) {
	text := `openssl (3.0.13-0ubuntu3.5) noble-security; urgency=medium

  * SECURITY UPDATE: fix CVE-2024-12797
    - debian/patches/CVE-2024-12797.patch

 -- Marc Deslauriers <m@ubuntu.com>  Mon, 10 Feb 2025 08:00:00 -0500

openssl (3.0.13-0ubuntu3.4) noble; urgency=medium

  * Fix something (LP: #1)

 -- Someone <s@ubuntu.com>  Mon, 01 Jan 2025 08:00:00 -0500

openssl (3.0.13-0ubuntu3.1) noble; urgency=medium

  * old
`
	entries, cves := parseChangelog(text, "3.0.13-0ubuntu3.4")
	if len(entries) != 1 || entries[0].Version != "3.0.13-0ubuntu3.5" || entries[0].Date == "" || len(cves) != 1 || cves[0] != "CVE-2024-12797" {
		t.Fatalf("%+v %v", entries, cves)
	}
}

func TestDpkgQueryParse(t *testing.T) {
	out := "bash\t5.2-1\tii \t1800\tshells\tamd64\tGNU Bourne Again SHell\nrc-pkg\t1\trc \t0\tx\tamd64\tremoved\nlibc6\t2.39\tii \t13000\tlibs\tamd64\tGNU C Library\nlibc6\t2.39\tii \t12000\tlibs\ti386\tGNU C Library\n"
	p := parseDpkgQuery(out, "amd64")
	if len(p) != 2 || p[0].Name != "bash" || p[1].Name != "libc6" || p[0].Size != 1800 {
		t.Fatalf("%+v", p)
	}
}

// Web Push: decrypt our own message the way a browser does (RFC 8291) and
// verify the VAPID JWT signature.
func TestWebPushEncrypt(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	sub := PushSub{Endpoint: "https://push.example.com/x", P256dh: b64u.EncodeToString(ua.PublicKey().Bytes()), Auth: b64u.EncodeToString(auth)}
	msg := []byte(`{"title":"hi"}`)
	body, err := encryptPush(sub, msg, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	salt := body[:16]
	if binary.BigEndian.Uint32(body[16:20]) != 4096 || body[20] != 65 {
		t.Fatal("header")
	}
	asPub, err := ecdh.P256().NewPublicKey(body[21:86])
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := ua.ECDH(asPub)
	info := append(append([]byte("WebPush: info\x00"), ua.PublicKey().Bytes()...), asPub.Bytes()...)
	ikm := hkdf(auth, shared, info, 32)
	cek := hkdf(salt, ikm, []byte("Content-Encoding: aes128gcm\x00"), 16)
	nonce := hkdf(salt, ikm, []byte("Content-Encoding: nonce\x00"), 12)
	blk, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(blk)
	plain, err := gcm.Open(nil, nonce, body[86:], nil)
	if err != nil || string(plain) != string(msg)+"\x02" {
		t.Fatalf("decrypt: %v %q", err, plain)
	}

	ntMu.Lock()
	ntReady = true
	k := vapidKeyLocked()
	ntMu.Unlock()
	h, err := vapidHeader(k, sub.Endpoint, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	jwt := strings.TrimPrefix(strings.SplitN(h, ", k=", 2)[0], "vapid t=")
	parts := strings.Split(jwt, ".")
	sig, _ := b64u.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	pub := ecdsaPubFromRaw(pubBytes(k))
	if !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("VAPID signature")
	}
	var claims map[string]any
	raw, _ := b64u.DecodeString(parts[1])
	_ = json.Unmarshal(raw, &claims)
	if claims["aud"] != "https://push.example.com" {
		t.Fatalf("aud %v", claims["aud"])
	}
}

// RFC 8291 section 5 / appendix A: the example message must encrypt to the
// exact record given in the RFC (checks HKDF, key derivation and framing).
func TestWebPushRFC8291Vector(t *testing.T) {
	asRaw, _ := b64u.DecodeString("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw")
	as, err := ecdh.P256().NewPrivateKey(asRaw)
	if err != nil {
		t.Fatal(err)
	}
	salt, _ := b64u.DecodeString("DGv6ra1nlYgDCS1FRnbzlw")
	sub := PushSub{
		P256dh: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
		Auth:   "BTBZMqHH6r4Tts7J_aSIgg",
	}
	body, err := encryptPush(sub, []byte("When I grow up, I want to be a watermelon"), salt, as)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if got := b64u.EncodeToString(body); got != want {
		t.Fatalf("record mismatch\n got %s\nwant %s", got, want)
	}
}
