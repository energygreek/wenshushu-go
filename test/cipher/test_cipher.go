package main

import (
	"fmt"
	"wenshushu-go/upload"
)

func main() {
	var file_size int = 1024
	epoch := "1713890000"
	token := "sample_token"
	data := upload.UploadRequest{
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

	result, _ := upload.GetCipherheader(epoch, token, data)
	fmt.Println(result)
}
