package handler

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"go-source/internal/service"
)

// jbIndexTpl 越狱源根目录的浏览器展示页
var jbIndexTpl = template.Must(template.New("jb").Parse(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Name}}</title>
<style>
body{margin:0;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC",sans-serif;background:#f2f2f7;color:#1c1c1e}
.card{max-width:520px;margin:40px auto;background:#fff;border-radius:16px;padding:28px;box-shadow:0 2px 12px rgba(0,0,0,.06);text-align:center}
img.icon{width:80px;height:80px;border-radius:18px;object-fit:cover}
h1{font-size:22px;margin:14px 0 6px}
p.desc{color:#6e6e73;font-size:14px;margin:0 0 18px;white-space:pre-wrap}
.url{background:#f2f2f7;border-radius:10px;padding:10px;font-size:13px;word-break:break-all;margin-bottom:18px;user-select:all}
a.btn{display:block;margin:10px 0;padding:12px;border-radius:12px;color:#fff;text-decoration:none;font-weight:600;background:{{.Tint}}}
</style>
</head>
<body>
<div class="card">
{{if .Icon}}<img class="icon" src="{{.Icon}}" alt="">{{end}}
<h1>{{.Name}}</h1>
{{if .Description}}<p class="desc">{{.Description}}</p>{{end}}
<div class="url">{{.URL}}</div>
<a class="btn" href="{{.Sileo}}">添加到 Sileo</a>
<a class="btn" href="{{.Zebra}}">添加到 Zebra</a>
<a class="btn" href="{{.Cydia}}">添加到 Cydia</a>
</div>
</body>
</html>`))

// ServeJbRepo 越狱源公开目录：文件直接下载，源根目录在浏览器里显示添加页，其它目录不列出
func ServeJbRepo(c *gin.Context) {
	clean := path.Clean("/" + c.Param("filepath"))
	if clean == "/" {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "not found"})
		return
	}
	for _, seg := range strings.Split(strings.TrimPrefix(clean, "/"), "/") {
		if strings.HasPrefix(seg, ".") {
			c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "not found"})
			return
		}
	}

	f, err := http.Dir(service.JbRepoRoot).Open(clean)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "not found"})
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "not found"})
		return
	}

	if !stat.IsDir() {
		http.ServeContent(c.Writer, c.Request, stat.Name(), stat.ModTime(), f)
		return
	}

	slug := strings.TrimPrefix(clean, "/")
	if strings.Contains(slug, "/") {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "msg": "not found"})
		return
	}
	renderJbIndex(c, slug)
}

func renderJbIndex(c *gin.Context, slug string) {
	meta := map[string]string{}
	if data, err := os.ReadFile(filepath.Join(service.RepoDir(service.JbRepoRoot, slug), "repo.json")); err == nil {
		var raw map[string]interface{}
		if json.Unmarshal(data, &raw) == nil {
			for k, v := range raw {
				if s, ok := v.(string); ok {
					meta[k] = s
				}
			}
		}
	}
	sourceURL := requestBaseURL(c) + "/jb/" + slug + "/"
	name := meta["name"]
	if name == "" {
		name = slug
	}
	icon := meta["icon"]
	if icon == "" {
		if _, err := os.Stat(filepath.Join(service.RepoDir(service.JbRepoRoot, slug), "CydiaIcon.png")); err == nil {
			icon = "/jb/" + slug + "/CydiaIcon.png"
		}
	}
	tint := service.NormalizeTintColor(meta["tintColor"])
	if tint == "" {
		tint = "#2cb5e8"
	}

	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(http.StatusOK)
	_ = jbIndexTpl.Execute(c.Writer, gin.H{
		"Name":        name,
		"Description": meta["description"],
		"Icon":        icon,
		"URL":         sourceURL,
		"Tint":        template.CSS(tint),
		"Sileo":       template.URL("sileo://source/" + sourceURL),
		"Zebra":       template.URL("zbra://sources/add/" + sourceURL),
		"Cydia":       template.URL("cydia://url/https://cydia.saurik.com/api/share#?source=" + url.QueryEscape(sourceURL)),
	})
}
