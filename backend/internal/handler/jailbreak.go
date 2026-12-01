package handler

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go-source/internal/database"
	"go-source/internal/model"
	"go-source/internal/response"
	"go-source/internal/service"
)

// ==================== 工具 ====================

var slugRegexp = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// requestBaseURL 当前请求的站点根地址（兼容反向代理）
func requestBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if proto := c.GetHeader("X-Forwarded-Proto"); proto != "" {
		scheme = strings.TrimSpace(strings.Split(proto, ",")[0])
	}
	host := c.Request.Host
	if fwd := c.GetHeader("X-Forwarded-Host"); fwd != "" {
		host = strings.TrimSpace(strings.Split(fwd, ",")[0])
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return scheme + "://" + host
}

// normalizeSlug 规范化源路径
func normalizeSlug(name, slug string) string {
	s := strings.ToLower(strings.TrimSpace(slug))
	if s == "" {
		s = strings.ToLower(strings.TrimSpace(name))
		var b strings.Builder
		for _, r := range s {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
				b.WriteRune(r)
			case r == ' ' || r == '_' || r == '-' || r == '.':
				b.WriteByte('-')
			}
		}
		s = strings.Trim(b.String(), "-")
	}
	if s == "" {
		s = "repo"
	}
	if !slugRegexp.MatchString(s) {
		return ""
	}
	return s
}

// rebuildRepo 重建单个源的索引
func rebuildRepo(repo *model.JbRepo, baseURL string) (*service.BuildResult, error) {
	var pkgs []model.JbPackage
	database.DB.Where("repo_id = ?", repo.ID).Order("id ASC").Find(&pkgs)

	res, err := service.BuildRepo(repo, pkgs, service.JbRepoRoot, baseURL)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	database.DB.Model(&model.JbRepo{}).Where("id = ?", repo.ID).Updates(map[string]interface{}{
		"pkg_count":  res.PackageCount,
		"build_time": now,
		"updatetime": now,
	})
	repo.PkgCount = res.PackageCount
	repo.BuildTime = now
	repo.Updatetime = now
	return res, nil
}

// rebuildAndReport 重建失败不影响主流程，只把错误带回
func rebuildAndReport(repo *model.JbRepo, baseURL string) (*service.BuildResult, string) {
	res, err := rebuildRepo(repo, baseURL)
	if err != nil {
		return nil, err.Error()
	}
	return res, ""
}

// ==================== 源管理 ====================

func GetJbRepoList(c *gin.Context) {
	current, _ := strconv.Atoi(c.DefaultQuery("current", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	name := strings.TrimSpace(c.Query("name"))

	db := database.DB.Model(&model.JbRepo{})
	if name != "" {
		db = db.Where("name LIKE ? OR slug LIKE ?", "%"+name+"%", "%"+name+"%")
	}

	var total int64
	db.Count(&total)

	var list []model.JbRepo
	db.Order("weigh DESC, id ASC").Offset((current - 1) * size).Limit(size).Find(&list)

	if list == nil {
		list = []model.JbRepo{}
	}
	base := requestBaseURL(c)
	type item struct {
		model.JbRepo
		URL string `json:"url"`
	}
	items := make([]item, 0, len(list))
	for _, r := range list {
		items = append(items, item{JbRepo: r, URL: base + "/jb/" + r.Slug + "/"})
	}
	response.Page(c, items, total, current, size)
}

type JbRepoReq struct {
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	Description   string `json:"description"`
	Maintainer    string `json:"maintainer"`
	Author        string `json:"author"`
	Icon          string `json:"icon"`
	Banner        string `json:"banner"`
	TintColor     string `json:"tint_color"`
	Homepage      string `json:"homepage"`
	Suite         string `json:"suite"`
	Codename      string `json:"codename"`
	Architectures string `json:"architectures"`
	Components    string `json:"components"`
	Version       string `json:"version"`
	Enabled       *int   `json:"enabled"`
	Weigh         *int   `json:"weigh"`
}

func CreateJbRepo(c *gin.Context) {
	var req JbRepoReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Fail(c, "请填写源名称")
		return
	}
	slug := normalizeSlug(req.Name, req.Slug)
	if slug == "" {
		response.Fail(c, "路径只能包含小写字母、数字和中划线")
		return
	}
	var exist model.JbRepo
	if err := database.DB.Where("slug = ?", slug).First(&exist).Error; err == nil {
		response.Fail(c, "该路径已被占用，请换一个")
		return
	}

	now := time.Now().Unix()
	repo := model.JbRepo{
		Name:          req.Name,
		Slug:          slug,
		Description:   strings.TrimSpace(req.Description),
		Maintainer:    strings.TrimSpace(req.Maintainer),
		Author:        strings.TrimSpace(req.Author),
		Icon:          strings.TrimSpace(req.Icon),
		Banner:        strings.TrimSpace(req.Banner),
		TintColor:     service.NormalizeTintColor(req.TintColor),
		Homepage:      strings.TrimSpace(req.Homepage),
		Suite:         strings.TrimSpace(req.Suite),
		Codename:      strings.TrimSpace(req.Codename),
		Architectures: service.NormalizeArchitectures(req.Architectures),
		Components:    strings.TrimSpace(req.Components),
		Version:       strings.TrimSpace(req.Version),
		Enabled:       1,
		Createtime:    now,
		Updatetime:    now,
	}
	if req.Enabled != nil {
		repo.Enabled = *req.Enabled
	}
	if req.Weigh != nil {
		repo.Weigh = *req.Weigh
	}
	if repo.Suite == "" {
		repo.Suite = "stable"
	}
	if repo.Codename == "" {
		repo.Codename = "ios"
	}
	if repo.Architectures == "" {
		repo.Architectures = "iphoneos-arm iphoneos-arm64"
	}
	if repo.Components == "" {
		repo.Components = "main"
	}
	if repo.Version == "" {
		repo.Version = "1.0"
	}
	if err := database.DB.Create(&repo).Error; err != nil {
		response.Fail(c, "创建失败: "+err.Error())
		return
	}
	_, warn := rebuildAndReport(&repo, requestBaseURL(c))
	response.OKMsg(c, "创建成功 "+warn, gin.H{"repo": repo, "url": requestBaseURL(c) + "/jb/" + repo.Slug + "/"})
}

func UpdateJbRepo(c *gin.Context) {
	id := c.Param("id")
	var repo model.JbRepo
	if err := database.DB.First(&repo, id).Error; err != nil {
		response.Fail(c, "源不存在")
		return
	}
	var req JbRepoReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}

	if name := strings.TrimSpace(req.Name); name != "" {
		repo.Name = name
	}
	newSlug := repo.Slug
	if strings.TrimSpace(req.Slug) != "" || req.Name != "" {
		newSlug = normalizeSlug(repo.Name, req.Slug)
		if newSlug == "" {
			response.Fail(c, "路径只能包含小写字母、数字和中划线")
			return
		}
	}
	if newSlug != repo.Slug {
		var exist model.JbRepo
		if err := database.DB.Where("slug = ? AND id <> ?", newSlug, repo.ID).First(&exist).Error; err == nil {
			response.Fail(c, "该路径已被占用")
			return
		}
		// 目录迁移
		oldDir := service.RepoDir(service.JbRepoRoot, repo.Slug)
		newDir := service.RepoDir(service.JbRepoRoot, newSlug)
		if _, err := os.Stat(oldDir); err == nil {
			_ = os.MkdirAll(filepath.Dir(newDir), 0o755)
			_ = os.RemoveAll(newDir)
			_ = os.Rename(oldDir, newDir)
		}
		repo.Slug = newSlug
	}

	repo.Description = strings.TrimSpace(req.Description)
	repo.Maintainer = strings.TrimSpace(req.Maintainer)
	repo.Author = strings.TrimSpace(req.Author)
	repo.Icon = strings.TrimSpace(req.Icon)
	repo.Banner = strings.TrimSpace(req.Banner)
	repo.TintColor = service.NormalizeTintColor(req.TintColor)
	repo.Homepage = strings.TrimSpace(req.Homepage)
	if v := strings.TrimSpace(req.Suite); v != "" {
		repo.Suite = v
	}
	if v := strings.TrimSpace(req.Codename); v != "" {
		repo.Codename = v
	}
	if v := service.NormalizeArchitectures(req.Architectures); v != "" {
		repo.Architectures = v
	}
	if v := strings.TrimSpace(req.Components); v != "" {
		repo.Components = v
	}
	if v := strings.TrimSpace(req.Version); v != "" {
		repo.Version = v
	}
	if req.Enabled != nil {
		repo.Enabled = *req.Enabled
	}
	if req.Weigh != nil {
		repo.Weigh = *req.Weigh
	}
	repo.Updatetime = time.Now().Unix()
	if err := database.DB.Save(&repo).Error; err != nil {
		response.Fail(c, "保存失败: "+err.Error())
		return
	}
	_, warn := rebuildAndReport(&repo, requestBaseURL(c))
	response.OKMsg(c, "保存成功 "+warn, gin.H{"repo": repo, "url": requestBaseURL(c) + "/jb/" + repo.Slug + "/"})
}

func DeleteJbRepo(c *gin.Context) {
	id := c.Param("id")
	var repo model.JbRepo
	if err := database.DB.First(&repo, id).Error; err != nil {
		response.Fail(c, "源不存在")
		return
	}
	database.DB.Unscoped().Where("repo_id = ?", repo.ID).Delete(&model.JbPackage{})
	database.DB.Unscoped().Delete(&model.JbRepo{}, repo.ID)
	_ = os.RemoveAll(service.RepoDir(service.JbRepoRoot, repo.Slug))
	response.OKMsg(c, "删除成功", nil)
}

// BuildJbRepo 手动重建单个源的索引
func BuildJbRepo(c *gin.Context) {
	id := c.Param("id")
	var repo model.JbRepo
	if err := database.DB.First(&repo, id).Error; err != nil {
		response.Fail(c, "源不存在")
		return
	}
	res, warn := rebuildAndReport(&repo, requestBaseURL(c))
	if warn != "" {
		response.Fail(c, "构建失败: "+warn)
		return
	}
	response.OKMsg(c, "构建完成", res)
}

// BuildAllJbRepos 重建全部源
func BuildAllJbRepos(c *gin.Context) {
	var repos []model.JbRepo
	database.DB.Order("id ASC").Find(&repos)
	base := requestBaseURL(c)
	results := make([]map[string]interface{}, 0, len(repos))
	for i := range repos {
		res, warn := rebuildAndReport(&repos[i], base)
		item := map[string]interface{}{"id": repos[i].ID, "name": repos[i].Name, "slug": repos[i].Slug}
		if warn != "" {
			item["error"] = warn
		}
		if res != nil {
			item["package_count"] = res.PackageCount
			item["warnings"] = res.Warnings
		}
		results = append(results, item)
	}
	response.OKMsg(c, "全部源已重建", gin.H{"repos": results})
}

// GetJbSummary 源地址汇总（后台展示可添加的源地址）
func GetJbSummary(c *gin.Context) {
	var repos []model.JbRepo
	database.DB.Order("weigh DESC, id ASC").Find(&repos)
	base := requestBaseURL(c)
	items := make([]gin.H, 0, len(repos))
	for _, r := range repos {
		items = append(items, gin.H{
			"id":          r.ID,
			"name":        r.Name,
			"slug":        r.Slug,
			"url":         base + "/jb/" + r.Slug + "/",
			"enabled":     r.Enabled,
			"pkg_count":   r.PkgCount,
			"build_time":  r.BuildTime,
			"description": r.Description,
			"icon":        r.Icon,
		})
	}
	response.OK(c, gin.H{"base_url": base, "repos": items})
}

// ==================== 包管理 ====================

func GetJbPackageList(c *gin.Context) {
	current, _ := strconv.Atoi(c.DefaultQuery("current", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	status := strings.TrimSpace(c.Query("status"))
	repoID := strings.TrimSpace(c.Query("repo_id"))

	db := database.DB.Model(&model.JbPackage{})
	if keyword != "" {
		like := "%" + keyword + "%"
		db = db.Where("package LIKE ? OR name LIKE ? OR version LIKE ?", like, like, like)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	if repoID != "" {
		db = db.Where("repo_id = ?", repoID)
	}

	var total int64
	db.Count(&total)

	var list []model.JbPackage
	db.Order("weigh DESC, id DESC").Offset((current - 1) * size).Limit(size).Find(&list)
	if list == nil {
		list = []model.JbPackage{}
	}

	// 附带源名称，方便前端展示
	repoName := map[uint]string{}
	var repos []model.JbRepo
	database.DB.Find(&repos)
	for _, r := range repos {
		repoName[r.ID] = r.Name
	}
	type item struct {
		model.JbPackage
		RepoName string `json:"repo_name"`
	}
	items := make([]item, 0, len(list))
	for _, p := range list {
		items = append(items, item{JbPackage: p, RepoName: repoName[p.RepoID]})
	}
	response.Page(c, items, total, current, size)
}

func GetJbPackage(c *gin.Context) {
	id := c.Param("id")
	var pkg model.JbPackage
	if err := database.DB.First(&pkg, id).Error; err != nil {
		response.Fail(c, "包不存在")
		return
	}
	response.OK(c, pkg)
}

type JbPackageReq struct {
	RepoID         uint   `json:"repo_id"`
	Package        string `json:"package"`
	Name           string `json:"name"`
	Version        string `json:"version"`
	Architecture   string `json:"architecture"`
	Section        string `json:"section"`
	Maintainer     string `json:"maintainer"`
	Author         string `json:"author"`
	Depends        string `json:"depends"`
	Conflicts      string `json:"conflicts"`
	Provides       string `json:"provides"`
	Replaces       string `json:"replaces"`
	Description    string `json:"description"`
	Depiction      string `json:"depiction"`
	SileoDepiction string `json:"sileo_depiction"`
	Tag            string `json:"tag"`
	Icon           string `json:"icon"`
	Banner         string `json:"banner"`
	Homepage       string `json:"homepage"`
	Filename       string `json:"filename"`
	Size           int64  `json:"size"`
	InstalledSize  int64  `json:"installed_size"`
	MD5            string `json:"md5"`
	SHA1           string `json:"sha1"`
	SHA256         string `json:"sha256"`
	Status         string `json:"status"`
	Featured       *int   `json:"featured"`
	Weigh          *int   `json:"weigh"`
	UploadToken    string `json:"upload_token"` // 上传 deb 后返回的暂存凭证，保存时才正式落盘
}

func applyJbPackageReq(p *model.JbPackage, req *JbPackageReq) {
	p.RepoID = req.RepoID
	p.Package = strings.TrimSpace(req.Package)
	p.Name = strings.TrimSpace(req.Name)
	p.Version = strings.TrimSpace(req.Version)
	p.Architecture = strings.TrimSpace(req.Architecture)
	p.Section = strings.TrimSpace(req.Section)
	p.Maintainer = strings.TrimSpace(req.Maintainer)
	p.Author = strings.TrimSpace(req.Author)
	p.Depends = strings.TrimSpace(req.Depends)
	p.Conflicts = strings.TrimSpace(req.Conflicts)
	p.Provides = strings.TrimSpace(req.Provides)
	p.Replaces = strings.TrimSpace(req.Replaces)
	p.Description = strings.TrimSpace(req.Description)
	p.Depiction = strings.TrimSpace(req.Depiction)
	p.SileoDepiction = strings.TrimSpace(req.SileoDepiction)
	p.Tag = strings.TrimSpace(req.Tag)
	p.Icon = strings.TrimSpace(req.Icon)
	p.Banner = strings.TrimSpace(req.Banner)
	p.Homepage = strings.TrimSpace(req.Homepage)
	if req.Filename != "" {
		p.Filename = req.Filename
	}
	if req.Size > 0 {
		p.Size = req.Size
	}
	p.InstalledSize = req.InstalledSize
	if req.MD5 != "" {
		p.MD5 = req.MD5
	}
	if req.SHA1 != "" {
		p.SHA1 = req.SHA1
	}
	if req.SHA256 != "" {
		p.SHA256 = req.SHA256
	}
	if req.Status != "" {
		p.Status = req.Status
	} else if p.Status == "" {
		p.Status = "active"
	}
	if req.Featured != nil {
		p.Featured = *req.Featured
	}
	if req.Weigh != nil {
		p.Weigh = *req.Weigh
	}
}

func CreateJbPackage(c *gin.Context) {
	var req JbPackageReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	if req.RepoID == 0 {
		response.Fail(c, "请选择所属源")
		return
	}
	if strings.TrimSpace(req.Package) == "" || strings.TrimSpace(req.Version) == "" {
		response.Fail(c, "包标识和版本号不能为空")
		return
	}
	var repo model.JbRepo
	if err := database.DB.First(&repo, req.RepoID).Error; err != nil {
		response.Fail(c, "所属源不存在")
		return
	}

	now := time.Now().Unix()
	var pkg model.JbPackage
	applyJbPackageReq(&pkg, &req)
	if dupID := findDuplicatePackage(pkg.RepoID, pkg.Package, pkg.Version, pkg.Architecture, 0); dupID > 0 {
		response.Fail(c, fmt.Sprintf("该源中已存在 %s %s（%s），请编辑原记录", pkg.Package, pkg.Version, pkg.Architecture))
		return
	}
	if req.UploadToken != "" {
		if err := commitPendingDeb(req.UploadToken, &repo, &pkg); err != nil {
			response.Fail(c, err.Error())
			return
		}
	}
	pkg.Createtime = now
	pkg.Updatetime = now
	if err := database.DB.Create(&pkg).Error; err != nil {
		response.Fail(c, "添加失败: "+err.Error())
		return
	}
	_, warn := rebuildAndReport(&repo, requestBaseURL(c))
	response.OKMsg(c, "添加成功 "+warn, pkg)
}

func UpdateJbPackage(c *gin.Context) {
	id := c.Param("id")
	var pkg model.JbPackage
	if err := database.DB.First(&pkg, id).Error; err != nil {
		response.Fail(c, "包不存在")
		return
	}
	var req JbPackageReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	if req.RepoID == 0 {
		req.RepoID = pkg.RepoID
	}
	oldPkg := pkg
	oldRepoID := pkg.RepoID
	applyJbPackageReq(&pkg, &req)
	if dupID := findDuplicatePackage(pkg.RepoID, pkg.Package, pkg.Version, pkg.Architecture, pkg.ID); dupID > 0 {
		response.Fail(c, fmt.Sprintf("该源中已存在 %s %s（%s）", pkg.Package, pkg.Version, pkg.Architecture))
		return
	}
	if req.UploadToken != "" {
		var repo model.JbRepo
		if err := database.DB.First(&repo, pkg.RepoID).Error; err != nil {
			response.Fail(c, "所属源不存在")
			return
		}
		if err := commitPendingDeb(req.UploadToken, &repo, &pkg); err != nil {
			response.Fail(c, err.Error())
			return
		}
	}
	pkg.Updatetime = time.Now().Unix()
	if err := database.DB.Save(&pkg).Error; err != nil {
		response.Fail(c, "保存失败: "+err.Error())
		return
	}
	// 替换了 deb 且位置变化时，清理不再被引用的旧文件
	if req.UploadToken != "" && (oldPkg.RepoID != pkg.RepoID || normalizeDebPath(oldPkg.Filename) != normalizeDebPath(pkg.Filename)) {
		deleteJbPackageFile(&oldPkg)
	}
	base := requestBaseURL(c)
	warn := ""
	// 换源时旧源也要重建
	if oldRepoID != pkg.RepoID {
		var oldRepo model.JbRepo
		if err := database.DB.First(&oldRepo, oldRepoID).Error; err == nil {
			_, warn = rebuildAndReport(&oldRepo, base)
		}
	}
	var repo model.JbRepo
	if err := database.DB.First(&repo, pkg.RepoID).Error; err == nil {
		if _, w := rebuildAndReport(&repo, base); w != "" {
			warn = w
		}
	}
	response.OKMsg(c, "保存成功 "+warn, pkg)
}

func DeleteJbPackage(c *gin.Context) {
	id := c.Param("id")
	var pkg model.JbPackage
	if err := database.DB.First(&pkg, id).Error; err != nil {
		response.Fail(c, "包不存在")
		return
	}
	deleteJbPackageFile(&pkg)
	database.DB.Unscoped().Delete(&model.JbPackage{}, pkg.ID)
	warn := ""
	var repo model.JbRepo
	if err := database.DB.First(&repo, pkg.RepoID).Error; err == nil {
		_, warn = rebuildAndReport(&repo, requestBaseURL(c))
	}
	response.OKMsg(c, "删除成功 "+warn, nil)
}

type BatchDeleteJbPackageReq struct {
	Ids []uint `json:"ids" binding:"required,min=1"`
}

func BatchDeleteJbPackage(c *gin.Context) {
	var req BatchDeleteJbPackageReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	var pkgs []model.JbPackage
	database.DB.Where("id IN ?", req.Ids).Find(&pkgs)
	repoIDs := map[uint]bool{}
	for _, p := range pkgs {
		deleteJbPackageFile(&p)
		repoIDs[p.RepoID] = true
	}
	database.DB.Unscoped().Where("id IN ?", req.Ids).Delete(&model.JbPackage{})

	base := requestBaseURL(c)
	var warns []string
	for rid := range repoIDs {
		var repo model.JbRepo
		if err := database.DB.First(&repo, rid).Error; err == nil {
			if _, warn := rebuildAndReport(&repo, base); warn != "" {
				warns = append(warns, warn)
			}
		}
	}
	response.OKMsg(c, "删除成功", gin.H{"deleted": len(pkgs), "warnings": warns})
}

// deleteJbPackageFile 删除包对应的 deb 文件（同源同文件被其它版本引用时保留）
func deleteJbPackageFile(pkg *model.JbPackage) {
	filename := strings.TrimSpace(pkg.Filename)
	if filename == "" {
		return
	}
	filename = strings.TrimPrefix(strings.TrimPrefix(filename, "./"), "/")
	if !strings.HasPrefix(filename, "debs/") {
		return
	}
	var repo model.JbRepo
	if err := database.DB.First(&repo, pkg.RepoID).Error; err != nil {
		return
	}
	var refs int64
	database.DB.Model(&model.JbPackage{}).
		Where("repo_id = ? AND filename = ? AND id <> ?", pkg.RepoID, pkg.Filename, pkg.ID).
		Count(&refs)
	if refs > 0 {
		return
	}
	path := filepath.Join(service.RepoDir(service.JbRepoRoot, repo.Slug), filepath.FromSlash(filename))
	_ = os.Remove(path)
}

// ==================== deb 上传 ====================

// UploadDeb 上传 .deb，解析 control 与校验和，保存到所属源的 debs 目录
// 只落盘不入库，前端确认表单后调用 POST /api/jb/packages 入库
func UploadDeb(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		response.Fail(c, "请选择要上传的 deb 文件")
		return
	}
	if !strings.EqualFold(filepath.Ext(file.Filename), ".deb") {
		response.Fail(c, "仅支持 .deb 格式文件")
		return
	}
	if file.Size > 500*1024*1024 {
		response.Fail(c, "deb 文件不能超过 500MB")
		return
	}

	repoIDStr := strings.TrimSpace(c.PostForm("repo_id"))
	if repoIDStr == "" {
		repoIDStr = c.Query("repo_id")
	}
	repoID, _ := strconv.Atoi(repoIDStr)
	if repoID <= 0 {
		response.Fail(c, "请先选择所属源")
		return
	}
	var repo model.JbRepo
	if err := database.DB.First(&repo, repoID).Error; err != nil {
		response.Fail(c, "所属源不存在")
		return
	}

	// 先放暂存区，保存包时才移入源目录：取消不会留下孤儿文件，也不会覆盖线上同名 deb
	cleanupPendingDebs()
	pendingDir := jbPendingDir()
	if err := os.MkdirAll(pendingDir, 0o755); err != nil {
		response.Fail(c, "临时目录不可用")
		return
	}
	token, err := newUploadToken()
	if err != nil {
		response.Fail(c, "生成上传凭证失败")
		return
	}
	pendingPath := filepath.Join(pendingDir, token+".deb")
	if err := c.SaveUploadedFile(file, pendingPath); err != nil {
		response.Fail(c, "保存文件失败")
		return
	}

	meta, err := service.ParseDeb(pendingPath)
	if err != nil {
		_ = os.Remove(pendingPath)
		response.Fail(c, "deb 解析失败: "+err.Error())
		return
	}

	name := service.SafeDebName(meta.Package, meta.Version, meta.Architecture)
	displayName := meta.Package
	if strings.TrimSpace(meta.Name) != "" {
		displayName = meta.Name
	}
	// 同源已有同包同版本同架构时返回其 ID，前端改为编辑该记录（替换 deb 并更新校验和）
	existsID := findDuplicatePackage(repo.ID, meta.Package, meta.Version, meta.Architecture, 0)

	response.OKMsg(c, "解析成功", gin.H{
		"upload_token":    token,
		"exists_id":       existsID,
		"repo_id":         repo.ID,
		"repo_slug":       repo.Slug,
		"filename":        "./debs/" + name,
		"size":            meta.FileSize,
		"md5":             meta.MD5,
		"sha1":            meta.SHA1,
		"sha256":          meta.SHA256,
		"package":         meta.Package,
		"name":            displayName,
		"version":         meta.Version,
		"architecture":    meta.Architecture,
		"section":         meta.Section,
		"maintainer":      meta.Maintainer,
		"author":          meta.Author,
		"depends":         meta.Depends,
		"conflicts":       meta.Conflicts,
		"provides":        meta.Provides,
		"replaces":        meta.Replaces,
		"description":     meta.Description,
		"depiction":       meta.Depiction,
		"sileo_depiction": meta.SileoDepiction,
		"tag":             meta.Tag,
		"icon":            meta.Icon,
		"homepage":        meta.Homepage,
		"installed_size":  meta.InstalledSize,
		"control":         meta.Control,
	})
}

// ==================== deb 暂存 ====================

var uploadTokenRegexp = regexp.MustCompile(`^[a-f0-9]{32}$`)

// pendingTTL 暂存 deb 的保留时长，超时未保存的自动清理
const pendingTTL = 24 * time.Hour

func jbPendingDir() string {
	return filepath.Join(os.TempDir(), "jb-deb-pending")
}

func newUploadToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// cleanupPendingDebs 删除过期的暂存 deb
func cleanupPendingDebs() {
	entries, err := os.ReadDir(jbPendingDir())
	if err != nil {
		return
	}
	deadline := time.Now().Add(-pendingTTL)
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || e.IsDir() {
			continue
		}
		if info.ModTime().Before(deadline) {
			_ = os.Remove(filepath.Join(jbPendingDir(), e.Name()))
		}
	}
}

// normalizeDebPath 统一 filename 写法，便于比较
func normalizeDebPath(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
	return strings.TrimPrefix(strings.TrimPrefix(name, "./"), "/")
}

// findDuplicatePackage 查找同源同包同版本同架构的记录，返回其 ID（无则 0）
func findDuplicatePackage(repoID uint, pkgName, version, arch string, excludeID uint) uint {
	if repoID == 0 || strings.TrimSpace(pkgName) == "" || strings.TrimSpace(version) == "" {
		return 0
	}
	db := database.DB.Model(&model.JbPackage{}).
		Where("repo_id = ? AND package = ? AND version = ? AND architecture = ?",
			repoID, strings.TrimSpace(pkgName), strings.TrimSpace(version), strings.TrimSpace(arch))
	if excludeID > 0 {
		db = db.Where("id <> ?", excludeID)
	}
	var exist model.JbPackage
	if err := db.Select("id").First(&exist).Error; err != nil {
		return 0
	}
	return exist.ID
}

// commitPendingDeb 把暂存 deb 移入源的 debs 目录，并用实际文件重算大小与校验和
func commitPendingDeb(token string, repo *model.JbRepo, pkg *model.JbPackage) error {
	if !uploadTokenRegexp.MatchString(token) {
		return fmt.Errorf("上传凭证无效，请重新上传 deb")
	}
	src := filepath.Join(jbPendingDir(), token+".deb")
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("暂存的 deb 已过期，请重新上传")
	}
	name := filepath.Base(normalizeDebPath(pkg.Filename))
	if name == "" || name == "." || !strings.EqualFold(filepath.Ext(name), ".deb") {
		name = service.SafeDebName(pkg.Package, pkg.Version, pkg.Architecture)
	}
	filename := "./debs/" + name

	// 目标文件被其它记录引用时拒绝覆盖，避免对方校验和失效
	var refs int64
	database.DB.Model(&model.JbPackage{}).
		Where("repo_id = ? AND filename = ? AND id <> ?", repo.ID, filename, pkg.ID).
		Count(&refs)
	if refs > 0 {
		return fmt.Errorf("文件 %s 已被其它包使用，请修改版本号或先删除原记录", name)
	}

	debsDir := service.DebsDir(service.JbRepoRoot, repo.Slug)
	if err := os.MkdirAll(debsDir, 0o755); err != nil {
		return fmt.Errorf("源目录不可用")
	}
	dst := filepath.Join(debsDir, name)
	if err := moveFile(src, dst); err != nil {
		return fmt.Errorf("保存 deb 失败: %v", err)
	}
	size, m5, s1, s256, err := service.HashDebFile(dst)
	if err != nil {
		return fmt.Errorf("计算校验和失败: %v", err)
	}
	pkg.Filename = filename
	pkg.Size, pkg.MD5, pkg.SHA1, pkg.SHA256 = size, m5, s1, s256
	return nil
}

// moveFile 重命名，跨盘时退化为复制
func moveFile(src, dst string) error {
	_ = os.Remove(dst)
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		in.Close()
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		in.Close()
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	in.Close()
	if err := out.Close(); err != nil {
		return err
	}
	return os.Remove(src)
}
