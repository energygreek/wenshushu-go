# 文叔叔下载器cli wenshushu-go
[wenshushu](https://www.wenshushu.cn/)支持不限速上传和下载，而且免登录，上传的文件可以保存24小时，非常方便。文叔叔下载要在网页操作，ssh到远程服务器上就没下载了，于是在Github找到一个python版本的[cli](https://github.com/Aruelius/wenshushu)。Golang可以跨平台编译成二进制文件，用起来比python方便，所以照着用Golang重写了一遍，并支持取件码下载。

## 编译
```
go build
```

## 获取取件码

curl 'https://www.wenshushu.cn/ap/task/get_code' \
-X 'POST' \
-H 'Accept: application/json, text/plain, */*' \
-H 'Content-Type: application/json;charset=utf-8' \
-H 'Accept-Language: en-US, en-um;q=0.9' \
-H 'Referer: https://www.wenshushu.cn/' \
-H 'Origin: https://www.wenshushu.cn' \
-H 'User-Agent: Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/60.5 Safari/605.1.15' \
-H 'Content-Length: 38' \
-H 'Accept-Encoding: gzip, deflate, br, zstd' \
-H 'Sec-Fetch-Dest: empty' \
-H 'Sec-Fetch-Mode: cors' \
-H 'Sec-Fetch-Site: same-origin' \
-H 'Prod: com.wenshushu.web.pc' \
-H 'X-TOKEN: wss:llmjhbx6691' \
--data-raw '{"tid":"ru9opopou4a","is_create":true}'

==>
{
    "code": 0,
    "message": "success",
    "data": {
        "code": "kwtgz",
        "code_exp": 300
    }
}