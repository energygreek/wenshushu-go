package upload

import (
	"bytes"
	"crypto/cipher"
	"crypto/des"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"wenshushu-go/httphelper"

	"github.com/btcsuite/btcutil/base58"
)

type UploadRequest struct {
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
}

// OptimizedCipher generates the specific header required by the API.
func GetCipherheader(epochtime, token string, rawJSON []byte) (string, error) {
	// 1. JSON Marshal with manual space injection to match Python's 'separators=(", ", ": ")'
	// This is significantly faster than using a custom encoder for simple objects.
	payload := bytes.ReplaceAll(rawJSON, []byte(","), []byte(", "))
	payload = bytes.ReplaceAll(payload, []byte(":"), []byte(": "))

	// 2. MD5 Hash calculation
	h := md5.New()
	h.Write(payload)
	h.Write([]byte(token))
	md5Hex := fmt.Sprintf("%x", h.Sum(nil))

	// 3. Base58 Encoding
	b58Result := base58.Encode([]byte(md5Hex))

	// 4. Optimized Key/IV Generation (no string reversal/re-allocation)
	key := make([]byte, 8)
	n := len(epochtime)
	for i := range 5 {
		// Python logic: epochtime[int(epochtime[-1-i])]
		idx := int(epochtime[n-1-i] - '0')
		key[i] = epochtime[idx]
	}
	copy(key[5:], "000")

	// 5. DES CBC Encryption
	block, err := des.NewCipher(key)
	if err != nil {
		return "", err
	}

	// PKCS7 Padding inline
	paddingLen := des.BlockSize - (len(b58Result) % des.BlockSize)
	padded := append([]byte(b58Result), bytes.Repeat([]byte{byte(paddingLen)}, paddingLen)...)

	// Encrypt
	encrypter := cipher.NewCBCEncrypter(block, key)
	encrypted := make([]byte, len(padded))
	encrypter.CryptBlocks(encrypted, padded)

	return base64.StdEncoding.EncodeToString(encrypted), nil
}

func get_epochtime() string {
	url := "https://www.wenshushu.cn/ag/time"
	epoch_header := map[string]string{
		"Prod":    "com.wenshushu.web.pc",
		"Referer": "https://www.wenshushu.cn/",
	}

	body, err := httphelper.SendRequestAndGetBody("GET", url, nil, epoch_header)
	if err != nil {
		println("error request")
	}

	var rsp map[string]any
	err = json.Unmarshal(body, &rsp)
	if err != nil {
		panic("fail to parse body")
	}
	return rsp["data"].(map[string]any)["time"].(string)
	//# epochtime expires in 60s
}
