package handler

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"go-source/internal/database"
	"go-source/internal/model"
	"go-source/internal/response"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// defaultDecryptAPI 加密源解密接口，可用环境变量 SOURCE_DECRYPT_API 覆盖
	defaultDecryptAPI = "https://api.nuosike.com/api.php"
	sourceFetchUA     = "Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X)"
	sourceCacheTTL    = 10 * time.Minute
)

type FetchSourceReq struct {
	URL     string `json:"url" binding:"required"`
	UDID    string `json:"udid"`
	NoCache bool   `json:"nocache"`
}

type sourceCacheItem struct {
	data      map[string]interface{}
	encrypted bool
	expireAt  time.Time
}

var (
	sourceCache   = map[string]sourceCacheItem{}
	sourceCacheMu sync.Mutex
)

// sourceClient 拉取第三方源：不少源证书不规范，与参考实现一致跳过校验（只读取公开 JSON）
var sourceClient = &http.Client{
	Timeout: 15 * time.Second,
	Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
		TLSHandshakeTimeout: 5 * time.Second,
		ForceAttemptHTTP2:   true,
	},
}

// decryptClient 解密接口保持证书校验
var decryptClient = &http.Client{Timeout: 15 * time.Second}

func decryptAPI() string {
	if v := strings.TrimSpace(os.Getenv("SOURCE_DECRYPT_API")); v != "" {
		return v
	}
	return defaultDecryptAPI
}

// FetchSource 请求远程软件源数据，支持 {"appstore": "密文"} 加密源
func FetchSource(c *gin.Context) {
	var req FetchSourceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	rawURL := strings.TrimSpace(req.URL)
	udid := strings.TrimSpace(req.UDID)
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		response.Fail(c, "软件源地址必须以 http(s):// 开头")
		return
	}

	cacheKey := rawURL + "|" + udid
	if !req.NoCache {
		sourceCacheMu.Lock()
		item, ok := sourceCache[cacheKey]
		sourceCacheMu.Unlock()
		if ok && time.Now().Before(item.expireAt) {
			response.OK(c, withSourceMeta(item.data, item.encrypted, "HIT"))
			return
		}
	}

	if udid != "" {
		q := u.Query()
		q.Set("udid", udid)
		u.RawQuery = q.Encode()
	}
	body, err := sourceGet(u.String())
	if err != nil {
		response.Fail(c, "请求失败: "+err.Error())
		return
	}
	body = bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xEF\xBB\xBF")))

	var data map[string]interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		response.Fail(c, "源响应非 JSON: "+truncateRunes(string(body), 200))
		return
	}

	encrypted := false
	if cipher, ok := data["appstore"].(string); ok {
		inner, err := decryptSource(cipher)
		if err != nil {
			response.Fail(c, "解密失败: "+err.Error())
			return
		}
		data = inner
		encrypted = true
	}

	if _, ok := data["apps"]; !ok {
		response.Fail(c, "软件源数据中没有apps字段")
		return
	}
	delete(data, "UDID")
	delete(data, "Time")

	sourceCacheMu.Lock()
	now := time.Now()
	for k, v := range sourceCache {
		if now.After(v.expireAt) {
			delete(sourceCache, k)
		}
	}
	sourceCache[cacheKey] = sourceCacheItem{data: data, encrypted: encrypted, expireAt: now.Add(sourceCacheTTL)}
	sourceCacheMu.Unlock()

	response.OK(c, withSourceMeta(data, encrypted, "MISS"))
}

// withSourceMeta 复制一份数据并附带加密/缓存标记，不污染缓存
func withSourceMeta(data map[string]interface{}, encrypted bool, cache string) map[string]interface{} {
	out := make(map[string]interface{}, len(data)+2)
	for k, v := range data {
		out[k] = v
	}
	out["_encrypted"] = encrypted
	out["_cache"] = cache
	return out
}

func sourceGet(target string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", sourceFetchUA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	resp, err := sourceClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 32<<20))
}

// decryptSource 解密加密源：先尝试本地 base64，失败再调用解密接口（返回 base64 编码的 JSON）
func decryptSource(cipher string) (map[string]interface{}, error) {
	if decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(cipher)); err == nil {
		var inner map[string]interface{}
		if json.Unmarshal(decoded, &inner) == nil {
			return inner, nil
		}
	}

	form := url.Values{"content": {cipher}}
	req, err := http.NewRequest(http.MethodPost, decryptAPI(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", sourceFetchUA)
	resp, err := decryptClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("解密接口请求失败: %v", err)
	}
	defer resp.Body.Close()
	b64, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("读取解密结果失败: %v", err)
	}
	b64 = bytes.TrimSpace(b64)
	decoded, err := base64.StdEncoding.DecodeString(string(b64))
	if err != nil {
		return nil, fmt.Errorf("解密返回非 base64: %s", truncateRunes(string(b64), 120))
	}
	var inner map[string]interface{}
	if err := json.Unmarshal(decoded, &inner); err != nil {
		return nil, fmt.Errorf("解密结果非 JSON")
	}
	return inner, nil
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

type ImportAppsReq struct {
	Apps []map[string]interface{} `json:"apps" binding:"required"`
}

// ImportApps 批量导入应用到数据库
func ImportApps(c *gin.Context) {
	var req ImportAppsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	if len(req.Apps) == 0 {
		response.Fail(c, "没有要导入的应用")
		return
	}

	now := time.Now().Unix()
	var maxWeigh int
	database.DB.Model(&model.Category{}).Select("COALESCE(MAX(weigh),0)").Scan(&maxWeigh)

	count := 0
	for i, app := range req.Apps {
		name := toString(app["name"])
		if name == "" {
			continue
		}
		item := model.Category{
			Name:       name,
			Nickname:   toString(app["version"]),
			Image:      toString(app["iconURL"]),
			Bt1a:       toString(app["downloadURL"]),
			Bt2a:       toString(app["size"]),
			Bt1b:       toString(app["tintColor"]),
			Bt2b:       toString(app["lock"]),
			Keywords:   toString(app["versionDescription"]),
			Flag:       toString(app["isLanZouCloud"]),
			Type:       "default",
			Status:     "normal",
			Createtime: now,
			Updatetime: now,
			Weigh:      maxWeigh + len(req.Apps) - i,
		}
		database.DB.Create(&item)
		count++
	}

	response.OKMsg(c, fmt.Sprintf("成功导入 %d 个应用", count), nil)
}

func toString(v interface{}) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case float64:
		return fmt.Sprintf("%g", val)
	default:
		return fmt.Sprintf("%v", val)
	}
}
