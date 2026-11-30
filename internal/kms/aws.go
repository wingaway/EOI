// AWS KMS adapter using the TrentService JSON API and SigV4. It intentionally
// implements only symmetric Encrypt/Decrypt; asymmetric KMS keys are not
// suitable for provider credential envelopes.
package kms

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type AWS struct {
	Region      string
	KeyID       string
	AccessKey   string
	SecretKey   string
	Session     string
	Endpoint    string
	Client      *http.Client
	Now         func() time.Time
	EncryptOnly bool
}

func NewAWS(region, keyID, accessKey, secretKey, session, endpoint string, client *http.Client) (*AWS, error) {
	region = strings.TrimSpace(region)
	keyID = strings.TrimSpace(keyID)
	if region == "" || keyID == "" || accessKey == "" || secretKey == "" {
		return nil, fmt.Errorf("AWS KMS region, key ID and credentials are required")
	}
	if endpoint == "" {
		endpoint = "https://kms." + region + ".amazonaws.com/"
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid AWS KMS endpoint")
	}
	if u.Scheme != "https" && !isLoopback(u.Hostname()) {
		return nil, fmt.Errorf("AWS KMS endpoint must use https outside loopback")
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &AWS{Region: region, KeyID: keyID, AccessKey: accessKey, SecretKey: secretKey, Session: session, Endpoint: endpoint, Client: client, Now: time.Now}, nil
}

func (a *AWS) Name() string { return "aws" }

func (a *AWS) Encrypt(ctx context.Context, plaintext []byte, aad string) (string, string, error) {
	body, _ := json.Marshal(map[string]any{
		"KeyId": a.KeyID, "Plaintext": base64.StdEncoding.EncodeToString(plaintext),
		"EncryptionContext": map[string]string{"eoi_aad": aad},
	})
	var out struct {
		CiphertextBlob string `json:"CiphertextBlob"`
	}
	if err := a.call(ctx, "TrentService.Encrypt", body, &out); err != nil {
		return "", "", err
	}
	if out.CiphertextBlob == "" {
		return "", "", fmt.Errorf("AWS KMS returned empty ciphertext")
	}
	return "aws:" + out.CiphertextBlob, a.KeyID, nil
}

func (a *AWS) Decrypt(ctx context.Context, ciphertext, keyID, aad string) ([]byte, error) {
	blob := strings.TrimPrefix(ciphertext, "aws:")
	body, _ := json.Marshal(map[string]any{
		"CiphertextBlob": blob, "EncryptionContext": map[string]string{"eoi_aad": aad},
	})
	var out struct {
		Plaintext string `json:"Plaintext"`
	}
	if err := a.call(ctx, "TrentService.Decrypt", body, &out); err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(out.Plaintext)
	if err != nil {
		return nil, fmt.Errorf("AWS KMS plaintext is not base64: %w", err)
	}
	return raw, nil
}

// Rotate asks AWS KMS to rotate the backing key. AWS performs the actual
// rotation; old ciphertext remains decryptable through the same key ARN.
func (a *AWS) Rotate(ctx context.Context) (string, error) {
	body, _ := json.Marshal(map[string]string{"KeyId": a.KeyID})
	if err := a.call(ctx, "TrentService.EnableKeyRotation", body, nil); err != nil {
		return "", err
	}
	return a.KeyID, nil
}

func (a *AWS) call(ctx context.Context, target string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", target)
	now := a.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)
	if a.Session != "" {
		req.Header.Set("X-Amz-Security-Token", a.Session)
	}
	payloadHash := sha256Hex(body)
	signed := []string{"content-type", "host", "x-amz-date", "x-amz-target"}
	if a.Session != "" {
		signed = append(signed, "x-amz-security-token")
	}
	sort.Strings(signed)
	var canonicalHeaders strings.Builder
	for _, name := range signed {
		value := req.Header.Get(name)
		if name == "host" {
			value = req.URL.Host
		}
		canonicalHeaders.WriteString(name)
		canonicalHeaders.WriteString(":")
		canonicalHeaders.WriteString(strings.TrimSpace(value))
		canonicalHeaders.WriteString("\n")
	}
	canonicalRequest := strings.Join([]string{
		http.MethodPost, req.URL.EscapedPath(), "", canonicalHeaders.String(), strings.Join(signed, ";"), payloadHash,
	}, "\n")
	scope := strings.Join([]string{date, a.Region, "kms", "aws4_request"}, "/")
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))
	key := hmacSHA256([]byte("AWS4"+a.SecretKey), []byte(date))
	key = hmacSHA256(key, []byte(a.Region))
	key = hmacSHA256(key, []byte("kms"))
	key = hmacSHA256(key, []byte("aws4_request"))
	signature := hex.EncodeToString(hmacSHA256(key, []byte(stringToSign)))
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		a.AccessKey, scope, strings.Join(signed, ";"), signature))
	resp, err := a.Client.Do(req)
	if err != nil {
		return fmt.Errorf("AWS KMS request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("AWS KMS status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return err
		}
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}
