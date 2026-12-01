package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-source/internal/model"
)

// buildTestDeb 构造一个最小可解析的 deb（ar + control.tar.gz + data.tar.gz）
func buildTestDeb(t *testing.T, control string) []byte {
	t.Helper()

	controlTar := func() []byte {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		body := []byte(control)
		hdr := &tar.Header{Name: "./control", Mode: 0o644, Size: int64(len(body))}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("写 tar 头失败: %v", err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatalf("写 tar 内容失败: %v", err)
		}
		if err := tw.Close(); err != nil {
			t.Fatalf("关闭 tar 失败: %v", err)
		}
		var gz bytes.Buffer
		w := gzip.NewWriter(&gz)
		if _, err := w.Write(buf.Bytes()); err != nil {
			t.Fatalf("gzip 压缩失败: %v", err)
		}
		if err := w.Close(); err != nil {
			t.Fatalf("关闭 gzip 失败: %v", err)
		}
		return gz.Bytes()
	}

	writeArEntry := func(out *bytes.Buffer, name string, data []byte) {
		hdr := fmt.Sprintf("%-16s%-12s%-6s%-6s%-8s%-10s`\n", name, "0", "0", "0", "100644", fmt.Sprintf("%d", len(data)))
		out.WriteString(hdr)
		out.Write(data)
		if len(data)%2 == 1 {
			out.WriteByte('\n')
		}
	}

	var deb bytes.Buffer
	deb.WriteString("!<arch>\n")
	writeArEntry(&deb, "debian-binary", []byte("2.0\n"))
	writeArEntry(&deb, "control.tar.gz", controlTar())
	writeArEntry(&deb, "data.tar.gz", controlTar())
	return deb.Bytes()
}

const testControl = `Package: com.test.tweak
Name: 测试插件
Version: 1.2.3
Architecture: iphoneos-arm64
Section: Tweaks
Maintainer: Yuchen <i@example.com>
Author: Yuchen
Depends: mobilesubstrate (>= 0.9.5000)
Description: 第一行简介
 第二行说明
Depiction: https://example.com/depiction
Tag: Purpose::Extension
Installed-Size: 128
`

func TestParseDeb(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.deb")
	data := buildTestDeb(t, testControl)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("写测试 deb 失败: %v", err)
	}

	meta, err := ParseDeb(path)
	if err != nil {
		t.Fatalf("ParseDeb 失败: %v", err)
	}
	if meta.Package != "com.test.tweak" {
		t.Errorf("Package = %q", meta.Package)
	}
	if meta.Name != "测试插件" {
		t.Errorf("Name = %q", meta.Name)
	}
	if meta.Version != "1.2.3" {
		t.Errorf("Version = %q", meta.Version)
	}
	if meta.Architecture != "iphoneos-arm64" {
		t.Errorf("Architecture = %q", meta.Architecture)
	}
	if meta.Section != "Tweaks" {
		t.Errorf("Section = %q", meta.Section)
	}
	if meta.InstalledSize != 128 {
		t.Errorf("InstalledSize = %d", meta.InstalledSize)
	}
	if meta.FileSize != int64(len(data)) {
		t.Errorf("FileSize = %d, want %d", meta.FileSize, len(data))
	}
	if len(meta.MD5) != 32 || len(meta.SHA1) != 40 || len(meta.SHA256) != 64 {
		t.Errorf("校验和长度异常: %d/%d/%d", len(meta.MD5), len(meta.SHA1), len(meta.SHA256))
	}
	if !strings.Contains(meta.Description, "第二行说明") {
		t.Errorf("Description 续行未解析: %q", meta.Description)
	}
}

func TestBuildRepo(t *testing.T) {
	root := t.TempDir()
	slug := "test-repo"
	debsDir := DebsDir(root, slug)
	if err := os.MkdirAll(debsDir, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}

	debName := SafeDebName("com.test.tweak", "1.2.3", "iphoneos-arm64")
	if err := os.WriteFile(filepath.Join(debsDir, debName), buildTestDeb(t, testControl), 0o644); err != nil {
		t.Fatalf("写 deb 失败: %v", err)
	}

	repo := &model.JbRepo{
		ID: 1, Name: "测试源", Slug: slug,
		Description: "描述", Maintainer: "Yuchen",
		Suite: "stable", Codename: "ios",
		Architectures: "iphoneos-arm iphoneos-arm64", Components: "main",
		Version: "1.0", Enabled: 1,
	}
	pkgs := []model.JbPackage{{
		RepoID: 1, Package: "com.test.tweak", Name: "测试插件", Version: "1.2.3",
		Architecture: "iphoneos-arm64", Section: "Tweaks",
		Filename: "./debs/" + debName, Status: "active", Featured: 1,
		Depiction: "https://example.com/depiction",
	}}

	res, err := BuildRepo(repo, pkgs, root, "http://127.0.0.1:1117")
	if err != nil {
		t.Fatalf("BuildRepo 失败: %v", err)
	}
	if res.PackageCount != 1 || res.SkippedCount != 0 {
		t.Errorf("PackageCount=%d SkippedCount=%d", res.PackageCount, res.SkippedCount)
	}
	if res.SourceURL != "http://127.0.0.1:1117/jb/test-repo/" {
		t.Errorf("SourceURL = %q", res.SourceURL)
	}

	dir := RepoDir(root, slug)
	packages, err := os.ReadFile(filepath.Join(dir, "Packages"))
	if err != nil {
		t.Fatalf("读 Packages 失败: %v", err)
	}
	text := string(packages)
	for _, want := range []string{
		"Package: com.test.tweak",
		"Version: 1.2.3",
		"Architecture: iphoneos-arm64",
		"Filename: ./debs/" + debName,
		"SHA256: ",
		"Description: 第一行简介\n 第二行说明",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("Packages 缺少 %q\n---\n%s", want, text)
		}
	}

	// Packages.gz 必须能解压且与 Packages 一致
	gzData, err := os.ReadFile(filepath.Join(dir, "Packages.gz"))
	if err != nil {
		t.Fatalf("读 Packages.gz 失败: %v", err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(gzData))
	if err != nil {
		t.Fatalf("解压 Packages.gz 失败: %v", err)
	}
	var plain bytes.Buffer
	if _, err := plain.ReadFrom(zr); err != nil {
		t.Fatalf("读取 Packages.gz 失败: %v", err)
	}
	if plain.String() != text {
		t.Error("Packages.gz 与 Packages 内容不一致")
	}

	release, err := os.ReadFile(filepath.Join(dir, "Release"))
	if err != nil {
		t.Fatalf("读 Release 失败: %v", err)
	}
	relText := string(release)
	for _, want := range []string{"Label: 测试源", "Suite: stable", "MD5Sum:", "SHA256:", "SHA512:", "Packages.gz", "Packages.zst"} {
		if !strings.Contains(relText, want) {
			t.Errorf("Release 缺少 %q\n---\n%s", want, relText)
		}
	}
	if strings.Contains(relText, "\n\nMD5Sum:") {
		t.Error("Release 在 MD5Sum 前存在多余空行")
	}
	if !strings.Contains(relText, "Date: ") || !strings.Contains(relText, "+0000") {
		t.Errorf("Release Date 格式异常:\n%s", relText)
	}

	// Sileo 精选
	featured, err := os.ReadFile(filepath.Join(dir, "sileo-featured.json"))
	if err != nil {
		t.Fatalf("读 sileo-featured.json 失败: %v", err)
	}
	// 未设置任何图片时，精选包不进横幅
	if !strings.Contains(string(featured), `"FeaturedBannersView"`) || !strings.Contains(string(featured), `"itemSize"`) ||
		strings.Contains(string(featured), "com.test.tweak") {
		t.Errorf("sileo-featured.json 内容异常: %s", featured)
	}

	// 设置包横幅后进入横幅，且不使用 Depiction 作为图片
	pkgs[0].Banner = "/uploads/banner.jpg"
	if _, err := BuildRepo(repo, pkgs, root, "http://127.0.0.1:1117"); err != nil {
		t.Fatalf("BuildRepo 失败: %v", err)
	}
	featured, _ = os.ReadFile(filepath.Join(dir, "sileo-featured.json"))
	if !strings.Contains(string(featured), `"url": "http://127.0.0.1:1117/uploads/banner.jpg"`) ||
		!strings.Contains(string(featured), `"package": "com.test.tweak"`) ||
		strings.Contains(string(featured), "example.com/depiction") {
		t.Errorf("sileo-featured.json 横幅异常: %s", featured)
	}

	if _, err := os.Stat(filepath.Join(dir, "Packages.zst")); err != nil {
		t.Errorf("Packages.zst 未生成: %v", err)
	}
	_ = time.Now()
}

func TestBuildRepoSplitLineName(t *testing.T) {
	root := t.TempDir()
	slug := "nofile"
	repo := &model.JbRepo{ID: 1, Name: "空源", Slug: slug, Enabled: 1}
	pkgs := []model.JbPackage{{RepoID: 1, Package: "com.missing", Version: "1.0", Filename: "./debs/com.missing_1.0_iphoneos-arm.deb", Status: "active"}}
	res, err := BuildRepo(repo, pkgs, root, "http://localhost")
	if err != nil {
		t.Fatalf("BuildRepo 失败: %v", err)
	}
	if res.PackageCount != 0 || res.SkippedCount != 1 {
		t.Errorf("缺失 deb 应被跳过: count=%d skipped=%d", res.PackageCount, res.SkippedCount)
	}
	if len(res.Warnings) == 0 {
		t.Error("缺失 deb 应产生警告")
	}
}

func TestNormalizeArchitecturesAndTint(t *testing.T) {
	if got := NormalizeArchitectures("iphoneos-arm,iphoneos-arm64， iphoneos-arm64e"); got != "iphoneos-arm iphoneos-arm64 iphoneos-arm64e" {
		t.Errorf("NormalizeArchitectures = %q", got)
	}
	cases := map[string]string{"018084": "#018084", "#0A84FF": "#0A84FF", "abc": "#abc", "red": "", "": "", "#12345": ""}
	for in, want := range cases {
		if got := NormalizeTintColor(in); got != want {
			t.Errorf("NormalizeTintColor(%q) = %q, want %q", in, got, want)
		}
	}
}
