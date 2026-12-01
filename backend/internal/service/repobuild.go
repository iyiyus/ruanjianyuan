package service

import (
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	"go-source/internal/model"
)

// JbRepoRoot 越狱源存储根目录（相对工作目录）
const JbRepoRoot = "./uploads/jb"

// BuildResult 索引构建结果
type BuildResult struct {
	Dir          string   `json:"dir"`
	Files        []string `json:"files"`
	PackageCount int      `json:"package_count"`
	SkippedCount int      `json:"skipped_count"`
	Warnings     []string `json:"warnings"`
	SourceURL    string   `json:"source_url"`
}

// RepoDir 源目录
func RepoDir(root, slug string) string {
	return filepath.Join(root, slug)
}

// DebsDir deb 文件目录
func DebsDir(root, slug string) string {
	return filepath.Join(RepoDir(root, slug), "debs")
}

// SafeDebName 生成安全的 deb 文件名
func SafeDebName(pkg, version, arch string) string {
	clean := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
				r == '.', r == '-', r == '_', r == '+':
				b.WriteRune(r)
			default:
				b.WriteByte('_')
			}
		}
		out := strings.Trim(b.String(), "_")
		if out == "" {
			out = "pkg"
		}
		return out
	}
	name := clean(pkg) + "_" + clean(version)
	if strings.TrimSpace(arch) != "" {
		name += "_" + clean(arch)
	}
	return name + ".deb"
}

// BuildRepo 为单个源生成 Cydia/Sileo 索引文件
//
// 生成：Packages、Packages.gz、Packages.zst、Release、repo.json、sileo-featured.json、CydiaIcon.png
func BuildRepo(repo *model.JbRepo, pkgs []model.JbPackage, rootDir, baseURL string) (*BuildResult, error) {
	dir := RepoDir(rootDir, repo.Slug)
	if err := os.MkdirAll(filepath.Join(dir, "debs"), 0o755); err != nil {
		return nil, fmt.Errorf("创建源目录失败: %w", err)
	}

	result := &BuildResult{Dir: dir, SourceURL: strings.TrimRight(baseURL, "/") + "/jb/" + repo.Slug + "/"}

	type stanza struct {
		text string
		key  string
	}
	var stanzas []stanza
	var featured []model.JbPackage

	for _, p := range pkgs {
		if strings.EqualFold(p.Status, "hidden") {
			result.SkippedCount++
			continue
		}
		filename := normalizeFilename(p.Filename)
		if filename == "" {
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s 缺少 deb 文件名，已跳过", p.Package))
			result.SkippedCount++
			continue
		}
		filePath := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(filename, "./")))
		if _, err := os.Stat(filePath); err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s %s 的 deb 文件不存在: %s", p.Package, p.Version, filename))
			result.SkippedCount++
			continue
		}

		size := p.Size
		md5sum, sha1sum, sha256sum := p.MD5, p.SHA1, p.SHA256
		if size <= 0 || md5sum == "" || sha1sum == "" || sha256sum == "" {
			s, m5, s1, s256, err := hashDebFile(filePath)
			if err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("%s %s 计算校验和失败: %v", p.Package, p.Version, err))
				result.SkippedCount++
				continue
			}
			size, md5sum, sha1sum, sha256sum = s, m5, s1, s256
		}

		// 数据库字段缺失时用 deb 内 control 的信息补齐，保证 Cydia/Sileo 显示完整
		if p.Name == "" || p.Architecture == "" || p.Section == "" || p.Maintainer == "" ||
			p.Author == "" || p.Description == "" || p.Depiction == "" || p.Tag == "" ||
			p.InstalledSize == 0 || p.Depends == "" || p.Homepage == "" {
			if meta, err := ParseDeb(filePath); err == nil {
				mergeDebMeta(&p, meta)
			}
		}

		var b strings.Builder
		writeControlField(&b, "Package", p.Package)
		if p.Name != "" {
			writeControlField(&b, "Name", p.Name)
		}
		writeControlField(&b, "Version", p.Version)
		arch := p.Architecture
		if arch == "" {
			arch = "iphoneos-arm"
		}
		writeControlField(&b, "Architecture", arch)
		if p.Section != "" {
			writeControlField(&b, "Section", p.Section)
		}
		if p.Maintainer != "" {
			writeControlField(&b, "Maintainer", p.Maintainer)
		}
		if p.Author != "" {
			writeControlField(&b, "Author", p.Author)
		}
		if p.Depends != "" {
			writeControlField(&b, "Depends", p.Depends)
		}
		if p.Conflicts != "" {
			writeControlField(&b, "Conflicts", p.Conflicts)
		}
		if p.Provides != "" {
			writeControlField(&b, "Provides", p.Provides)
		}
		if p.Replaces != "" {
			writeControlField(&b, "Replaces", p.Replaces)
		}
		if p.Homepage != "" {
			writeControlField(&b, "Homepage", p.Homepage)
		}
		writeControlField(&b, "Filename", filename)
		writeControlField(&b, "Size", fmt.Sprintf("%d", size))
		writeControlField(&b, "MD5sum", md5sum)
		writeControlField(&b, "SHA1", sha1sum)
		writeControlField(&b, "SHA256", sha256sum)
		if p.InstalledSize > 0 {
			writeControlField(&b, "Installed-Size", fmt.Sprintf("%d", p.InstalledSize))
		}
		if p.Icon != "" {
			writeControlField(&b, "Icon", p.Icon)
		}
		if p.Depiction != "" {
			writeControlField(&b, "Depiction", p.Depiction)
		}
		if p.SileoDepiction != "" {
			writeControlField(&b, "SileoDepiction", p.SileoDepiction)
		}
		if p.Tag != "" {
			writeControlField(&b, "Tag", p.Tag)
		}
		if p.Description != "" {
			b.WriteString("Description: " + escapeControlDescription(p.Description) + "\n")
		}

		stanzas = append(stanzas, stanza{text: b.String(), key: strings.ToLower(p.Package + "\x00" + p.Version)})
		result.PackageCount++
		if p.Featured == 1 {
			featured = append(featured, p)
		}
	}

	sort.Slice(stanzas, func(i, j int) bool { return stanzas[i].key < stanzas[j].key })

	var body bytes.Buffer
	for i, s := range stanzas {
		if i > 0 {
			body.WriteString("\n")
		}
		body.WriteString(s.text)
	}
	packagesContent := body.Bytes()

	packagesPath := filepath.Join(dir, "Packages")
	if err := os.WriteFile(packagesPath, packagesContent, 0o644); err != nil {
		return nil, fmt.Errorf("写入 Packages 失败: %w", err)
	}
	gzPath := filepath.Join(dir, "Packages.gz")
	if err := writeGzipFile(gzPath, packagesContent); err != nil {
		return nil, fmt.Errorf("写入 Packages.gz 失败: %w", err)
	}
	zstPath := filepath.Join(dir, "Packages.zst")
	if err := writeZstdFile(zstPath, packagesContent); err != nil {
		return nil, fmt.Errorf("写入 Packages.zst 失败: %w", err)
	}

	releasePath := filepath.Join(dir, "Release")
	if err := writeReleaseFile(releasePath, []string{packagesPath, gzPath, zstPath}, repo); err != nil {
		return nil, fmt.Errorf("写入 Release 失败: %w", err)
	}

	// Sileo 源元数据
	repoMeta := map[string]interface{}{
		"url":         result.SourceURL,
		"name":        defaultString(repo.Name, repo.Slug),
		"description": repo.Description,
		"icon":        absoluteAsset(baseURL, repo.Icon),
		"banner":      absoluteAsset(baseURL, repo.Banner),
		"tintColor":   defaultString(NormalizeTintColor(repo.TintColor), "#2cb5e8"),
	}
	metaPath := filepath.Join(dir, "repo.json")
	if data, err := json.MarshalIndent(repoMeta, "", "  "); err == nil {
		if err := os.WriteFile(metaPath, data, 0o644); err != nil {
			return nil, fmt.Errorf("写入 repo.json 失败: %w", err)
		}
	}

	// Sileo 精选
	featuredPath := filepath.Join(dir, "sileo-featured.json")
	if err := writeFeaturedFile(featuredPath, featured, repo, baseURL); err != nil {
		return nil, fmt.Errorf("写入 sileo-featured.json 失败: %w", err)
	}

	// 源图标
	if err := ensureCydiaIcon(dir, repo.Icon); err != nil {
		result.Warnings = append(result.Warnings, "源图标处理失败: "+err.Error())
	}

	result.Files = []string{"Packages", "Packages.gz", "Packages.zst", "Release", "repo.json", "sileo-featured.json"}
	return result, nil
}

// normalizeFilename 统一为 "./debs/xxx.deb"
func normalizeFilename(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
	if name == "" {
		return ""
	}
	name = strings.TrimPrefix(name, "./")
	name = strings.TrimPrefix(name, "/")
	if !strings.HasPrefix(name, "debs/") {
		name = "debs/" + filepath.Base(name)
	}
	return "./" + name
}

// writeControlField 写入一条 control 字段（空值跳过）
func writeControlField(b *strings.Builder, key, value string) {
	b.WriteString(key)
	b.WriteString(": ")
	b.WriteString(value)
	b.WriteString("\n")
}

// escapeControlDescription 处理多行描述：续行缩进，空行写成 " ."
func escapeControlDescription(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	var b strings.Builder
	for i, line := range lines {
		line = strings.TrimRight(line, " ")
		if i == 0 {
			if line == "" {
				b.WriteString(".")
			} else {
				b.WriteString(line)
			}
			continue
		}
		b.WriteString("\n")
		if line == "" {
			b.WriteString(" .")
		} else {
			b.WriteString(" " + line)
		}
	}
	return b.String()
}

// mergeDebMeta 用 deb control 的信息补齐数据库里缺失的字段
func mergeDebMeta(p *model.JbPackage, m *DebMetadata) {
	if p.Name == "" {
		p.Name = m.Name
	}
	if p.Version == "" {
		p.Version = m.Version
	}
	if p.Architecture == "" {
		p.Architecture = m.Architecture
	}
	if p.Section == "" {
		p.Section = m.Section
	}
	if p.Maintainer == "" {
		p.Maintainer = m.Maintainer
	}
	if p.Author == "" {
		p.Author = m.Author
	}
	if p.Depends == "" {
		p.Depends = m.Depends
	}
	if p.Conflicts == "" {
		p.Conflicts = m.Conflicts
	}
	if p.Provides == "" {
		p.Provides = m.Provides
	}
	if p.Replaces == "" {
		p.Replaces = m.Replaces
	}
	if p.Description == "" {
		p.Description = m.Description
	}
	if p.Depiction == "" {
		p.Depiction = m.Depiction
	}
	if p.SileoDepiction == "" {
		p.SileoDepiction = m.SileoDepiction
	}
	if p.Tag == "" {
		p.Tag = m.Tag
	}
	if p.Icon == "" {
		p.Icon = m.Icon
	}
	if p.Homepage == "" {
		p.Homepage = m.Homepage
	}
	if p.InstalledSize == 0 {
		p.InstalledSize = m.InstalledSize
	}
}

func defaultString(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func writeGzipFile(path string, data []byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := gzip.NewWriter(f)
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

func writeZstdFile(path string, data []byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := zstd.NewWriter(f, zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

// writeReleaseFile 生成 Release（含各压缩索引的 MD5Sum/SHA256/SHA512）
func writeReleaseFile(releasePath string, indexPaths []string, repo *model.JbRepo) error {
	var b bytes.Buffer
	b.WriteString("Origin: " + defaultString(repo.Maintainer, repo.Name) + "\n")
	b.WriteString("Label: " + defaultString(repo.Name, repo.Slug) + "\n")
	b.WriteString("Suite: " + defaultString(repo.Suite, "stable") + "\n")
	b.WriteString("Version: " + defaultString(repo.Version, "1.0") + "\n")
	b.WriteString("Codename: " + defaultString(repo.Codename, "ios") + "\n")
	b.WriteString("Architectures: " + defaultString(NormalizeArchitectures(repo.Architectures), "iphoneos-arm iphoneos-arm64") + "\n")
	b.WriteString("Components: " + defaultString(repo.Components, "main") + "\n")
	if repo.Description != "" {
		b.WriteString("Description: " + strings.ReplaceAll(repo.Description, "\n", " ") + "\n")
	}
	b.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\n")
	b.WriteString("Acquire-By-Hash: no\n")

	type sum struct {
		name   string
		md5    string
		sha256 string
		sha512 string
		size   int64
	}
	var sums []sum
	for _, p := range indexPaths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		m := md5.Sum(data)
		s256 := sha256.Sum256(data)
		s512 := sha512.Sum512(data)
		sums = append(sums, sum{
			name:   filepath.Base(p),
			md5:    hex.EncodeToString(m[:]),
			sha256: hex.EncodeToString(s256[:]),
			sha512: hex.EncodeToString(s512[:]),
			size:   int64(len(data)),
		})
	}

	b.WriteString("MD5Sum:\n")
	for _, s := range sums {
		fmt.Fprintf(&b, " %s %d %s\n", s.md5, s.size, s.name)
	}
	b.WriteString("SHA256:\n")
	for _, s := range sums {
		fmt.Fprintf(&b, " %s %d %s\n", s.sha256, s.size, s.name)
	}
	b.WriteString("SHA512:\n")
	for _, s := range sums {
		fmt.Fprintf(&b, " %s %d %s\n", s.sha512, s.size, s.name)
	}
	return os.WriteFile(releasePath, b.Bytes(), 0o644)
}

// writeFeaturedFile 生成 Sileo 精选横幅配置（FeaturedBannersView 格式）
// 横幅图片优先级：包横幅 → 源横幅 → 包图标 → 源图标；都没有的包不进横幅
func writeFeaturedFile(path string, featured []model.JbPackage, repo *model.JbRepo, baseURL string) error {
	type banner struct {
		URL        string `json:"url"`
		Title      string `json:"title"`
		Package    string `json:"package"`
		HideShadow bool   `json:"hideShadow"`
	}
	banners := make([]banner, 0, len(featured))
	for _, p := range featured {
		img := firstNonEmpty(p.Banner, repo.Banner, p.Icon, repo.Icon)
		if img == "" {
			continue
		}
		title := p.Name
		if title == "" {
			title = p.Package
		}
		banners = append(banners, banner{URL: absoluteAsset(baseURL, img), Title: title, Package: p.Package})
	}
	payload := map[string]interface{}{
		"class":            "FeaturedBannersView",
		"itemSize":         "{263, 148}",
		"itemCornerRadius": 8,
		"banners":          banners,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// NormalizeArchitectures 架构列表统一为空格分隔（Debian Release 规范）
func NormalizeArchitectures(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}), " ")
}

// NormalizeTintColor 主题色补齐 "#" 前缀，非法值返回空
func NormalizeTintColor(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	hex := strings.TrimPrefix(s, "#")
	switch len(hex) {
	case 3, 6, 8:
	default:
		return ""
	}
	for _, r := range hex {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return ""
		}
	}
	return "#" + hex
}

// HashDebFile 计算文件大小与 md5/sha1/sha256
func HashDebFile(path string) (size int64, md5sum, sha1sum, sha256sum string, err error) {
	return hashDebFile(path)
}

// ensureCydiaIcon 生成源根目录的 CydiaIcon.png
// icon 支持 http(s) 绝对地址，或站内 /uploads/... 相对路径
func ensureCydiaIcon(repoDir, icon string) error {
	icon = strings.TrimSpace(icon)
	if icon == "" {
		return nil
	}
	var data []byte
	if strings.HasPrefix(icon, "http://") || strings.HasPrefix(icon, "https://") {
		req, err := http.NewRequest(http.MethodGet, icon, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605.1.15")
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("图标下载失败: HTTP %d", resp.StatusCode)
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			return err
		}
	} else {
		rel := strings.TrimPrefix(icon, "/")
		if rel == "" {
			return nil
		}
		// /uploads/xxx -> ./uploads/xxx
		local := filepath.Join(".", filepath.FromSlash(rel))
		d, err := os.ReadFile(local)
		if err != nil {
			return err
		}
		data = d
	}
	if len(data) == 0 {
		return nil
	}
	return os.WriteFile(filepath.Join(repoDir, "CydiaIcon.png"), toPNG(data), 0o644)
}

// absoluteAsset 把相对资源路径补成完整 URL，客户端才能直接加载
func absoluteAsset(baseURL, asset string) string {
	asset = strings.TrimSpace(asset)
	if asset == "" {
		return ""
	}
	lower := strings.ToLower(asset)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return asset
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return asset
	}
	return base + "/" + strings.TrimPrefix(asset, "/")
}

var pngMagic = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}

// toPNG 保证 CydiaIcon.png 是真正的 PNG，jpg/gif 上传也能被客户端正确显示
func toPNG(data []byte) []byte {
	if len(data) >= 8 && bytes.Equal(data[:8], pngMagic) {
		return data
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return data
	}
	return buf.Bytes()
}

// hashDebFile 计算 deb 的 md5/sha1/sha256 与大小
func hashDebFile(path string) (size int64, md5sum, sha1sum, sha256sum string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	h5 := md5.New()
	h1 := sha1.New()
	h256 := sha256.New()
	n, err := io.Copy(io.MultiWriter(h5, h1, h256), f)
	if err != nil {
		return
	}
	size = n
	md5sum = hex.EncodeToString(h5.Sum(nil))
	sha1sum = hex.EncodeToString(h1.Sum(nil))
	sha256sum = hex.EncodeToString(h256.Sum(nil))
	return
}
