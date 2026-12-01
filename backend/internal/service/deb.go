// Package service 提供越狱源相关的解析与构建能力
package service

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
	"github.com/ulikunitz/xz/lzma"
)

// DebMetadata deb 包解析出的 control 元数据与文件校验和
type DebMetadata struct {
	Name           string
	Package        string
	Version        string
	Architecture   string
	Section        string
	Maintainer     string
	Author         string
	Depends        string
	Conflicts      string
	Provides       string
	Replaces       string
	Description    string
	Depiction      string
	SileoDepiction string
	Tag            string
	Icon           string
	Homepage       string
	InstalledSize  int64
	FileSize       int64
	MD5            string
	SHA1           string
	SHA256         string
	Control        map[string]string
}

// arEntry ar 归档中的一条记录
type arEntry struct {
	Name string
	Data []byte
}

// ParseDeb 解析 .deb 包：读取 ar 归档中的 control.tar.*，解出 control 文件
func ParseDeb(filePath string) (*DebMetadata, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("读取 deb 文件失败: %w", err)
	}

	controlTar, err := extractControlTar(data)
	if err != nil {
		return nil, err
	}

	controlText, err := readControlFile(controlTar)
	if err != nil {
		return nil, err
	}
	control := parseControl(controlText)

	meta := &DebMetadata{
		Name:           controlField(control, "Name"),
		Package:        controlField(control, "Package"),
		Version:        controlField(control, "Version"),
		Architecture:   controlField(control, "Architecture"),
		Section:        controlField(control, "Section"),
		Maintainer:     controlField(control, "Maintainer"),
		Author:         controlField(control, "Author"),
		Depends:        controlField(control, "Depends"),
		Conflicts:      controlField(control, "Conflicts"),
		Provides:       controlField(control, "Provides"),
		Replaces:       controlField(control, "Replaces"),
		Description:    controlField(control, "Description"),
		Depiction:      controlField(control, "Depiction"),
		SileoDepiction: controlField(control, "SileoDepiction"),
		Tag:            controlField(control, "Tag"),
		Icon:           controlField(control, "Icon"),
		Homepage:       controlField(control, "Homepage"),
		InstalledSize:  parseSizefield(control["Installed-Size"]),
		FileSize:       int64(len(data)),
		Control:        control,
	}

	m := md5.Sum(data)
	meta.MD5 = hex.EncodeToString(m[:])
	s1 := sha1.Sum(data)
	meta.SHA1 = hex.EncodeToString(s1[:])
	s2 := sha256.Sum256(data)
	meta.SHA256 = hex.EncodeToString(s2[:])

	if meta.Package == "" {
		return nil, errors.New("deb 包缺少 Package 字段")
	}
	if meta.Version == "" {
		return nil, errors.New("deb 包缺少 Version 字段")
	}
	if meta.Architecture == "" {
		meta.Architecture = "iphoneos-arm"
	}
	return meta, nil
}

// controlField 读取 control 字段，兼容 key 大小写差异
func controlField(control map[string]string, key string) string {
	if v, ok := control[key]; ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	for k, v := range control {
		if strings.EqualFold(k, key) && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// readAr 解析 ar 归档（deb 的外层容器）
func readAr(data []byte) ([]arEntry, error) {
	if len(data) < 8 || string(data[:8]) != "!<arch>\n" {
		return nil, errors.New("不是有效的 deb 包（缺少 ar 归档头）")
	}
	var entries []arEntry
	offset := 8
	for offset+60 <= len(data) {
		header := data[offset : offset+60]
		if string(header[58:60]) != "`\n" {
			return nil, errors.New("deb 包 ar 记录损坏")
		}
		name := strings.TrimSpace(string(header[0:16]))
		size, err := strconv.ParseInt(strings.TrimSpace(string(header[48:58])), 10, 64)
		if err != nil || size < 0 {
			return nil, errors.New("deb 包 ar 记录长度无效")
		}
		dataStart := offset + 60
		dataEnd := dataStart + int(size)
		if dataEnd > len(data) || dataEnd < dataStart {
			return nil, errors.New("deb 包数据不完整")
		}
		body := data[dataStart:dataEnd]

		// BSD 变体：名字写在数据开头 "#1/<len>"
		if strings.HasPrefix(name, "#1/") {
			n, err := strconv.Atoi(strings.TrimPrefix(name, "#1/"))
			if err == nil && n > 0 && n <= len(body) {
				name = strings.TrimRight(string(body[:n]), "\x00")
				body = body[n:]
			}
		}

		entries = append(entries, arEntry{Name: strings.TrimSuffix(name, "/"), Data: body})

		// 记录对齐到 2 字节边界
		offset = dataEnd
		if size%2 == 1 {
			offset++
		}
	}
	if len(entries) == 0 {
		return nil, errors.New("deb 包为空")
	}
	return entries, nil
}

// extractControlTar 取出 control.tar.* 的原始数据
func extractControlTar(debData []byte) ([]byte, error) {
	entries, err := readAr(debData)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name, "control.tar") {
			return decompressTar(e.Data, e.Name)
		}
	}
	return nil, errors.New("deb 包中未找到 control.tar")
}

// decompressTar 按扩展名解压 control.tar.*
func decompressTar(data []byte, name string) ([]byte, error) {
	br := bytes.NewReader(data)
	var reader io.Reader = br
	var err error
	switch {
	case strings.HasSuffix(name, ".gz"):
		var gz *gzip.Reader
		gz, err = gzip.NewReader(br)
		if err != nil {
			return nil, fmt.Errorf("解压 control.tar.gz 失败: %w", err)
		}
		defer gz.Close()
		reader = gz
	case strings.HasSuffix(name, ".xz"):
		var xzr io.Reader
		xzr, err = xz.NewReader(br)
		if err != nil {
			return nil, fmt.Errorf("解压 control.tar.xz 失败: %w", err)
		}
		reader = xzr
	case strings.HasSuffix(name, ".zst"):
		var zr *zstd.Decoder
		zr, err = zstd.NewReader(br)
		if err != nil {
			return nil, fmt.Errorf("解压 control.tar.zst 失败: %w", err)
		}
		defer zr.Close()
		reader = zr
	case strings.HasSuffix(name, ".lzma"):
		var lzr io.Reader
		lzr, err = lzma.NewReader(br)
		if err != nil {
			return nil, fmt.Errorf("解压 control.tar.lzma 失败: %w", err)
		}
		reader = lzr
	case strings.HasSuffix(name, ".bz2"):
		reader = bzip2.NewReader(br)
	case strings.HasSuffix(name, ".tar"):
		// 未压缩
	default:
		return nil, fmt.Errorf("不支持的 control 压缩格式: %s", name)
	}
	out, err := io.ReadAll(io.LimitReader(reader, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("解压 control.tar 失败: %w", err)
	}
	return out, nil
}

// readControlFile 从 tar 中读出 control 文件
func readControlFile(tarData []byte) (string, error) {
	tr := tar.NewReader(bytes.NewReader(tarData))
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("读取 control.tar 失败: %w", err)
		}
		name := strings.TrimPrefix(hdr.Name, "./")
		if name == "control" {
			content, err := io.ReadAll(io.LimitReader(tr, 1<<20))
			if err != nil {
				return "", fmt.Errorf("读取 control 文件失败: %w", err)
			}
			return string(content), nil
		}
	}
	return "", errors.New("control.tar 中未找到 control 文件")
}

// parseControl 解析 Debian control 文本（支持续行）
func parseControl(content string) map[string]string {
	result := map[string]string{}
	var currentKey string
	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if currentKey != "" {
				if result[currentKey] == "" {
					result[currentKey] = strings.TrimSpace(line)
				} else {
					result[currentKey] += "\n" + strings.TrimSpace(line)
				}
			}
			continue
		}
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		currentKey = strings.TrimSpace(line[:idx])
		result[currentKey] = strings.TrimSpace(line[idx+1:])
	}
	return result
}

// parseSizefield 解析 Installed-Size 数值
func parseSizefield(s string) int64 {
	s = strings.TrimSpace(s)
	var n int64
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return 0
	}
	return n
}
