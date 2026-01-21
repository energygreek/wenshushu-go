package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strconv"
	"strings"
)

var client http.Client
var token string

func login_anonymous(url string) string {

	paramM := map[string]string{"dev_info": "{}"}
	param_data, err := json.Marshal(paramM)
	if err != nil {
		println("format error")
		os.Exit(-1)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(param_data))
	if err != nil {
		println("Make Request fail")
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:82.0) Gecko/20100101 Firefox/82.0")
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		println("Do fail")
		os.Exit(-1)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		println("Read body fail")
		os.Exit(-1)
	}
	// println("login resp", string(body))

	var result map[string]any
	err = json.Unmarshal(body, &result)
	if err != nil {
		println("Convert response to json fail")
	}

	token := result["data"].(map[string]any)["token"].(string)
	println("token: ", token)
	return token
}

func new_request(method, url string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}

	req.Header.Set("X-TOKEN", token)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:82.0) Gecko/20100101 Firefox/82.0")
	req.Header.Set("Accept-Language", "en-US, en;q=0.9")
	req.Header.Set("Content-Type", "application/json")

	rsp, err := client.Do(req)
	if err != nil {
		println(url, method, "Do fail")
		return nil, err
	}

	if rsp.StatusCode != 200 {
		println("Status Code: ", rsp.Status)
	}
	return rsp, nil
}

func get_tid(token string) string {
	url := "https://www.wenshushu.cn/ap/task/token"
	paramM := map[string]string{"token": token}
	param_data, err := json.Marshal(paramM)
	if err != nil {
		println("format error")
		return ""
	}

	println(string(param_data))
	resp, err := new_request("POST", url, bytes.NewBuffer(param_data))
	if err != nil {
		println("Post fail")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		println("Read body fail")
	}
	// println("get tid body", string(body))

	var result map[string]any
	err = json.Unmarshal(body, &result)
	if err != nil {
		println("Convert response to json fail")
	}

	// return r.json()['data']['tid']
	tid := result["data"].(map[string]any)["tid"].(string)

	println("tid: ", tid)
	return tid
}

func get_tid_by_code(code string) string {
	url := "https://www.wenshushu.cn/ap/task/use_code"

	param := map[string]string{
		"code": code,
	}

	param_json, err := json.Marshal(param)
	if err != nil {
		println("convert code map to json fail")
		os.Exit(-1)
	}

	rsp, err := new_request("POST", url, bytes.NewBuffer(param_json))
	if err != nil {
		println("reqeust tid from code fail: ", err.Error())
		os.Exit(-1)
	}

	var rsp_json map[string]any
	if err := json.NewDecoder(rsp.Body).Decode(&rsp_json); err != nil {
		println("decode code response json fail ", err.Error())
		os.Exit(-1)
	}

	tid := rsp_json["data"].(map[string]any)["tid"].(string)

	println("get tid from code: ", tid)
	return tid
}

func mgrtask(tid string) (string, string) {
	url := "https://www.wenshushu.cn/ap/task/mgrtask"
	paramM := map[string]string{"tid": tid, "password": ""}
	param_json, err := json.Marshal(paramM)
	if err != nil {
		println("format error")
		return "", ""
	}

	resp, err := new_request("POST", url, bytes.NewBuffer(param_json))
	if err != nil {
		println("Post fail")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		println("Read body fail")
	}

	// println(string(body))

	var result map[string]any
	err = json.Unmarshal(body, &result)
	if err != nil {
		println("Convert response to json fail")
	}

	data := result["data"].(map[string]any)
	expire := data["expire"].(string)
	println(expire)

	file_size := data["file_size"].(string)
	println(file_size)

	box_id := data["boxid"].(string)
	ufileid := data["ufileid"].(string)

	println("box_id", box_id, "ufileid", ufileid)

	return box_id, ufileid
}

func down_handle(url string, filename string) {
	println("Downloading ", url)

	resp, err := new_request("GET", url, nil)
	if err != nil {
		println("Get fail")
	}
	defer resp.Body.Close()

	contentLength := resp.Header.Get("Content-Length")
	println("Content-Length:", contentLength)
	length, err := strconv.Atoi(contentLength)
	if err != nil {
		println("Atoi fail")
	}

	out, err := os.Create(filename)
	if err != nil {
		println("Create file fail")
	}
	defer out.Close()

	write_length, err := io.Copy(out, resp.Body)
	if err != nil {
		println("fail to copy from http to file")
	}
	if length != int(write_length) {
		println("Copy length less than length in the header", write_length, length)
	}

	println("Finish download: ", filename)
}

func sign(bid string, fid string, filename string) {
	url := "https://www.wenshushu.cn/ap/dl/sign"
	param_param := map[string]any{
		"consumeCode": 0,
		"type":        1,
		"ufileid":     fid,
	}

	param_json, err := json.Marshal(param_param)
	if err != nil {
		println("Serilize body fail")
	}

	resp, err := new_request("POST", url, bytes.NewBuffer(param_json))
	if err != nil {
		println("Post fail")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		println("Read body fail")
	}

	// println(string(body))

	var result map[string]any
	err = json.Unmarshal(body, &result)
	if err != nil {
		println("Convert response to json fail")
	}

	download_url := result["data"].(map[string]any)["url"].(string)
	ttNeed := result["data"].(map[string]any)["ttNeed"].(string)

	if len(download_url) == 0 && ttNeed != "0" {
		println("对方的分享流量不足")
		os.Exit(-1)
	}

	down_handle(download_url, filename)
}

func list_files(tid string) {
	bid, pid := mgrtask(tid)

	url := "https://www.wenshushu.cn/ap/ufile/list"
	param_param := map[string]any{
		"start": 0,
		"sort": map[string]any{
			"name": "asc",
		},
		"bid":  bid,
		"pid":  pid,
		"type": 1,
		"options": map[string]any{
			"uploader": "true",
		},
		"size": 50,
	}

	param_json, err := json.Marshal(param_param)
	if err != nil {
		println("Serilize body fail")
	}

	resp, err := new_request("POST", url, bytes.NewBuffer(param_json))
	if err != nil {
		println("Post fail")
	}

	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		println("Read body fail")
	}

	// print(string(body))

	var result map[string]any
	err = json.Unmarshal(body, &result)
	if err != nil {
		println("Convert response to json fail")
	}

	fileList := result["data"].(map[string]any)["fileList"].([]any)
	filename := fileList[0].(map[string]any)["fname"].(string)
	fid := fileList[0].(map[string]any)["fid"].(string)

	print("filename ", filename, "fid ", fid)

	sign(bid, fid, filename)
}

func main() {
	println(os.Args[0])
	println(os.Args[1])
	param := os.Args[1]

	jar, err := cookiejar.New(nil)
	if err != nil {
		println("Fail to create cookie jar %s", err.Error())
		os.Exit(-1)
	}
	client = http.Client{
		Jar: jar,
	}

	url := "https://www.wenshushu.cn/ap/login/anonymous"
	token = login_anonymous(url)

	var tid string
	if len(param) == 5 {
		println("file code ", param)
		tid = get_tid_by_code(param)
	} else {
		slice := strings.Split(param, "/")
		file_token := slice[len(slice)-1]
		println("file token ", file_token)

		if len(file_token) == 16 {
			tid = get_tid(file_token)
		} else if len(file_token) == 11 {
			tid = file_token
		}
	}
	println(tid)
	list_files(tid)
}
