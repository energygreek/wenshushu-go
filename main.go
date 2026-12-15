package main

import (
	"bytes"
	"crypto/cipher"
	"crypto/des"
	"crypto/md5"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	baseURL     = "https://www.wenshushu.cn"
	chunkSize   = 2 * 1024 * 1024 // 2 MiB
	b58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	userAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:82.0) Gecko/20100101 Firefox/82.0"
)

func b58Encode(data []byte) []byte {
	x := new(big.Int).SetBytes(data)
	base := big.NewInt(58)
	zero := big.NewInt(0)
	mod := new(big.Int)

	var out []byte
	for x.Cmp(zero) > 0 {
		x.DivMod(x, base, mod)
		out = append(out, b58Alphabet[mod.Int64()])
	}
	for _, b := range data {
		if b != 0 {
			break
		}
		out = append(out, b58Alphabet[0])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func cipherHeader(epochtime, token, body string) (string, error) {
	if len(epochtime) < 5 {
		return "", fmt.Errorf("invalid epochtime: %q", epochtime)
	}
	sum := md5.Sum([]byte(body + token))
	digestHex := []byte(hex.EncodeToString(sum[:]))
	b58 := b58Encode(digestHex)

	// Pick 5 digits indexed by reversed timestamp, then append "000" to form 8-byte DES key/IV.
	var keyIV [8]byte
	for i := range 5 {
		idx := int(epochtime[len(epochtime)-1-i] - '0')
		if idx < 0 || idx >= len(epochtime) {
			return "", fmt.Errorf("invalid epochtime index in %q", epochtime)
		}
		keyIV[i] = epochtime[idx]
	}
	copy(keyIV[5:], "000")

	padLen := des.BlockSize - (len(b58) % des.BlockSize)
	padded := make([]byte, len(b58)+padLen)
	copy(padded, b58)
	for i := len(b58); i < len(padded); i++ {
		padded[i] = byte(padLen)
	}

	block, err := des.NewCipher(keyIV[:])
	if err != nil {
		return "", err
	}
	cipher.NewCBCEncrypter(block, keyIV[:]).CryptBlocks(padded, padded)
	return base64.StdEncoding.EncodeToString(padded), nil
}

// flexNum decodes JSON values that may arrive as either a string or a number.
type flexNum float64

func (f *flexNum) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) >= 2 && b[0] == '"' && b[len(b)-1] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}
		*f = flexNum(v)
		return nil
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*f = flexNum(v)
	return nil
}

// flexBool decodes JSON values that may arrive as bool, number (0/1), or string.
type flexBool bool

func (fb *flexBool) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	var v bool
	if err := json.Unmarshal(b, &v); err == nil {
		*fb = flexBool(v)
		return nil
	}
	var n flexNum
	if err := json.Unmarshal(b, &n); err == nil {
		*fb = flexBool(n != 0)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*fb = flexBool(s != "" && s != "0" && !strings.EqualFold(s, "false"))
		return nil
	}
	return fmt.Errorf("cannot unmarshal %s into flexBool", string(b))
}

func wrapErr(err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	msg := fmt.Sprintf(format, args...)
	if _, file, line, ok := runtime.Caller(1); ok {
		return fmt.Errorf("%s (%s:%d): %w", msg, filepath.Base(file), line, err)
	}
	return fmt.Errorf("%s: %w", msg, err)
}

type apiEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// WenshushuClient handles anonymous Wenshushu uploads and downloads.
type WenshushuClient struct {
	httpClient *http.Client
	putClient  *http.Client
	baseURL    string
	token      string
}

func NewWenshushuClient() (*WenshushuClient, error) {
	return newWenshushuClient(baseURL, nil)
}

func newWenshushuClient(apiBase string, transport http.RoundTripper) (*WenshushuClient, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	c := &WenshushuClient{
		httpClient: &http.Client{Jar: jar, Transport: transport},
		putClient:  &http.Client{Transport: transport},
		baseURL:    strings.TrimRight(apiBase, "/"),
	}
	var login struct {
		Token string `json:"token"`
	}
	if _, err := c.postJSON("/ap/login/anonymous", map[string]string{"dev_info": "{}"}, nil, &login); err != nil {
		return nil, err
	}
	c.token = login.Token
	return c, nil
}

func (c *WenshushuClient) postJSON(path string, payload any, extraHeaders map[string]string, out any) (apiEnvelope, error) {
	var body []byte
	var err error
	switch v := payload.(type) {
	case nil:
		body = []byte("{}")
	case []byte:
		body = v
	default:
		body, err = json.Marshal(v)
		if err != nil {
			return apiEnvelope{}, err
		}
	}

	req, err := http.NewRequest(http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return apiEnvelope{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "en-US, en;q=0.9") // Required; otherwise API returns code -1
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("X-TOKEN", c.token)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return apiEnvelope{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return apiEnvelope{}, fmt.Errorf("POST %s: HTTP %s", path, resp.Status)
	}

	var env apiEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return apiEnvelope{}, wrapErr(err, "POST %s decode envelope", path)
	}
	if out != nil && len(env.Data) > 0 && !bytes.Equal(bytes.TrimSpace(env.Data), []byte("null")) {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return env, wrapErr(err, "POST %s unmarshal data", path)
		}
	}
	return env, nil
}

func (c *WenshushuClient) getTime() (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/ag/time", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "en-US, en;q=0.9")
	req.Header.Set("Prod", "com.wenshushu.web.pc")
	req.Header.Set("Referer", c.baseURL+"/")
	if c.token != "" {
		req.Header.Set("X-TOKEN", c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("GET /ag/time: HTTP %s", resp.Status)
	}

	var env struct {
		Data struct {
			Time string `json:"time"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return "", err
	}
	return env.Data.Time, nil
}

func (c *WenshushuClient) Download(raw string) error {
	var rawURL string
	if len(raw) == 5 {
		url, err := c.getTidByCode(raw)
		if err != nil {
			return err
		}
		rawURL = url
	}
	clean := strings.TrimRight(strings.SplitN(rawURL, "?", 2)[0], "/")
	segs := strings.Split(clean, "/")
	slug := segs[len(segs)-1]

	var tid string
	switch len(slug) {
	case 16:
		var tok struct {
			TID string `json:"tid"`
		}
		if _, err := c.postJSON("/ap/task/token", map[string]string{"token": slug}, nil, &tok); err != nil {
			return err
		}
		tid = tok.TID
	case 11:
		tid = slug
	default:
		return fmt.Errorf("无法识别的分享链接或口令: %s", rawURL)
	}

	var mgr struct {
		Expire   flexNum `json:"expire"`
		FileSize flexNum `json:"file_size"`
		BoxID    string  `json:"boxid"`
		UFileID  string  `json:"ufileid"`
	}
	if _, err := c.postJSON("/ap/task/mgrtask", map[string]string{"tid": tid, "password": ""}, nil, &mgr); err != nil {
		return err
	}

	exp := int64(mgr.Expire)
	days := exp / 86400
	rem := exp % 86400
	hours := rem / 3600
	rem %= 3600
	minutes := rem / 60
	seconds := rem % 60
	fmt.Printf("文件过期时间:%d天%d时%d分%d秒\n", days, hours, minutes, seconds)
	fmt.Printf("文件大小:%.2fMB\n", math.Round(float64(mgr.FileSize)/1024/1024*100)/100)

	var listed struct {
		FileList []struct {
			FName string `json:"fname"`
			FID   string `json:"fid"`
		} `json:"fileList"`
	}
	listReq := map[string]any{
		"start":   0,
		"sort":    map[string]string{"name": "asc"},
		"bid":     mgr.BoxID,
		"pid":     mgr.UFileID,
		"type":    1,
		"options": map[string]string{"uploader": "true"},
		"size":    50,
	}
	if _, err := c.postJSON("/ap/ufile/list", listReq, nil, &listed); err != nil {
		return err
	}
	if len(listed.FileList) == 0 {
		return errors.New("未找到可下载的文件")
	}

	fname := filepath.Base(listed.FileList[0].FName)
	fid := listed.FileList[0].FID
	fmt.Printf("文件名:%s\n", fname)

	var dl struct {
		URL    string  `json:"url"`
		TTNeed flexNum `json:"ttNeed"`
	}
	if _, err := c.postJSON("/ap/dl/sign", map[string]any{"consumeCode": 0, "type": 1, "ufileid": fid}, nil, &dl); err != nil {
		return err
	}
	if dl.URL == "" && dl.TTNeed != 0 {
		fmt.Println("对方的分享流量不足")
		return nil
	}

	fmt.Print("开始下载!\r")
	req, err := http.NewRequest(http.MethodGet, dl.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download HTTP %s", resp.Status)
	}

	out, err := os.Create(fname)
	if err != nil {
		return err
	}
	defer out.Close()

	buf := make([]byte, chunkSize)
	total := resp.ContentLength
	var downloaded int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return err
			}
			downloaded += int64(n)
			if total > 0 {
				fmt.Printf("下载进度:%d%%\r", downloaded*100/total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	fmt.Println("下载完成:100%")
	return nil
}

func (c *WenshushuClient) Upload(filePath string) error {
	info, err := os.Stat(filePath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("路径是目录而非文件: %s", filePath)
	}

	fileSize := info.Size()
	isPart := fileSize > chunkSize
	fname := filepath.Base(filePath)

	if _, err := c.postJSON("/ap/user/userinfo", map[string]string{"plat": "pcweb"}, nil, nil); err != nil {
		return err
	}
	var storage struct {
		RestSpace flexNum `json:"rest_space"`
		SendSpace flexNum `json:"send_space"`
	}
	if _, err := c.postJSON("/ap/user/storage", nil, nil, &storage); err != nil {
		return err
	}
	const gb = 1024 * 1024 * 1024
	restGB := math.Round(float64(storage.RestSpace)/gb*100) / 100
	sendGB := math.Round(float64(storage.SendSpace)/gb*100) / 100
	totalGB := math.Round(float64(storage.RestSpace+storage.SendSpace)/gb*100) / 100
	fmt.Printf("当前已用空间:%.2fGB,剩余空间:%.2fGB,总空间:%.2fGB\n", sendGB, restGB, totalGB)

	epochtime, err := c.getTime()
	if err != nil {
		return err
	}

	reqData := struct {
		Sender            string   `json:"sender"`
		Remark            string   `json:"remark"`
		IsExtension       bool     `json:"isextension"`
		NotSaveTo         bool     `json:"notSaveTo"`
		NotDownload       bool     `json:"notDownload"`
		NotPreview        bool     `json:"notPreview"`
		DownPreCountLimit int      `json:"downPreCountLimit"`
		TrafficStatus     int      `json:"trafficStatus"`
		Pwd               string   `json:"pwd"`
		Expire            string   `json:"expire"`
		Recvs             []string `json:"recvs"`
		FileSize          int64    `json:"file_size"`
		FileCount         int      `json:"file_count"`
	}{
		Expire:    "1",
		Recvs:     []string{"social", "public"},
		FileSize:  fileSize,
		FileCount: 1,
	}
	// Server signs the raw JSON text + X-TOKEN; serialize once so header and body match.
	body, err := json.Marshal(reqData)
	if err != nil {
		return err
	}
	aCode, err := cipherHeader(epochtime, c.token, string(body))
	if err != nil {
		return err
	}

	var addData struct {
		BID     string `json:"bid"`
		UFileID string `json:"ufileid"`
		TID     string `json:"tid"`
	}
	env, err := c.postJSON("/ap/task/addsend", body, map[string]string{
		"A-code":   aCode,
		"Prod":     "com.wenshushu.web.pc",
		"Referer":  c.baseURL + "/",
		"Origin":   c.baseURL,
		"Req-Time": epochtime,
	}, &addData)
	if err != nil {
		return err
	}
	if env.Code == 1021 {
		fmt.Printf("操作太快啦！请%s秒后重试\n", env.Message)
		return nil
	}
	if addData.TID == "" {
		return errors.New("需要滑动验证码")
	}

	var upIDResp struct {
		UpID string `json:"upId"`
	}
	if _, err := c.postJSON("/ap/uploadv2/getupid", map[string]any{
		"preid":      addData.UFileID,
		"boxid":      addData.BID,
		"linkid":     addData.TID,
		"utype":      "sendcopy",
		"originUpid": "",
		"length":     fileSize,
		"count":      1,
	}, nil, &upIDResp); err != nil {
		return err
	}
	upID := upIDResp.UpID

	fastDone, err := c.tryFastUpload(filePath, fname, isPart, addData.BID, addData.UFileID, addData.TID, upID)
	if err != nil {
		return err
	}
	if fastDone {
		return nil
	}

	if isPart {
		fmt.Println("文件正在被分块上传！")
		parts := int((fileSize + chunkSize - 1) / chunkSize)
		var nextPart atomic.Int64
		var completed atomic.Int64
		errCh := make(chan error, parts)
		var wg sync.WaitGroup

		workers := min(parts, 4)
		for range workers {
			wg.Go(func() {
				for {
					idx := int(nextPart.Add(1) - 1)
					if idx >= parts {
						return
					}
					offset := int64(idx) * chunkSize
					size := int64(chunkSize)
					if offset+size > fileSize {
						size = fileSize - offset
					}
					if err := c.uploadPart(filePath, fname, upID, true, offset, size, idx+1); err != nil {
						errCh <- err
						return
					}
					done := completed.Add(1)
					fmt.Printf("分块进度:%d%%\r", done*100/int64(parts))
				}
			})
		}
		wg.Wait()
		close(errCh)
		if err := <-errCh; err != nil {
			return err
		}
		fmt.Println("上传完成:100%")
	} else {
		fmt.Println("文件被整块上传！")
		if err := c.uploadPart(filePath, fname, upID, false, 0, fileSize, 0); err != nil {
			return err
		}
		fmt.Println("上传完成:100%")
	}

	if _, err := c.postJSON("/ap/uploadv2/complete", map[string]any{
		"ispart": isPart,
		"fname":  fname,
		"upId":   upID,
		"location": map[string]string{
			"boxid": addData.BID,
			"preid": addData.UFileID,
		},
	}, nil, nil); err != nil {
		return err
	}
	if err := c.printLinks(addData.BID, addData.TID, addData.UFileID); err != nil {
		return err
	}
	return c.waitProcess(upID)
}

func (c *WenshushuClient) tryFastUpload(filePath, fname string, isPart bool, boxID, preID, tid, upID string) (bool, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return false, err
	}
	defer f.Close()

	var head []byte
	if isPart {
		head = make([]byte, chunkSize)
		n, err := io.ReadFull(f, head)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return false, err
		}
		head = head[:n]
	} else {
		head, err = io.ReadAll(f)
		if err != nil {
			return false, err
		}
	}

	cm1Sum := md5.Sum(head)
	cs1Sum := sha1.Sum(head)
	cm1 := hex.EncodeToString(cm1Sum[:])
	cs1 := hex.EncodeToString(cs1Sum[:])

	hashMap := map[string]string{"cm1": cm1, "cs1": cs1}
	if !isPart {
		cmSum := sha1.Sum([]byte(cm1))
		hashMap["cm"] = hex.EncodeToString(cmSum[:])
	}
	payload := map[string]any{
		"hash": hashMap,
		"uf":   map[string]string{"name": fname, "boxid": boxID, "preid": preID},
		"upId": upID,
	}

	for i := 0; i < 2; i++ {
		var res struct {
			Status flexBool        `json:"status"`
			UFile  json.RawMessage `json:"ufile"`
		}
		if _, err := c.postJSON("/ap/uploadv2/fast", payload, nil, &res); err != nil {
			return false, err
		}
		hasUFile := len(res.UFile) > 0 && !bytes.Equal(bytes.TrimSpace(res.UFile), []byte("null"))
		if bool(res.Status) && hasUFile {
			fmt.Printf("文件%s可以被秒传！\n", fname)
			if err := c.waitProcess(upID); err != nil {
				return false, err
			}
			if err := c.printLinks(boxID, tid, preID); err != nil {
				return false, err
			}
			return true, nil
		}
		if !bool(res.Status) {
			break
		}

		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return false, err
		}
		var md5s strings.Builder
		buf := make([]byte, chunkSize)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				s := md5.Sum(buf[:n])
				md5s.WriteString(hex.EncodeToString(s[:]))
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				return false, err
			}
		}
		cmSum := sha1.Sum([]byte(md5s.String()))
		hashMap["cm"] = hex.EncodeToString(cmSum[:])
	}
	return false, nil
}

func (c *WenshushuClient) uploadPart(filePath, fname, upID string, isPart bool, offset, size int64, partNo int) error {
	psPayload := map[string]any{
		"ispart": isPart,
		"fname":  fname,
		"fsize":  size,
		"upId":   upID,
	}
	if isPart {
		psPayload["partnu"] = partNo
	}
	var ps struct {
		URL string `json:"url"`
	}
	if _, err := c.postJSON("/ap/uploadv2/psurl", psPayload, nil, &ps); err != nil {
		return err
	}

	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	chunk := make([]byte, size)
	if _, err := io.ReadFull(io.NewSectionReader(f, offset, size), chunk); err != nil {
		return err
	}

	// Do not reuse session headers/cookies on pre-signed object storage URLs.
	req, err := http.NewRequest(http.MethodPut, ps.URL, bytes.NewReader(chunk))
	if err != nil {
		return err
	}
	resp, err := c.putClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("PUT part %d: HTTP %s", partNo, resp.Status)
	}
	return nil
}

func (c *WenshushuClient) waitProcess(upID string) error {
	for {
		var proc struct {
			Rst string `json:"rst"`
		}
		if _, err := c.postJSON("/ap/ufile/getprocess", map[string]string{"processId": upID}, nil, &proc); err != nil {
			return err
		}
		if proc.Rst == "success" {
			return nil
		}
		time.Sleep(time.Second)
	}
}

func (c *WenshushuClient) getTidByCode(code string) (string, error) {
	uri := "/ap/task/use_code"

	var proc struct {
		Tid string `json:"tid"`
	}

	if _, err := c.postJSON(uri, map[string]string{"code": code}, nil, &proc); err != nil {
		return "", err
	}
	return proc.Tid, nil
}

func (c *WenshushuClient) printLinks(boxID, tid, preID string) error {
	var links struct {
		MgrURL    string `json:"mgr_url"`
		PublicURL string `json:"public_url"`
	}
	if _, err := c.postJSON("/ap/task/copysend", map[string]string{
		"bid":     boxID,
		"tid":     tid,
		"ufileid": preID,
	}, nil, &links); err != nil {
		return err
	}

	var downloadCode struct {
		Code    string `json:"code"`
		CodeExp int    `json:"code_exp"`
	}

	if _, err := c.postJSON("/ap/task/get_code", map[string]any{
		"tid":       tid,
		"is_create": true,
	}, nil, &downloadCode); err != nil {
		return err
	}
	fmt.Printf("个人管理链接：%s\n", links.MgrURL)
	fmt.Printf("公共链接：%s\n", links.PublicURL)
	fmt.Printf("取件码：%s\n", downloadCode.Code)
	return nil
}

func main() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s <upload|u|download|d> <target>\n", os.Args[0])
		fmt.Fprintln(os.Stderr, "\nWenshushu CLI upload/download tool")
	}
	flag.Parse()
	if flag.NArg() != 2 {
		flag.Usage()
		os.Exit(2)
	}

	action := strings.ToLower(flag.Arg(0))
	target := flag.Arg(1)

	var err error
	switch action {
	case "upload", "u":
		var client *WenshushuClient
		client, err = NewWenshushuClient()
		if err == nil {
			err = client.Upload(target)
		}
	case "download", "d":
		var client *WenshushuClient
		client, err = NewWenshushuClient()
		if err == nil {
			err = client.Download(target)
		}
	default:
		flag.Usage()
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
