package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"wenshushu-go/httphelper"
	"wenshushu-go/upload"
)

func get_tid(token string) string {
	url := "https://www.wenshushu.cn/ap/task/token"
	paramM := map[string]string{"token": token}
	param_data, err := json.Marshal(paramM)
	if err != nil {
		println("format error")
		return ""
	}

	println(string(param_data))
	body, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewBuffer(param_data), map[string]string{})
	if err != nil {
		println("Post fail")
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

	body, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewBuffer(param_json), nil)
	if err != nil {
		println("reqeust tid from code fail: ", err.Error())
		os.Exit(-1)
	}

	var rsp_json map[string]any
	err = json.Unmarshal(body, &rsp_json)
	if err != nil {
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

	body, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewBuffer(param_json), map[string]string{})
	if err != nil {
		println("Post fail")
		os.Exit(-1)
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

	resp, err := httphelper.SendRequest("GET", url, nil, nil)
	if err != nil {
		println("Get fail")
	}
	defer resp.Body.Close()

	contentLength := resp.Header.Get("Content-Length")
	println("Content-Length:", contentLength)
	length, err := strconv.Atoi(contentLength)
	if err != nil {
		println("Atoi fail")
		os.Exit(-1)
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

	body, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewBuffer(param_json), nil)
	if err != nil {
		println("Post fail")
	}

	// fmt.Print(body)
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

	body, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewBuffer(param_json), nil)
	if err != nil {
		println("Post fail")
		os.Exit(-1)
	}

	// fmt.Print(body)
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

func handle_upload(path string) {
	fmt.Printf("uploading %s\n", path)
	upload.UploadMain(path)
}

func handle_download(code string) {
	var tid string
	if len(code) == 5 {
		println("file code ", code)
		tid = get_tid_by_code(code)
	} else {
		slice := strings.Split(code, "/")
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

func main() {

	httphelper.InitHttpHelper()
	// httphelper.LoginAnonymous()
	// httphelper.GlobalHeaders["X-TOKEN"] = "wss:jvsdk29982t"
	handle_upload("./pcm.tar.gz")

	if len(os.Args) != 3 {
		println("Usage: ", os.Args[0], "[download|upload]", "param")
		os.Exit(-1)
	}

	log.SetFlags(log.LstdFlags | log.Lshortfile)

	// httphelper.GlobalHeaders["X-TOKEN"] = LoginAnonymous()
	action := os.Args[1]
	param := os.Args[2]

	if action == "upload" {
		handle_upload(param)
		os.Exit(0)
	} else if action == "download" {
		handle_download(param)
		os.Exit(0)
	}
	os.Exit(-1)
}
