package kms

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAWSKMSSigV4AndEncryptDecrypt(t *testing.T) {
	var targets []string
	var auth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targets = append(targets, r.Header.Get("X-Amz-Target"))
		auth = r.Header.Get("Authorization")
		if r.Header.Get("X-Amz-Security-Token") != "session-token" {
			t.Errorf("missing session token")
		}
		body, _ := io.ReadAll(r.Body)
		var in map[string]any
		_ = json.Unmarshal(body, &in)
		switch r.Header.Get("X-Amz-Target") {
		case "TrentService.Encrypt":
			if in["Plaintext"] != base64.StdEncoding.EncodeToString([]byte("secret")) {
				t.Errorf("plaintext = %v", in["Plaintext"])
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"CiphertextBlob": base64.StdEncoding.EncodeToString([]byte("cipher"))})
		case "TrentService.Decrypt":
			_ = json.NewEncoder(w).Encode(map[string]string{"Plaintext": base64.StdEncoding.EncodeToString([]byte("secret"))})
		case "TrentService.EnableKeyRotation":
			_ = json.NewEncoder(w).Encode(map[string]any{})
		default:
			http.Error(w, "unknown target", 400)
		}
	}))
	defer server.Close()
	a, err := NewAWS("us-east-1", "arn:aws:kms:us-east-1:1:key/test", "AKIDEXAMPLE", "secret", "session-token", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	a.Now = func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	cipher, keyID, err := a.Encrypt(t.Context(), []byte("secret"), "tenant|provider|auth")
	if err != nil || cipher != "aws:"+base64.StdEncoding.EncodeToString([]byte("cipher")) {
		t.Fatalf("encrypt cipher=%q id=%q err=%v", cipher, keyID, err)
	}
	plain, err := a.Decrypt(t.Context(), cipher, keyID, "tenant|provider|auth")
	if err != nil || string(plain) != "secret" {
		t.Fatalf("decrypt = %q err=%v", plain, err)
	}
	if _, err := a.Rotate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(auth, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20260102/us-east-1/kms/aws4_request") {
		t.Fatalf("authorization = %q", auth)
	}
	if !strings.Contains(auth, "SignedHeaders=content-type;host;x-amz-date;x-amz-security-token;x-amz-target") {
		t.Fatalf("signed headers = %q", auth)
	}
	if len(targets) != 3 {
		t.Fatalf("targets = %+v", targets)
	}
}

func TestAWSKMSRequiresCredentials(t *testing.T) {
	if _, err := NewAWS("us-east-1", "key", "", "secret", "", "https://kms.us-east-1.amazonaws.com/", nil); err == nil {
		t.Fatal("missing access key must fail")
	}
	if _, err := NewAWS("us-east-1", "key", "ak", "sk", "", "http://kms.example.com/", nil); err == nil {
		t.Fatal("non-loopback http must fail")
	}
}
