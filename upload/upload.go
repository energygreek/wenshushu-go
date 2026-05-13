package upload

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
	"wenshushu-go/httphelper"
)

var chunk_size int64 = 2097152
var ispart bool = false

func read_file(block_size int64, filePath string) []byte {
	// partnu := 0
	block, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Print("fail to read")
		return nil
	}
	return block
}

func sha1_str(s []byte) []byte {
	hashlib := sha1.New()

	cm := hashlib.Sum(s)
	return cm
}

func calc_file_hash(hashtype string, block []byte) []byte {
	var hash_code []byte
	if hashtype == "MD5" {
		hashlib := md5.New()
		hash_code = hashlib.Sum(block)
	} else if hashtype == "SHA1" {
		hashlib := sha1.New()
		hash_code = hashlib.Sum(block)
	}

	return hash_code
}

func storage() {
	url := "https://www.wenshushu.cn/ap/user/storage"
	json_str := map[string]string{}
	param_data, _ := json.Marshal(json_str)

	body, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewBuffer(param_data), nil)
	if err != nil {
		log.Printf("storage request error: %v", err)
		os.Exit(-1)
	}

	// fmt.Print(body)
	var result map[string]any
	err = json.Unmarshal(body, &result)
	if err != nil {
		println("Convert response to json fail")
		os.Exit(-1)
	}

	data_map, ok := result["data"].(map[string]any)
	if !ok {
		panic("data is not a map[string]any")
	}

	rest_space, ok := data_map["rest_space"].(string)
	if !ok {
		panic("rest_space is not a string")
	}

	send_space, ok := data_map["send_space"].(string)
	if !ok {
		panic("send_space is not a string")
	}

	rest_space_int, err := strconv.Atoi(rest_space)
	if err != nil {
		log.Printf("convert restSpace error: %v\n", err)
		os.Exit(-1)
	}

	send_space_int, err := strconv.Atoi(send_space)
	if err != nil {
		log.Printf("convert restSpace error: %v\n", err)
		os.Exit(-1)
	}

	storage_space := (rest_space_int + send_space_int) / 1024
	fmt.Printf("当前已用空间:{%f}GB,剩余空间:{%f}GB,总空间:{%f}GB\n",
		math.Round(math.Pow(float64(send_space_int), 3)),
		math.Round(math.Pow(float64(rest_space_int), 3)),
		math.Round(math.Pow(float64(storage_space), 3)),
	)
}

func userinfo() {
	url := "https://www.wenshushu.cn/ap/user/userinfo"
	json_str := map[string]string{"plat": "pcweb"}
	param_data, err := json.Marshal(json_str)
	if err != nil {
		log.Printf("json marshal userinfo error: %v", err)
		os.Exit(-1)
	}

	_, err = httphelper.SendRequest("POST", url, bytes.NewReader(param_data), nil)
	if err != nil {
		log.Printf("userinfo request fail, error: %v", err)
		os.Exit(-1)
	}
}

func get_up_id(bid string, ufileid string, tid string, file_size int64) string {
	url := "https://www.wenshushu.cn/ap/uploadv2/getupid"

	type TransferData struct {
		Preid      string `json:"preid"`
		Boxid      string `json:"boxid"`
		Linkid     string `json:"linkid"`
		Utype      string `json:"utype"`
		OriginUpid string `json:"originUpid"`
		Length     int64  `json:"length"`
		Count      int    `json:"count"`
	}

	transfer_data := TransferData{
		Preid:      ufileid,
		Boxid:      bid,
		Linkid:     tid,
		Utype:      "sendcopy",
		OriginUpid: "",
		Length:     file_size,
		Count:      1,
	}

	raw, err := json.Marshal(transfer_data)
	if err != nil {
		log.Printf("error: %v \n", err)
		os.Exit(-1)
	}

	r, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewReader(raw), nil)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	var result map[string]any
	err = json.Unmarshal(r, &result)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	return result["data"].(map[string]interface{})["upId"].(string)
}

func addsend(file_size int64) (string, string, string, string) {
	userinfo()
	storage()
	epochtime := get_epochtime()
	req_data := UploadRequest{
		Sender:            "",
		Remark:            "",
		IsExtension:       false,
		NotSaveTo:         false,
		NotDownload:       false,
		NotPreview:        false,
		DownPreCountLimit: 0,
		TrafficStatus:     0,
		Pwd:               "",
		Expire:            "1",
		Recvs: []string{
			"social",
			"public",
		},
		FileSize:  file_size,
		FileCount: 1,
	}
	param_data, err := json.Marshal(req_data)
	if err != nil {
		println("format error")
		os.Exit(-1)
	}
	// POST的内容在服务端会以字串形式接受然后直接拼接X-TOKEN，不会先反序列化JSON字串再拼接
	// 加密函数中的JSON序列化与此处的JSON序列化的字串形式两者必须完全一致，否则校验失败

	url := "https://www.wenshushu.cn/ap/task/addsend"
	acode, _ := GetCipherheader(epochtime, httphelper.GlobalHeaders["X-TOKEN"], param_data)
	headers := map[string]string{
		"A-code":   acode,
		"Prod":     "com.wenshushu.web.pc",
		"Referer":  "https://www.wenshushu.cn/",
		"Origin":   "https://www.wenshushu.cn",
		"Req-Time": epochtime,
	}

	rsp, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewBuffer(param_data), headers)

	var result map[string]any
	err = json.Unmarshal(rsp, &result)
	if err != nil {
		println("format error")
		os.Exit(-1)
	}

	if result["code"].(int) == 1021 {
		fmt.Printf("操作太快啦！请{rsp[\"%s\"]}秒后重试\n", result["message"].(string))
		os.Exit(0)
	}

	data := result["data"].(map[string]interface{})
	if data == nil {
		fmt.Println("需要滑动验证码")
		os.Exit(0)
	}
	bid, ufileid, tid := data["bid"].(string), data["ufileid"].(string), data["tid"].(string)
	upId := get_up_id(bid, ufileid, tid, file_size)
	return bid, ufileid, tid, upId
}

type PsurlArgs struct {
	fname     string
	upId      string
	file_size int
	partnu    int
}

func psurl(psurl_args PsurlArgs) string {

	type PsurlRequest struct {
		Ispart   bool   `json:"ispart"`
		Fname    string `json:"fname"`
		FileSize int    `json:"fsize"`
		UpId     string `json:"upId"`
		Partnu   int    `json:"partnu"`
	}

	payload := PsurlRequest{
		Ispart:   ispart,
		Fname:    psurl_args.fname,
		FileSize: psurl_args.file_size,
		UpId:     psurl_args.upId,
	}

	if ispart {
		payload.Partnu = psurl_args.partnu
	}

	param_data, err := json.Marshal(payload)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	url := "https://www.wenshushu.cn/ap/uploadv2/psurl"
	rsp, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewReader(param_data), nil)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	var result map[string]any
	err = json.Unmarshal(rsp, &result)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}
	url = result["data"].(map[string]any)["url"].(string) // url expires in 600s (10 minutes)
	return url
}

func copysend(boxid string, taskid string, preid string) {
	url := "https://www.wenshushu.cn/ap/task/copysend"
	json_data := map[string]string{
		"bid":     boxid,
		"tid":     taskid,
		"ufileid": preid,
	}

	param, err := json.Marshal(json_data)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	rsp, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewReader(param), nil)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	var result map[string]any
	err = json.Unmarshal(rsp, &result)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	fmt.Printf("个人管理链接：{%s}", result["data"].(map[string]any)["mgr_url"].(string))
	fmt.Printf("公共链接：{%s}", result["data"].(map[string]any)["public_url"].(string))
}

func fast(filePath string, filesize int64) (string, string, string, string, string) {
	boxid, preid, taskid, upId := addsend(filesize)

	file_content, err := os.ReadFile(filePath)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	cm1 := calc_file_hash("MD5", file_content)
	cs1 := calc_file_hash("SHA1", file_content)
	cm := sha1_str(cm1)
	name := filepath.Base(filePath)

	type HashData struct {
		CM  string `json:"cm"`  // MD5
		CM1 string `json:"cm1"` // MD5
		CS1 string `json:"cs1"` // SHA1
	}
	type FileData struct {
		Name  string `json:"name"`
		BoxID string `json:"boxid"`
		PreID string `json:"preid"`
	}

	type FastRequest struct {
		Hash HashData `json:"hash"`
		UF   FileData `json:"uf"`
		UpID string   `json:"upId"`
	}

	payload := FastRequest{
		Hash: HashData{
			CM1: string(cm1), // MD5
			CS1: string(cs1), // SHA1
		},
		UF: FileData{
			Name:  name,
			BoxID: boxid,
			PreID: preid,
		},
		UpID: upId,
	}

	if !ispart {
		payload.Hash.CM = string(cm) // sha1 the md5 result
	}

	param, err := json.Marshal(payload)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	url := "https://www.wenshushu.cn/ap/uploadv2/fast"

	for _ = range 2 {
		rsp, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewReader(param), nil)
		if err != nil {
			log.Printf("error: %v\n", err)
			os.Exit(-1)
		}

		var result map[string]any
		err = json.Unmarshal(rsp, &result)
		if err != nil {
			log.Printf("error: %v\n", err)
			os.Exit(-1)
		}

		can_fast := result["data"].(map[string]any)["status"].(bool)
		ufile := result["data"].(map[string]any)["ufile"].(bool)

		if can_fast && !ufile {
			hash_codes := []byte("")
			for true {
				block := read_file(filesize, filePath)
				if block == nil {
					break
				}
				block_hash := calc_file_hash("MD5", block)
				hash_codes = append(hash_codes, block_hash...)
			}
			payload.Hash.CM = string(sha1_str(hash_codes))
		} else if can_fast && ufile {
			fmt.Printf("文件%s可以被秒传!", name)
			getprocess(upId)
			copysend(boxid, taskid, preid)
			os.Exit(0)
		}
	}
	return name, taskid, boxid, preid, upId
}

func getprocess(upId string) bool {
	url := "https://www.wenshushu.cn/ap/ufile/getprocess"
	json_data := map[string]string{
		"processId": upId,
	}

	param, err := json.Marshal(json_data)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	for true {
		r, err := httphelper.SendRequestAndGetBody("POST", url, bytes.NewBuffer(param), nil)
		if err != nil {
			log.Printf("error: %v\n", err)
			os.Exit(-1)
		}

		result := map[string]any{}

		err = json.Unmarshal(r, &result)
		if result["data"].(map[string]any)["rst"].(string) == "success" {
			return true
		}
		time.Sleep(1)
	}

	return true
}

func complete(fname string, upId string, tid string, boxid string, preid string) {
	url := "https://www.wenshushu.cn/ap/uploadv2/complete"

	type LocationInfo struct {
		BoxID string `json:"boxid"`
		PreID string `json:"preid"`
	}

	type PartData struct {
		IsPart   bool         `json:"ispart"`
		FName    string       `json:"fname"`
		UpID     string       `json:"upId"`
		Location LocationInfo `json:"location"`
	}

	json_data := PartData{
		IsPart: ispart,
		FName:  fname,
		UpID:   upId,
		Location: LocationInfo{
			BoxID: boxid,
			PreID: preid,
		},
	}

	param, err := json.Marshal(json_data)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	rsp, err := httphelper.SendRequest("POST", url, bytes.NewBuffer(param), nil)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	fmt.Print(rsp)
	copysend(boxid, tid, preid)
}

func file_put(psurl_args PsurlArgs, fn string, offset int64, read_size int) {

	file, err := os.Open("example.txt")
	if err != nil {
		fmt.Println("Error opening file:", err)
		return
	}
	defer file.Close()
	buffer := make([]byte, read_size)
	file.ReadAt(buffer, offset)

	url := psurl(psurl_args)

	rsp, err := httphelper.SendRequestAndGetBody("PUT", url, bytes.NewBuffer(buffer), nil)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	fmt.Print(rsp)

	defer wg.Done()
}

var wg sync.WaitGroup

func UploadMain(filePath string) {

	fi, err := os.Stat(filePath)
	if err != nil {
		log.Printf("error: %v\n", err)
		os.Exit(-1)
	}

	file_size := fi.Size()

	ispart = false
	if file_size > chunk_size {
		ispart = true
	}

	fname, tid, boxid, preid, upId := fast(filePath, file_size)
	if ispart {
		fmt.Printf("文件正在被分块上传！")
		max_workers := 4
		for range max_workers {

			for i := range (file_size + chunk_size - 1) / chunk_size {
				ul_size := chunk_size
				if chunk_size*(i+1) > file_size {
					ul_size = file_size % chunk_size
				}

				wg.Add(1)

				psurl_args := PsurlArgs{fname, upId, int(ul_size), int(i + 1)}
				go file_put(psurl_args, filePath, chunk_size*i, int(ul_size))
			}

			wg.Wait()

			// count := 0
			// {
			// 	count += 1
			// 	sp := count / future_length * 100
			// 	fmt.Printf("分块进度:{%s}% \r", sp)
			// 	if sp == 100 {
			// 		print("上传完成:100%")
			// 	}
			// }
		}
	} else {
		print("文件被整块上传！")
		psurl_args := PsurlArgs{fname, upId, int(file_size), 0}
		file_put(psurl_args, filePath, 0, int(file_size))
		print("上传完成:100%")
	}
	complete(fname, upId, tid, boxid, preid)
	getprocess(upId)

}
