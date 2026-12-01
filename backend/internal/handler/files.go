package handler

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go-source/internal/response"
	"go-source/internal/service"
)

// ==================== 资源库管理（本地文件管理） ====================

// fileRoot 可管理的根目录
type fileRoot struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	AbsPath   string `json:"abs_path"`
	URLPrefix string `json:"-"`         // 公开访问前缀，空表示不可直接访问
	ReadOnly  bool   `json:"readonly"`  // 只读：不允许上传、新建、删除
	Clearable bool   `json:"clearable"` // 允许一键清空
	dir       string
	protected []string // 只读子目录（相对根目录）
}

func fileRoots() []fileRoot {
	roots := []fileRoot{
		{Key: "uploads", Name: "上传目录", dir: "./uploads", URLPrefix: "/uploads/", protected: []string{"jb"}},
		{Key: "jb", Name: "越狱源目录", dir: service.JbRepoRoot, URLPrefix: "/jb/", ReadOnly: true},
		{Key: "pending", Name: "deb 暂存", dir: jbPendingDir(), Clearable: true},
	}
	for i := range roots {
		if abs, err := filepath.Abs(roots[i].dir); err == nil {
			roots[i].AbsPath = abs
		}
	}
	return roots
}

func findFileRoot(key string) (*fileRoot, error) {
	for _, r := range fileRoots() {
		if r.Key == key {
			rr := r
			return &rr, nil
		}
	}
	return nil, errors.New("目录不存在")
}

// resolve 把相对路径解析为根目录内的绝对路径，越界返回错误
func (r *fileRoot) resolve(rel string) (abs, cleanRel string, err error) {
	rel = strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." {
			return "", "", errors.New("路径越界")
		}
	}
	cleanRel = strings.TrimPrefix(filepath.ToSlash(filepath.Clean("/"+rel)), "/")
	abs = filepath.Join(r.AbsPath, filepath.FromSlash(cleanRel))
	if !within(r.AbsPath, abs) {
		return "", "", errors.New("路径越界")
	}
	// 软链接指向根目录外时拒绝
	if real, e := filepath.EvalSymlinks(abs); e == nil {
		rootReal, e2 := filepath.EvalSymlinks(r.AbsPath)
		if e2 != nil {
			rootReal = r.AbsPath
		}
		if !within(rootReal, real) {
			return "", "", errors.New("路径越界")
		}
	}
	return abs, cleanRel, nil
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// isReadOnly 根目录只读或位于受保护子目录
func (r *fileRoot) isReadOnly(cleanRel string) bool {
	if r.ReadOnly {
		return true
	}
	// 统一小写比较，避免 Windows 下用 JB/Jb 绕过
	cleanRel = strings.ToLower(cleanRel)
	for _, p := range r.protected {
		if cleanRel == p || strings.HasPrefix(cleanRel, p+"/") {
			return true
		}
	}
	return false
}

func (r *fileRoot) fileURL(cleanRel string) string {
	if r.URLPrefix == "" {
		return ""
	}
	parts := strings.Split(cleanRel, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return r.URLPrefix + strings.Join(parts, "/")
}

var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".bmp": true, ".ico": true}

// blockedUploadExts 禁止上传的类型：/uploads 与后台同源，可执行脚本会造成 XSS 等风险
var blockedUploadExts = map[string]bool{
	".html": true, ".htm": true, ".xhtml": true, ".shtml": true, ".svg": true, ".svgz": true,
	".js": true, ".mjs": true, ".php": true, ".jsp": true, ".asp": true, ".aspx": true,
	".sh": true, ".exe": true, ".bat": true, ".cmd": true,
}

type fileItem struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	IsDir    bool   `json:"is_dir"`
	Size     int64  `json:"size"`
	ModTime  int64  `json:"mod_time"`
	Ext      string `json:"ext"`
	URL      string `json:"url"`
	IsImage  bool   `json:"is_image"`
	ReadOnly bool   `json:"readonly"`
}

func (r *fileRoot) toItem(cleanRel string, info fs.FileInfo) fileItem {
	ext := strings.ToLower(filepath.Ext(info.Name()))
	it := fileItem{
		Name:     info.Name(),
		Path:     cleanRel,
		IsDir:    info.IsDir(),
		ModTime:  info.ModTime().Unix(),
		ReadOnly: r.isReadOnly(cleanRel),
	}
	if !info.IsDir() {
		it.Size = info.Size()
		it.Ext = strings.TrimPrefix(ext, ".")
		it.IsImage = imageExts[ext]
		it.URL = r.fileURL(cleanRel)
	}
	return it
}

func joinRel(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

// validName 校验文件/文件夹名
func validName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "", errors.New("名称不能为空")
	}
	if len([]rune(name)) > 120 {
		return "", errors.New("名称过长")
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return "", errors.New(`名称不能包含 / \ : * ? " < > |`)
	}
	for _, r := range name {
		if r < 0x20 {
			return "", errors.New("名称包含非法字符")
		}
	}
	return name, nil
}

// uniquePath 同名时追加 (1)、(2)…
func uniquePath(dir, name string) string {
	p := filepath.Join(dir, name)
	if _, err := os.Lstat(p); os.IsNotExist(err) {
		return p
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			return p
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%d%s", base, time.Now().UnixNano(), ext))
}

// GetFileRoots 可管理的目录
func GetFileRoots(c *gin.Context) {
	response.OK(c, fileRoots())
}

// GetFileList 列出目录内容（文件夹在前，按名称排序）
func GetFileList(c *gin.Context) {
	root, err := findFileRoot(c.Query("root"))
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	abs, rel, err := root.resolve(c.Query("path"))
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	if rel == "" {
		_ = os.MkdirAll(abs, 0o755)
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		response.Fail(c, "目录不存在或无法读取")
		return
	}
	items := make([]fileItem, 0, len(entries))
	var totalSize int64
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		it := root.toItem(joinRel(rel, e.Name()), info)
		totalSize += it.Size
		items = append(items, it)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	parent := ""
	if idx := strings.LastIndex(rel, "/"); idx >= 0 {
		parent = rel[:idx]
	}
	response.OK(c, gin.H{
		"root":       root.Key,
		"path":       rel,
		"parent":     parent,
		"abs_path":   abs,
		"readonly":   root.isReadOnly(rel),
		"clearable":  root.Clearable,
		"items":      items,
		"total_size": totalSize,
	})
}

// GetImageLibrary 全站图片库：递归列出上传目录（含越狱源目录）下的全部图片，按修改时间倒序分页
func GetImageLibrary(c *gin.Context) {
	current, _ := strconv.Atoi(c.DefaultQuery("current", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "60"))
	if current < 1 {
		current = 1
	}
	if size < 1 || size > 500 {
		size = 60
	}
	keyword := strings.ToLower(strings.TrimSpace(c.Query("keyword")))

	root, _ := findFileRoot("uploads")
	var list []fileItem
	_ = filepath.WalkDir(root.AbsPath, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if !imageExts[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil
		}
		if keyword != "" && !strings.Contains(strings.ToLower(d.Name()), keyword) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root.AbsPath, p)
		if err != nil {
			return nil
		}
		list = append(list, root.toItem(filepath.ToSlash(rel), info))
		return nil
	})
	sort.SliceStable(list, func(i, j int) bool { return list[i].ModTime > list[j].ModTime })

	total := len(list)
	start := (current - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	response.Page(c, list[start:end], int64(total), current, size)
}

// UploadFiles 上传文件到指定目录（支持多文件，同名自动重命名）
func UploadFiles(c *gin.Context) {
	root, err := findFileRoot(c.PostForm("root"))
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	abs, rel, err := root.resolve(c.PostForm("path"))
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	if root.isReadOnly(rel) {
		response.Fail(c, "该目录为只读目录")
		return
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		response.Fail(c, "目标目录不存在")
		return
	}
	form, err := c.MultipartForm()
	if err != nil || len(form.File["files"]) == 0 {
		response.Fail(c, "请选择要上传的文件")
		return
	}

	var saved []fileItem
	var failed []string
	for _, fh := range form.File["files"] {
		name, err := validName(filepath.Base(strings.ReplaceAll(fh.Filename, "\\", "/")))
		if err != nil {
			failed = append(failed, fh.Filename+"："+err.Error())
			continue
		}
		if blockedUploadExts[strings.ToLower(filepath.Ext(name))] {
			failed = append(failed, name+"：不允许上传该类型文件")
			continue
		}
		if fh.Size > 1<<30 {
			failed = append(failed, name+"：文件不能超过 1GB")
			continue
		}
		dst := uniquePath(abs, name)
		if err := c.SaveUploadedFile(fh, dst); err != nil {
			failed = append(failed, name+"：保存失败")
			continue
		}
		if info, err := os.Stat(dst); err == nil {
			saved = append(saved, root.toItem(joinRel(rel, filepath.Base(dst)), info))
		}
	}
	msg := fmt.Sprintf("成功上传 %d 个文件", len(saved))
	if len(failed) > 0 {
		msg += fmt.Sprintf("，%d 个失败", len(failed))
	}
	if len(saved) == 0 && len(failed) > 0 {
		response.Fail(c, strings.Join(failed, "；"))
		return
	}
	response.OKMsg(c, msg, gin.H{"saved": saved, "failed": failed})
}

type fileMkdirReq struct {
	Root string `json:"root"`
	Path string `json:"path"`
	Name string `json:"name"`
}

// CreateFolder 新建文件夹
func CreateFolder(c *gin.Context) {
	var req fileMkdirReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	root, err := findFileRoot(req.Root)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	abs, rel, err := root.resolve(req.Path)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	name, err := validName(req.Name)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	if root.isReadOnly(joinRel(rel, name)) || root.isReadOnly(rel) {
		response.Fail(c, "该目录为只读目录")
		return
	}
	target := filepath.Join(abs, name)
	if _, err := os.Lstat(target); err == nil {
		response.Fail(c, "已存在同名文件或文件夹")
		return
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		response.Fail(c, "创建失败: "+err.Error())
		return
	}
	response.OKMsg(c, "创建成功", nil)
}

type fileDeleteReq struct {
	Root  string   `json:"root"`
	Paths []string `json:"paths"`
}

// DeleteFiles 删除文件或文件夹（不允许删除根目录与只读目录）
func DeleteFiles(c *gin.Context) {
	var req fileDeleteReq
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Paths) == 0 {
		response.Fail(c, "请选择要删除的文件")
		return
	}
	root, err := findFileRoot(req.Root)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	deleted := 0
	var failed []string
	for _, p := range req.Paths {
		abs, rel, err := root.resolve(p)
		if err != nil || rel == "" {
			failed = append(failed, p+"：路径无效")
			continue
		}
		if root.isReadOnly(rel) {
			failed = append(failed, rel+"：只读，不能删除")
			continue
		}
		// 删除受保护目录的上级也会连带删除受保护内容，同样拒绝
		if root.containsProtected(rel) {
			failed = append(failed, rel+"：包含只读目录，不能删除")
			continue
		}
		if _, err := os.Lstat(abs); err != nil {
			failed = append(failed, rel+"：不存在")
			continue
		}
		if err := os.RemoveAll(abs); err != nil {
			failed = append(failed, rel+"：删除失败")
			continue
		}
		deleted++
	}
	if deleted == 0 && len(failed) > 0 {
		response.Fail(c, strings.Join(failed, "；"))
		return
	}
	msg := fmt.Sprintf("已删除 %d 项", deleted)
	if len(failed) > 0 {
		msg += "，" + strings.Join(failed, "；")
	}
	response.OKMsg(c, msg, gin.H{"deleted": deleted, "failed": failed})
}

func (r *fileRoot) containsProtected(rel string) bool {
	rel = strings.ToLower(rel)
	for _, p := range r.protected {
		if strings.HasPrefix(p, rel+"/") {
			return true
		}
	}
	return false
}

type fileClearReq struct {
	Root string `json:"root"`
}

// ClearFileRoot 一键清空可清理的目录（如 deb 暂存）
func ClearFileRoot(c *gin.Context) {
	var req fileClearReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	root, err := findFileRoot(req.Root)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	if !root.Clearable {
		response.Fail(c, "该目录不支持一键清理")
		return
	}
	entries, err := os.ReadDir(root.AbsPath)
	if err != nil {
		response.OKMsg(c, "目录为空", gin.H{"deleted": 0, "freed": 0})
		return
	}
	deleted := 0
	var freed int64
	for _, e := range entries {
		p := filepath.Join(root.AbsPath, e.Name())
		size := dirSize(p)
		if err := os.RemoveAll(p); err == nil {
			deleted++
			freed += size
		}
	}
	response.OKMsg(c, fmt.Sprintf("已清理 %d 项", deleted), gin.H{"deleted": deleted, "freed": freed})
}

func dirSize(p string) int64 {
	var total int64
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, e := d.Info(); e == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}
