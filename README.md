# 文叔叔下载器cli wenshushu-go
[wenshushu](https://www.wenshushu.cn/)支持不限速上传和下载，而且免登录，上传的文件可以保存24小时，非常方便。文叔叔下载要在网页操作，ssh到远程服务器上就没下载了，于是在Github找到一个python版本的[cli](https://github.com/Aruelius/wenshushu)。Golang可以跨平台编译成二进制文件，用起来比python方便，所以照着用Golang重写了一遍，并支持取件码下载。

## 编译
```
go build
```

## 下载
```
wenshushu-go 文叔叔的分享链接/取件码
```
