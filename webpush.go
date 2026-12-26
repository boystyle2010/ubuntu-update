package main

// Web Push (RFC 8030) with VAPID (RFC 8292) and aes128gcm payload encryption
// (RFC 8291), Go standard library only. Browsers can subscribe only on HTTPS or localhost.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	cryptohkdf "crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type PushSub struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
	Added    string `json:"added"`
	Agent    string `json:"agent"`
}

var b64u = base64.RawURLEncoding

func b64dec(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	s = strings.NewReplacer("+", "-", "/", "_").Replace(s)
	return b64u.DecodeString(s)
}

// vapidKey returns the VAPID signing key, creating it on first use (ntMu held).
func vapidKeyLocked() *ecdsa.PrivateKey {
	if nt.VAPIDKey != "" {
		if der, err := b64dec(nt.VAPIDKey); err == nil {
			if k, err := x509.ParseECPrivateKey(der); err == nil {
				return k
			}
		}
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil
	}
	der, _ := x509.MarshalECPrivateKey(k)
	nt.VAPIDKey = b64u.EncodeToString(der)
	saveNotifyLocked()
	return k
}

func pubBytes(k *ecdsa.PrivateKey) []byte {
	pk, err := k.PublicKey.ECDH()
	if err != nil {
		return nil
	}
	return pk.Bytes() // uncompressed point, 65 bytes
}

func vapidPublic() string {
	loadNotify()
	ntMu.Lock()
	defer ntMu.Unlock()
	k := vapidKeyLocked()
	if k == nil {
		return ""
	}
	return b64u.EncodeToString(pubBytes(k))
}

func vapidHeader(k *ecdsa.PrivateKey, endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", errors.New("bad endpoint")
	}
	hdr := b64u.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, _ := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": "https://github.com/boystyle2010/ubuntu-update"})
	signing := hdr + "." + b64u.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, k, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return "vapid t=" + signing + "." + b64u.EncodeToString(sig) + ", k=" + b64u.EncodeToString(pubBytes(k)), nil
}

// hkdf = HKDF-SHA256 (RFC 5869) of n bytes. n is at most 32 here, far below
// the 255*32 limit, so hkdf.Key cannot fail.
func hkdf(salt, ikm, info []byte, n int) []byte {
	k, _ := cryptohkdf.Key(sha256.New, ikm, salt, string(info), n)
	return k
}

// encryptPush encrypts payload for a subscription (RFC 8291, one record).
func encryptPush(sub PushSub, payload []byte, salt []byte, asPriv *ecdh.PrivateKey) ([]byte, error) {
	uaPubRaw, err := b64dec(sub.P256dh)
	if err != nil {
		return nil, err
	}
	authSecret, err := b64dec(sub.Auth)
	if err != nil || len(authSecret) < 16 {
		return nil, errors.New("bad auth secret")
	}
	uaPub, err := ecdh.P256().NewPublicKey(uaPubRaw)
	if err != nil {
		return nil, err
	}
	if asPriv == nil {
		if asPriv, err = ecdh.P256().GenerateKey(rand.Reader); err != nil {
			return nil, err
		}
	}
	if salt == nil {
		salt = make([]byte, 16)
		_, _ = rand.Read(salt)
	}
	shared, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, err
	}
	asPub := asPriv.PublicKey().Bytes()
	keyInfo := append(append([]byte("WebPush: info\x00"), uaPubRaw...), asPub...)
	ikm := hkdf(authSecret, shared, keyInfo, 32)
	cek := hkdf(salt, ikm, []byte("Content-Encoding: aes128gcm\x00"), 16)
	nonce := hkdf(salt, ikm, []byte("Content-Encoding: nonce\x00"), 12)
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, append(append([]byte{}, payload...), 2), nil)
	var buf bytes.Buffer
	buf.Write(salt)
	_ = binary.Write(&buf, binary.BigEndian, uint32(4096))
	buf.WriteByte(byte(len(asPub)))
	buf.Write(asPub)
	buf.Write(ct)
	return buf.Bytes(), nil
}

func webPushSend(k *ecdsa.PrivateKey, s PushSub, payload []byte) error {
	enc, err := encryptPush(s, payload, nil, nil)
	if err != nil {
		return err
	}
	auth, err := vapidHeader(k, s.Endpoint, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, s.Endpoint, bytes.NewReader(enc))
	if err != nil || req.URL == nil || hostIsLinkLocal(req.URL.Host) {
		return errors.New("blocked link-local address")
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "normal")
	resp, err := httpOut.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return statusError("push service ", resp.StatusCode)
}

// webPushSendAll sends to every subscribed device; 404 / 410 removes the device.
func webPushSendAll(title, body string) error {
	loadNotify()
	ntMu.Lock()
	k := vapidKeyLocked()
	subs := append([]PushSub(nil), nt.Subs...)
	ntMu.Unlock()
	if k == nil {
		return errors.New("no VAPID key")
	}
	if len(subs) == 0 {
		return errors.New("no devices subscribed")
	}
	mu.Lock()
	n := len(state.Packages)
	mu.Unlock()
	payload, _ := json.Marshal(map[string]any{"title": title, "body": body, "url": "/", "badge": n})
	var (
		gone    []string
		lastErr error
		sent    int
		resMu   sync.Mutex
		wg      sync.WaitGroup
		slots   = make(chan struct{}, 10) // one dead service must not hold up the rest
	)
	for _, s := range subs {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			err := webPushSend(k, s, payload)
			resMu.Lock()
			defer resMu.Unlock()
			var he httpError
			switch {
			case err == nil:
				sent++
			case errors.As(err, &he) && (he.code == http.StatusNotFound || he.code == http.StatusGone):
				gone = append(gone, s.Endpoint)
			default:
				lastErr = err
			}
		}()
	}
	wg.Wait()
	if len(gone) > 0 {
		ntMu.Lock()
		kept := nt.Subs[:0]
		for _, s := range nt.Subs {
			drop := false
			for _, g := range gone {
				drop = drop || g == s.Endpoint
			}
			if !drop {
				kept = append(kept, s)
			}
		}
		nt.Subs = kept
		saveNotifyLocked()
		ntMu.Unlock()
	}
	if sent == 0 && lastErr != nil {
		return lastErr
	}
	return nil
}

const maxPushSubs = 50

func validPushKeys(p256dh, auth string) bool {
	p, err := b64dec(p256dh)
	if err != nil {
		return false
	}
	if _, err = ecdh.P256().NewPublicKey(p); err != nil {
		return false
	}
	a, err := b64dec(auth)
	return err == nil && len(a) == 16
}

// handleWebPushSubscribe stores a browser subscription (POST) or removes it
// (DELETE-style POST with "remove": true). The first device also creates a
// "Web Push" channel with every event switched on.
func handleWebPushSubscribe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		Remove          bool   `json:"remove"`
		CurrentPassword string `json:"current_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_request"})
		return
	}
	if !confirmPassword(w, r, in.CurrentPassword) {
		return
	}
	u, err := url.Parse(in.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(in.Endpoint) > 1024 || hostIsLinkLocal(u.Host) {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_endpoint"})
		return
	}
	if !in.Remove && !validPushKeys(in.Keys.P256dh, in.Keys.Auth) {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"ok": false, "error": "bad_keys"})
		return
	}
	loadNotify()
	ntMu.Lock()
	kept := nt.Subs[:0]
	for _, s := range nt.Subs {
		if s.Endpoint != in.Endpoint {
			kept = append(kept, s)
		}
	}
	nt.Subs = kept
	dropped := ""
	if !in.Remove {
		if len(nt.Subs) >= maxPushSubs {
			dropped = nt.Subs[0].Added + " " + nt.Subs[0].Agent
			nt.Subs = nt.Subs[1:]
		}
		agent := r.UserAgent()
		if len(agent) > 120 {
			agent = agent[:120]
		}
		nt.Subs = append(nt.Subs, PushSub{Endpoint: in.Endpoint, P256dh: in.Keys.P256dh, Auth: in.Keys.Auth, Added: time.Now().Format("02/01/2006 15:04"), Agent: agent})
		hasChan := false
		for _, c := range nt.Channels {
			hasChan = hasChan || c.Type == "webpush"
		}
		if !hasChan {
			nt.Channels = append(nt.Channels, NotifyChannel{ID: randomToken(6), Type: "webpush", Name: "Web Push", Enabled: true, Events: append([]string{}, notifyEvents...), Fields: map[string]string{}})
		}
	}
	saveNotifyLocked()
	n := len(nt.Subs)
	ntMu.Unlock()
	if dropped != "" {
		addLog(fmt.Sprintf("Web Push: %d devices is the limit, the oldest one was removed (%s).", maxPushSubs, dropped))
		audit(sessionUser(r), "push_dropped", dropped, clientIP(r))
	}
	writeJSON(w, map[string]any{"ok": true, "devices": n})
}

// ecdsaFromRaw is used by tests (VAPID public key check).
func ecdsaPubFromRaw(raw []byte) *ecdsa.PublicKey {
	x, y := elliptic.Unmarshal(elliptic.P256(), raw) //nolint:staticcheck
	if x == nil {
		return nil
	}
	return &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).Set(x), Y: y}
}
