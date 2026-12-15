package main

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type mockWSSServer struct {
	t            *testing.T
	srv          *httptest.Server
	epoch        string
	token        string
	mu           sync.Mutex
	putParts     map[string][]byte
	putHeaders   map[string]http.Header
	fastReplies  []string
	fastPayloads []map[string]any
	addCode      int
	dlNeed       int64
	dlURL        string
	dlContent    []byte
	dlName       string
}

func newMockWSSServer(t *testing.T) *mockWSSServer {
	t.Helper()
	m := &mockWSSServer{
		t:          t,
		epoch:      "1700000123",
		token:      "anon-tok",
		putParts:   make(map[string][]byte),
		putHeaders: make(map[string]http.Header),
		dlName:     "nested/hello.txt",
		dlContent:  []byte("hello wenshushu"),
	}
	m.srv = httptest.NewServer(http.HandlerFunc(m.handle))
	m.dlURL = m.srv.URL + "/cdn/file"
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mockWSSServer) handle(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/ap/login/anonymous":
		writeJSON(w, map[string]any{"data": map[string]string{"token": m.token}})

	case "/ap/task/token":
		var req struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			m.t.Errorf("decode /ap/task/token: %v", err)
		}
		writeJSON(w, map[string]any{"data": map[string]string{"tid": "tid12345678"}})

	case "/ap/task/mgrtask":
		writeJSON(w, map[string]any{
			"data": map[string]any{
				"expire":    "90061",
				"file_size": "1048576",
				"boxid":     "box1",
				"ufileid":   "pid1",
			},
		})

	case "/ap/ufile/list":
		writeJSON(w, map[string]any{
			"data": map[string]any{
				"fileList": []map[string]string{{"fname": m.dlName, "fid": "fid1"}},
			},
		})

	case "/ap/dl/sign":
		writeJSON(w, map[string]any{
			"data": map[string]any{"url": m.dlURL, "ttNeed": m.dlNeed},
		})

	case "/cdn/file":
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(m.dlContent)))
		_, _ = w.Write(m.dlContent)

	case "/ap/user/userinfo":
		writeJSON(w, map[string]any{"data": map[string]any{}})

	case "/ap/user/storage":
		writeJSON(w, map[string]any{
			"data": map[string]string{"rest_space": "1073741824", "send_space": "0"},
		})

	case "/ag/time":
		writeJSON(w, map[string]any{"data": map[string]string{"time": m.epoch}})

	case "/ap/task/addsend":
		raw, _ := io.ReadAll(r.Body)
		wantSig, err := cipherHeader(m.epoch, m.token, string(raw))
		if err != nil {
			m.t.Errorf("cipherHeader: %v", err)
		}
		if got := r.Header.Get("A-code"); got != wantSig {
			m.t.Errorf("A-code mismatch: got %q, want %q", got, wantSig)
		}
		if m.addCode == 1021 {
			writeJSON(w, map[string]any{"code": 1021, "message": "5", "data": nil})
			return
		}
		writeJSON(w, map[string]any{
			"code": 0,
			"data": map[string]string{"bid": "box1", "ufileid": "pre1", "tid": "tid1"},
		})

	case "/ap/uploadv2/getupid":
		writeJSON(w, map[string]any{"data": map[string]string{"upId": "up1"}})

	case "/ap/uploadv2/fast":
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		m.mu.Lock()
		idx := len(m.fastPayloads)
		m.fastPayloads = append(m.fastPayloads, req)
		reply := `{"data":{"status":0,"ufile":null}}`
		if idx < len(m.fastReplies) {
			reply = m.fastReplies[idx]
		}
		m.mu.Unlock()
		_, _ = w.Write([]byte(reply))

	case "/ap/uploadv2/psurl":
		var req struct {
			PartNu int `json:"partnu"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		partPath := fmt.Sprintf("/oss/%d", req.PartNu)
		writeJSON(w, map[string]any{"data": map[string]string{"url": m.srv.URL + partPath}})

	case "/ap/uploadv2/complete":
		writeJSON(w, map[string]any{"data": map[string]any{}})

	case "/ap/task/copysend":
		writeJSON(w, map[string]any{
			"data": map[string]string{
				"mgr_url":    "https://www.wenshushu.cn/mgr/1",
				"public_url": "https://wss1.cn/f/tid1",
			},
		})

	case "/ap/ufile/getprocess":
		writeJSON(w, map[string]any{"data": map[string]string{"rst": "success"}})

	case "/ap/bad":
		_, _ = w.Write([]byte(`{"data":{"status":"not-a-num"}}`))

	default:
		if strings.HasPrefix(r.URL.Path, "/oss/") {
			body, _ := io.ReadAll(r.Body)
			m.mu.Lock()
			m.putParts[r.URL.Path] = body
			m.putHeaders[r.URL.Path] = r.Header.Clone()
			m.mu.Unlock()
			w.WriteHeader(http.StatusOK)
			return
		}
		m.t.Errorf("unexpected request path: %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func TestFlexTypes(t *testing.T) {
	boolCases := []struct {
		raw  string
		want bool
	}{
		{"true", true},
		{"false", false},
		{"1", true},
		{"0", false},
		{`"1"`, true},
		{`"0"`, false},
		{`"true"`, true},
		{`"false"`, false},
		{`""`, false},
	}
	for _, tc := range boolCases {
		var fb flexBool
		if err := json.Unmarshal([]byte(tc.raw), &fb); err != nil {
			t.Fatalf("flexBool(%s): %v", tc.raw, err)
		}
		if bool(fb) != tc.want {
			t.Fatalf("flexBool(%s): got %v, want %v", tc.raw, fb, tc.want)
		}
	}

	numCases := []struct {
		raw  string
		want float64
	}{
		{"90061", 90061},
		{`"1048576"`, 1048576},
		{`"12.5"`, 12.5},
	}
	for _, tc := range numCases {
		var fn flexNum
		if err := json.Unmarshal([]byte(tc.raw), &fn); err != nil {
			t.Fatalf("flexNum(%s): %v", tc.raw, err)
		}
		if float64(fn) != tc.want {
			t.Fatalf("flexNum(%s): got %v, want %v", tc.raw, fn, tc.want)
		}
	}
}

func TestCipherHeaderVector(t *testing.T) {
	got, err := cipherHeader("1700000123", "anon-tok", `{"sender":"","remark":""}`)
	if err != nil {
		t.Fatal(err)
	}
	const want = "bUkaH3c6kLsNn2A3OmVCWvuw93brpk1waYgxXI+JCadOj4ELttLBykT+HVZh+u4q"
	if got != want {
		t.Fatalf("cipherHeader mismatch: got %q, want %q", got, want)
	}
}

func TestDownloadFlows(t *testing.T) {
	m := newMockWSSServer(t)
	client, err := newWenshushuClient(m.srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	origWD, _ := os.Getwd()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	// 16-char share token URL with nested filename sanitized to basename.
	if err := client.Download("https://www.wenshushu.cn/f/1234567890123456"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(tmp, "hello.txt"))
	if err != nil || !bytes.Equal(got, m.dlContent) {
		t.Fatalf("downloaded content mismatch: %q, err=%v", got, err)
	}

	// 11-char direct tid URL.
	if err := os.Remove(filepath.Join(tmp, "hello.txt")); err != nil {
		t.Fatal(err)
	}
	if err := client.Download("https://wss1.cn/f/abcdefghijk/?ref=1"); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(filepath.Join(tmp, "hello.txt"))
	if err != nil || !bytes.Equal(got, m.dlContent) {
		t.Fatalf("11-char download mismatch: %q, err=%v", got, err)
	}

	// Quota exhausted case should return cleanly without error.
	m.dlURL = ""
	m.dlNeed = 1024
	if err := client.Download("https://wss1.cn/f/abcdefghijk"); err != nil {
		t.Fatalf("quota exhausted returned error: %v", err)
	}
}

func TestSinglePartAndMultipartUpload(t *testing.T) {
	// Single-part upload (<= 2 MiB)
	m1 := newMockWSSServer(t)
	c1, err := newWenshushuClient(m1.srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	small := filepath.Join(t.TempDir(), "small.bin")
	smallData := []byte("small payload")
	if err := os.WriteFile(small, smallData, 0644); err != nil {
		t.Fatal(err)
	}
	if err := c1.Upload(small); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m1.putParts["/oss/0"], smallData) {
		t.Fatalf("single-part PUT mismatch: %q", m1.putParts["/oss/0"])
	}
	if tok := m1.putHeaders["/oss/0"].Get("X-TOKEN"); tok != "" {
		t.Fatalf("X-TOKEN leaked to pre-signed PUT: %q", tok)
	}

	// Multi-part upload (> 2 MiB)
	m2 := newMockWSSServer(t)
	c2, err := newWenshushuClient(m2.srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(t.TempDir(), "big.bin")
	bigData := bytes.Repeat([]byte("A"), chunkSize+100)
	if err := os.WriteFile(big, bigData, 0644); err != nil {
		t.Fatal(err)
	}
	if err := c2.Upload(big); err != nil {
		t.Fatal(err)
	}
	if len(m2.putParts["/oss/1"]) != chunkSize || len(m2.putParts["/oss/2"]) != 100 {
		t.Fatalf("multipart sizes mismatch: part1=%d part2=%d", len(m2.putParts["/oss/1"]), len(m2.putParts["/oss/2"]))
	}
}

func TestFastUploadAndRateLimit(t *testing.T) {
	// Single-part fast upload with numeric status=1
	m1 := newMockWSSServer(t)
	m1.fastReplies = []string{`{"data":{"status":1,"ufile":{"id":"ok"}}}`}
	c1, err := newWenshushuClient(m1.srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	small := filepath.Join(t.TempDir(), "fast.txt")
	if err := os.WriteFile(small, []byte("fast"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := c1.Upload(small); err != nil {
		t.Fatal(err)
	}
	if len(m1.putParts) != 0 {
		t.Fatalf("expected 0 PUT calls on fast upload, got %d", len(m1.putParts))
	}

	// Multi-part 2-step fast upload
	m2 := newMockWSSServer(t)
	m2.fastReplies = []string{
		`{"data":{"status":1,"ufile":null}}`,
		`{"data":{"status":true,"ufile":{"id":"ok2"}}}`,
	}
	c2, err := newWenshushuClient(m2.srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(t.TempDir(), "bigfast.bin")
	part1 := bytes.Repeat([]byte("B"), chunkSize)
	part2 := bytes.Repeat([]byte("C"), 64)
	if err := os.WriteFile(big, append(part1, part2...), 0644); err != nil {
		t.Fatal(err)
	}
	if err := c2.Upload(big); err != nil {
		t.Fatal(err)
	}
	if len(m2.fastPayloads) != 2 {
		t.Fatalf("expected 2 fast calls, got %d", len(m2.fastPayloads))
	}
	h1 := md5.Sum(part1)
	h2 := md5.Sum(part2)
	wantCM := sha1.Sum([]byte(hex.EncodeToString(h1[:]) + hex.EncodeToString(h2[:])))
	gotHash := m2.fastPayloads[1]["hash"].(map[string]any)
	if gotHash["cm"] != hex.EncodeToString(wantCM[:]) {
		t.Fatalf("cm mismatch: got %v, want %s", gotHash["cm"], hex.EncodeToString(wantCM[:]))
	}

	// Rate limit 1021 should exit cleanly without error
	m3 := newMockWSSServer(t)
	m3.addCode = 1021
	c3, err := newWenshushuClient(m3.srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c3.Upload(small); err != nil {
		t.Fatalf("rate limit returned error: %v", err)
	}
}

func TestPostJSONWrapErrLocation(t *testing.T) {
	m := newMockWSSServer(t)
	client, err := newWenshushuClient(m.srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Status flexNum `json:"status"`
	}
	_, err = client.postJSON("/ap/bad", nil, nil, &out)
	if err == nil || !strings.Contains(err.Error(), "POST /ap/bad") || !strings.Contains(err.Error(), "wss.go:") {
		t.Fatalf("expected wrapped error with endpoint and file:line, got %v", err)
	}
}
