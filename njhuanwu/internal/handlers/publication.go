package handlers

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"njhuanwu-web/internal/auth"
	"njhuanwu-web/internal/db"
)

// Local cover files can be checked without making a network request when rendering a page.
func (s *Server) publicCover(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil {
		return false
	}
	if u.Host != "" && (!strings.EqualFold(u.Host, "www."+s.Cfg.SiteKey+".com") || (u.Scheme != "https" && u.Scheme != "http")) {
		return false
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".gif", ".png", ".jpeg", ".jpg", ".webp", ".svg", ".ico":
	default:
		return false
	}
	for _, location := range []struct{ prefix, dir string }{{"/uploads/", s.Cfg.UploadsDir}, {"/static/", s.Cfg.StaticDir}} {
		if strings.HasPrefix(path.Clean(u.Path), location.prefix) {
			f, err := os.Stat(filepath.Join(location.dir, strings.TrimPrefix(path.Clean(u.Path), location.prefix)))
			return err == nil && f.Mode().IsRegular()
		}
	}
	return false
}

func (s *Server) publicationURL(id int64) string {
	return fmt.Sprintf("%s/publication?id=%d", s.Cfg.AdminPath, id)
}

func (s *Server) afterPublication(w http.ResponseWriter, r *http.Request, id int64) {
	art, err := s.Store.GetArticleByID(id)
	if err != nil {
		http.Error(w, "无法读取保存结果", 500)
		return
	}
	if art.Status == 1 {
		if err = s.submitBaidu(art.ID); err != nil {
			http.Error(w, "文章已保存，推送记录写入失败，请到内容管理重新核验。", 500)
			return
		}
	}
	http.Redirect(w, r, s.publicationURL(id), http.StatusSeeOther)
}

func (s *Server) baiduEndpoint() (string, error) {
	var endpoint string
	err := s.Store.DB.QueryRow("SELECT endpoint FROM baidu_config WHERE id=1").Scan(&endpoint)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return endpoint, err
}

func (s *Server) saveBaiduConfig(w http.ResponseWriter, r *http.Request) {
	endpoint := strings.TrimSpace(r.FormValue("endpoint"))
	if r.FormValue("disable") == "1" {
		endpoint = ""
	} else {
		u, err := url.Parse(endpoint)
		if err != nil || u.Host != "data.zz.baidu.com" || u.User != nil || u.Path != "/urls" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
			http.Error(w, "请粘贴百度普通收录提供的本站 API 提交地址。", 400)
			return
		}
		if u.Scheme == "http" && r.FormValue("allow_http") != "1" {
			http.Error(w, "此地址以 HTTP 明文发送令牌。可使用百度平台手动提交，或明确选择使用该 HTTP 接口。", 400)
			return
		}
		q := u.Query()
		site := q.Get("site")
		host := "www." + s.Cfg.SiteKey + ".com"
		if (site != host && strings.TrimSuffix(site, "/") != "https://"+host && strings.TrimSuffix(site, "/") != "http://"+host) || strings.TrimSpace(q.Get("token")) == "" || len(q) != 2 || len(q["token"]) != 1 || len(q["site"]) != 1 {
			http.Error(w, "请检查域名和 token，并使用普通收录的本站地址。", 400)
			return
		}
		endpoint = u.String()
	}
	_, err := s.Store.DB.Exec("INSERT INTO baidu_config(id,endpoint) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET endpoint=excluded.endpoint", endpoint)
	if err != nil {
		http.Error(w, "配置保存失败", 500)
		return
	}
	http.Redirect(w, r, s.Cfg.AdminPath+"/settings?msg=saved#baidu", http.StatusSeeOther)
}

func articleVersion(a *db.Article) string {
	// Exclude counters: visits do not change the version submitted to Baidu.
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%q", []string{a.Title, a.Content, a.Summary, a.SEOTitle, a.SEODescription, a.SEOKeywords, a.CoverImage, a.CategorySlug, a.Author, a.GalleryJSON, a.AttachmentsJSON, strconv.FormatInt(a.PublishedAt, 10)}))))
}

func baiduPush(client *http.Client, endpoint, articleURL string) string {
	resp, err := client.Post(endpoint, "text/plain", strings.NewReader(articleURL+"\n"))
	if err != nil {
		return "请求未获确认，请检查网络和 API 地址后重试"
	}
	defer resp.Body.Close()
	var result struct {
		Success     int
		Error       int
		NotSameSite []string `json:"not_same_site"`
		NotValid    []string `json:"not_valid"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 32768)).Decode(&result) != nil {
		return "百度返回了无法识别的结果"
	}
	if resp.StatusCode == 200 && result.Success == 1 && result.Error == 0 && len(result.NotSameSite) == 0 && len(result.NotValid) == 0 {
		return "API 已提交"
	}
	return fmt.Sprintf("百度未确认提交（HTTP %d，错误码 %d），请核对域名、令牌及配额", resp.StatusCode, result.Error)
}

func (s *Server) submitBaidu(id int64) error {
	s.pushMu.Lock()
	defer s.pushMu.Unlock()
	a, err := s.Store.GetArticleByID(id)
	if err != nil {
		return err
	}
	if a.Status != 1 {
		return nil
	}
	endpoint, err := s.baiduEndpoint()
	if err != nil || endpoint == "" {
		return err
	}
	version := articleVersion(a)
	var lastVersion, state string
	err = s.Store.DB.QueryRow("SELECT version,submission FROM article_discovery WHERE article_id=?", id).Scan(&lastVersion, &state)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if lastVersion == version && (state == "API 已提交" || state == "人工已提交") {
		return nil
	}
	client := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	publicURL := fmt.Sprintf("https://www.%s.com/article/%d.html", s.Cfg.SiteKey, id)
	result := baiduPush(client, endpoint, publicURL)
	return s.recordSubmission(id, version, result)
}

func (s *Server) recordSubmission(id int64, version, result string) error {
	_, err := s.Store.DB.Exec(`INSERT INTO article_discovery(article_id,version,submission,submitted_at) VALUES(?,?,?,?)
 ON CONFLICT(article_id) DO UPDATE SET version=excluded.version,submission=excluded.submission,submitted_at=excluded.submitted_at`, id, version, result, time.Now().Unix())
	return err
}

func (s *Server) publication(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	a, err := s.Store.GetArticleByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPost {
		if a.Status != 1 {
			http.Error(w, "文章尚未发布", 409)
			return
		}
		action := r.FormValue("action")
		switch action {
		case "submit":
			err = s.submitBaidu(id)
		case "manual":
			err = s.recordSubmission(id, articleVersion(a), "人工已提交")
		case "indexed", "unknown":
			var ts int64
			if action == "indexed" {
				ts = time.Now().Unix()
			}
			_, err = s.Store.DB.Exec(`INSERT INTO article_discovery(article_id,indexed_at) VALUES(?,?) ON CONFLICT(article_id) DO UPDATE SET indexed_at=excluded.indexed_at`, id, ts)
		default:
			http.Error(w, "无效操作", 400)
			return
		}
		if err != nil {
			http.Error(w, "操作未完成", 500)
			return
		}
		s.Store.AddAdminLog(sess.AdminID, sess.Username, "百度收录记录", fmt.Sprintf("%s #%d", action, id), auth.ClientIP(r))
		http.Redirect(w, r, s.publicationURL(id), http.StatusSeeOther)
		return
	}
	data := s.adminBaseData(sess, "articles", "发布核验", r)
	data["Article"] = a
	endpoint, err := s.baiduEndpoint()
	if err != nil {
		http.Error(w, "无法读取推送配置", 500)
		return
	}
	data["BaiduReady"] = endpoint != ""
	var version, status string
	var submitted, indexed int64
	err = s.Store.DB.QueryRow("SELECT version,submission,submitted_at,indexed_at FROM article_discovery WHERE article_id=?", id).Scan(&version, &status, &submitted, &indexed)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "无法读取提交记录", 500)
		return
	}
	if status == "" {
		status = "尚未提交"
	} else if version != articleVersion(a) {
		status = "前一版本：" + status
	}
	data["Submission"] = status
	data["SubmittedAt"] = submitted
	data["IndexedAt"] = indexed
	if a.Status == 1 {
		var ahead int
		err = s.Store.DB.QueryRow(`SELECT COUNT(*) FROM articles WHERE category_id=? AND status=1 AND
   (is_pinned,published_at,id)>(?,?,?)`, a.CategoryID, a.IsPinned, a.PublishedAt, a.ID).Scan(&ahead)
		if err != nil {
			http.Error(w, "无法定位栏目页", 500)
			return
		}
		size := 12
		if a.CategoryModel == "gallery" || a.CategoryModel == "honors" {
			size = 16
		}
		category := "/" + a.CategorySlug
		if page := ahead/size + 1; page > 1 {
			category += "?page=" + strconv.Itoa(page)
		}
		data["CategoryURL"] = category
		limits := map[string]int{"news": 6}
		if s.Cfg.SiteKey == "njhuanwu" {
			limits["products"] = 4
			limits["honors"] = 6
		} else {
			limits["services"] = 4
			limits["knowledge"] = 5
			limits["laws"] = 5
		}
		data["CheckHome"] = ahead < limits[a.CategorySlug]
	}
	w.Header().Set("Cache-Control", "no-store")
	s.renderAdmin(w, "publication.html", data)
}
