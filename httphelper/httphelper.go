package httphelper

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
)

// MapTransport wraps a RoundTripper and adds global headers from a map
type MapTransport struct {
	Headers   map[string]string
	Transport http.RoundTripper
}

var GlobalHeaders = map[string]string{}
var Jar *cookiejar.Jar = nil
var Client *http.Client

func loginAnonymous() string {
	url := "https://www.wenshushu.cn/ap/login/anonymous"
	paramM := map[string]string{"dev_info": "{}"}
	param_data, err := json.Marshal(paramM)
	if err != nil {
		println("format error")
		os.Exit(-1)
	}

	resp, err := http.Post(url, "application/json", bytes.NewBuffer(param_data))
	if err != nil {
		println("Make Request fail")
		os.Exit(-1)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Println("fail to read login response")
		os.Exit(-1)
	}
	// println("login resp", string(body))

	var result map[string]any
	err = json.Unmarshal(body, &result)
	if err != nil {
		println("Convert response to json fail")
	}

	token := result["data"].(map[string]any)["token"].(string)
	println("get token: ", token)
	return token
}

func InitHttpHelper() {
	GlobalHeaders = map[string]string{
		"User-Agent":      "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:82.0) Gecko/20100101 Firefox/82.0",
		"Accept-Language": "en-US, en;q=0.9",
		"X-TOKEN":         "wss:jvybu08sl5x",
		"Content-Type":    "application/json",
		"Accept":          "*/*",
		"Accept-Encoding": "gzip, deflate, br",
		"Connection":      "keep-alive",
	}

	var err error
	Jar, err = cookiejar.New(nil)
	if err != nil {
		fmt.Printf("Fail to create cookie jar %s", err.Error())
		os.Exit(-1)
	}

	Client = &http.Client{
		Jar: Jar,
		Transport: &MapTransport{
			Headers: GlobalHeaders,
			Transport: &http.Transport{
				DisableCompression: false,
			},
		},
	}
}

func (m *MapTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// 1. Clone the request to follow best practices (don't mutate original)
	newReq := req.Clone(req.Context())

	// 2. Add all headers from your global map
	for key, value := range m.Headers {
		newReq.Header.Set(key, value)
	}

	// Print headers for debugging, including global headers
	fmt.Println("---- Request Headers ----")
	for key, values := range newReq.Header {
		for _, v := range values {
			fmt.Printf("%s: %s\n", key, v)
		}
	}
	fmt.Println("-------------------------")

	// 3. Hand off to the original transport (usually http.DefaultTransport)
	return m.Transport.RoundTrip(newReq)
}

func SendRequest(method, url string, param io.Reader, header map[string]string) (*http.Response, error) {
	request, err := http.NewRequest(method, url, param)
	if err != nil {
		panic("fail to create request: " + err.Error())
	}
	if header != nil {
		for k, v := range header {
			request.Header.Set(k, v)
		}
	}
	return SendHttpRequest(request)
}

func SendRequestAndGetBody(method, url string, param io.Reader, header map[string]string) ([]byte, error) {

	response, err := SendRequest(method, url, param, header)
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		panic("fail to read body: " + err.Error())
	}
	defer response.Body.Close()
	return body, nil
}

func SendHttpRequest(request *http.Request) (*http.Response, error) {
	response, err := Client.Do(request)
	if err != nil {
		panic("fail to send request: " + err.Error())
	}
	return response, nil
}
