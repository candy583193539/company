package handlers

import (
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"njhuanwu-web/internal/auth"
	"njhuanwu-web/internal/db"
	"njhuanwu-web/internal/sanitize"
	"njhuanwu-web/internal/seo"
)

type Config struct {
	SiteKey      string // "njhuanwu" or "jyhjfw"
	TemplatesDir string
	StaticDir    string
	UploadsDir   string
	CheckDir     string
	AdminPath    string // default "/admin"
	BaseURL      string // optional override
}

type Server struct {
	Store   *db.Store
	Auth    *auth.Manager
	Cfg     Config
	funcMap template.FuncMap
	pushMu  sync.Mutex
}

func NewServer(store *db.Store, authMgr *auth.Manager, cfg Config) *Server {
	if cfg.AdminPath == "" {
		cfg.AdminPath = "/admin"
	}
	cfg.AdminPath = "/" + strings.Trim(cfg.AdminPath, "/")

	s := &Server{
		Store: store,
		Auth:  authMgr,
		Cfg:   cfg,
	}
	s.funcMap = template.FuncMap{
		"safeHTML": func(v string) template.HTML { return template.HTML(v) },
		"formatDate": func(ts int64) string {
			if ts <= 0 {
				return ""
			}
			return time.Unix(ts, 0).Format("2006-01-02")
		},
		"formatDateTime": func(ts int64) string {
			if ts <= 0 {
				return ""
			}
			return time.Unix(ts, 0).Format("2006-01-02 15:04")
		},
		"dayOnly": func(ts int64) string {
			if ts <= 0 {
				return "01"
			}
			return time.Unix(ts, 0).Format("02")
		},
		"yearMonth": func(ts int64) string {
			if ts <= 0 {
				return ""
			}
			return time.Unix(ts, 0).Format("2006-01")
		},
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b },
		"seq": func(start, end int) []int {
			var res []int
			for i := start; i <= end; i++ {
				res = append(res, i)
			}
			return res
		},
		"fileSize": func(b int64) string {
			switch {
			case b >= 1<<20:
				return fmt.Sprintf("%.1f MB", float64(b)/float64(1<<20))
			case b >= 1<<10:
				return fmt.Sprintf("%.1f KB", float64(b)/float64(1<<10))
			default:
				return fmt.Sprintf("%d B", b)
			}
		},
		"isImage": func(mime string) bool {
			return strings.HasPrefix(mime, "image/")
		},
		"hasPrefix": strings.HasPrefix,
		"truncate": func(s string, n int) string {
			r := []rune(s)
			if len(r) <= n {
				return s
			}
			return string(r[:n]) + "..."
		},
		"catURL": func(c *db.Category) string {
			if c.ModelType == "external" && c.ExternalURL != "" {
				return c.ExternalURL
			}
			return "/" + c.Slug
		},
		"adminPath": func() string { return cfg.AdminPath },
		"siteKey":   func() string { return cfg.SiteKey },
		"nowYear":   func() int { return time.Now().Year() },
		"yearsSince": func(y int) int {
			d := time.Now().Year() - y
			if d < 1 {
				return 1
			}
			return d
		},
		"plainText": func(raw string, n int) string {
			return sanitize.MakeSummary(raw, "", n)
		},
		"isRealImage": func(src string) bool {
			s := strings.TrimSpace(src)
			return s != "" && !strings.HasPrefix(s, "/public/")
		},
		"isEven": func(n int) bool { return n%2 == 0 },
	}
	return s
}

func (s *Server) renderFront(w http.ResponseWriter, pageTpl string, data map[string]interface{}) {
	layout := filepath.Join(s.Cfg.TemplatesDir, "layout.html")
	page := filepath.Join(s.Cfg.TemplatesDir, pageTpl)
	tmpl, err := template.New("layout.html").Funcs(s.funcMap).ParseFiles(layout, page)
	if err != nil {
		log.Printf("template parse error (%s): %v", pageTpl, err)
		http.Error(w, "Template Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "layout.html", data); err != nil {
		log.Printf("template exec error (%s): %v", pageTpl, err)
	}
}

func (s *Server) renderAdmin(w http.ResponseWriter, pageTpl string, data map[string]interface{}) {
	layout := filepath.Join(s.Cfg.TemplatesDir, "admin", "layout.html")
	page := filepath.Join(s.Cfg.TemplatesDir, "admin", pageTpl)
	tmpl, err := template.New("layout.html").Funcs(s.funcMap).ParseFiles(layout, page)
	if err != nil {
		log.Printf("admin template parse error (%s): %v", pageTpl, err)
		http.Error(w, "Admin Template Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "layout.html", data); err != nil {
		log.Printf("admin template exec error (%s): %v", pageTpl, err)
	}
}

func (s *Server) renderAdminStandalone(w http.ResponseWriter, pageTpl string, data map[string]interface{}) {
	page := filepath.Join(s.Cfg.TemplatesDir, "admin", pageTpl)
	tmpl, err := template.New(filepath.Base(page)).Funcs(s.funcMap).ParseFiles(page)
	if err != nil {
		log.Printf("admin standalone parse error (%s): %v", pageTpl, err)
		http.Error(w, "Template Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = tmpl.Execute(w, data)
}

func (s *Server) baseURL(r *http.Request, settings map[string]string) string {
	if s.Cfg.BaseURL != "" {
		return strings.TrimRight(s.Cfg.BaseURL, "/")
	}
	if u := strings.TrimSpace(settings["site_url"]); u != "" && !strings.Contains(r.Host, "127.0.0.1") && !strings.Contains(r.Host, "localhost") {
		return strings.TrimRight(u, "/")
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Server) commonFrontData(r *http.Request, activeSlug string) map[string]interface{} {
	settings, _ := s.Store.GetSettingsMap()
	navTree, _ := s.Store.GetNavTree()
	links, _ := s.Store.ListLinks(true)
	base := s.baseURL(r, settings)
	return map[string]interface{}{
		"Site":       settings,
		"Nav":        navTree,
		"Links":      links,
		"ActiveSlug": activeSlug,
		"BaseURL":    base,
		"Canonical":  base + r.URL.Path,
		"SiteKey":    s.Cfg.SiteKey,
	}
}

// Middleware: security headers + gzip + panic recovery
type gzipResponseWriter struct {
	io.Writer
	http.ResponseWriter
}

func (g gzipResponseWriter) Write(b []byte) (int, error) {
	return g.Writer.Write(b)
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("PANIC on %s: %v", r.URL.Path, rec)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()

		// Security Headers
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")

		// Static & Upload files bypass gzip wrapper so http.ServeFile handles ranges/etag cleanly
		p := r.URL.Path
		if strings.HasPrefix(p, "/static/") {
			s.serveStaticDir(w, r, s.Cfg.StaticDir, "/static/")
			return
		}
		if strings.HasPrefix(p, "/uploads/") {
			s.serveSafeUpload(w, r)
			return
		}
		if s.Cfg.CheckDir != "" && (p == "/check" || strings.HasPrefix(p, "/check/")) {
			if p == "/check" {
				http.Redirect(w, r, "/check/", http.StatusMovedPermanently)
				return
			}
			s.serveStaticDir(w, r, s.Cfg.CheckDir, "/check/")
			return
		}
		if p == "/favicon.ico" {
			serveFileNoSendfile(w, r, filepath.Join(s.Cfg.StaticDir, "favicon.ico"))
			return
		}
		if p == "/fileauth.txt" {
			f := filepath.Join(s.Cfg.StaticDir, "fileauth.txt")
			if _, err := os.Stat(f); err == nil {
				serveFileNoSendfile(w, r, f)
				return
			}
		}

		// Gzip for HTML/XML/JSON/TXT responses
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") && !strings.HasPrefix(p, s.Cfg.AdminPath+"/upload") {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Add("Vary", "Accept-Encoding")
			gz := gzip.NewWriter(w)
			defer gz.Close()
			s.route(gzipResponseWriter{Writer: gz, ResponseWriter: w}, r)
			return
		}
		s.route(w, r)
	})
}

// noSendfileReadSeeker wraps *os.File to expose only io.ReadSeeker, preventing
// net/http from invoking macOS sendfile(2) on external volumes where sendfile
// can return short writes and trigger ERR_CONTENT_LENGTH_MISMATCH.
type noSendfileReadSeeker struct {
	f *os.File
}

func (r noSendfileReadSeeker) Read(p []byte) (int, error)         { return r.f.Read(p) }
func (r noSendfileReadSeeker) Seek(o int64, w int) (int64, error) { return r.f.Seek(o, w) }

func serveFileNoSendfile(w http.ResponseWriter, r *http.Request, full string) {
	info, err := os.Stat(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if info.IsDir() {
		idx := filepath.Join(full, "index.html")
		if idxInfo, ierr := os.Stat(idx); ierr == nil && !idxInfo.IsDir() {
			full = idx
			info = idxInfo
		} else {
			http.NotFound(w, r)
			return
		}
	}
	f, err := os.Open(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	http.ServeContent(w, r, info.Name(), info.ModTime(), noSendfileReadSeeker{f: f})
}

func (s *Server) serveStaticDir(w http.ResponseWriter, r *http.Request, rootDir, prefix string) {
	rel := strings.TrimPrefix(r.URL.Path, prefix)
	clean := filepath.Clean("/" + rel)
	full := filepath.Join(rootDir, clean)
	if !strings.HasPrefix(full, filepath.Clean(rootDir)) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=604800")
	serveFileNoSendfile(w, r, full)
}

var allowedServeUploadExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".svg": true,
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true,
	".zip": true, ".ico": true,
}

func (s *Server) serveSafeUpload(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/uploads/")
	clean := filepath.Clean("/" + rel)
	ext := strings.ToLower(filepath.Ext(clean))
	if !allowedServeUploadExts[ext] {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(s.Cfg.UploadsDir, clean)
	if !strings.HasPrefix(full, filepath.Clean(s.Cfg.UploadsDir)) {
		http.NotFound(w, r)
		return
	}
	if ext == ".svg" {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	}
	w.Header().Set("Cache-Control", "public, max-age=2592000")
	serveFileNoSendfile(w, r, full)
}

func (s *Server) route(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path

	// Legacy EyouCMS query & dead link redirects
	if seo.HandleLegacyQuery(w, r, s.Store) {
		return
	}

	// Admin CMS routes
	if p == s.Cfg.AdminPath || strings.HasPrefix(p, s.Cfg.AdminPath+"/") {
		s.routeAdmin(w, r)
		return
	}

	// SEO Endpoints
	switch p {
	case "/sitemap.xml":
		settings, _ := s.Store.GetSettingsMap()
		xmlStr, _ := seo.BuildSitemapXML(s.baseURL(r, settings), s.Store)
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		_, _ = w.Write([]byte(xmlStr))
		return
	case "/sitemap.txt":
		settings, _ := s.Store.GetSettingsMap()
		txt := seo.BuildSitemapTXT(s.baseURL(r, settings), s.Store)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(txt))
		return
	case "/robots.txt":
		settings, _ := s.Store.GetSettingsMap()
		txt := seo.BuildRobotsTXT(s.baseURL(r, settings))
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(txt))
		return
	case "/api/guestbook":
		s.handleGuestbookSubmit(w, r)
		return
	case "/search":
		s.handleSearch(w, r)
		return
	case "/":
		s.handleHome(w, r)
		return
	}

	// Article detail: /article/{id}.html
	if strings.HasPrefix(p, "/article/") && strings.HasSuffix(p, ".html") {
		idStr := strings.TrimSuffix(strings.TrimPrefix(p, "/article/"), ".html")
		if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			s.handleArticleDetail(w, r, id)
			return
		}
	}

	// Category slug or legacy slug redirect
	trimmed := strings.Trim(p, "/")
	if !strings.Contains(trimmed, "/") && trimmed != "" {
		if target, ok := seo.LegacySlugMap[trimmed]; ok {
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}
		if cat, err := s.Store.GetCategoryBySlug(trimmed); err == nil {
			s.handleCategory(w, r, cat)
			return
		}
	}

	// Legacy nested article paths like /xinwendongtai/133.html
	if parts := strings.Split(trimmed, "/"); len(parts) == 2 && strings.HasSuffix(parts[1], ".html") {
		idStr := strings.TrimSuffix(parts[1], ".html")
		if aid, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			if art, err := s.Store.GetArticleByLegacyAID(aid); err == nil {
				http.Redirect(w, r, fmt.Sprintf("/article/%d.html", art.ID), http.StatusMovedPermanently)
				return
			}
		}
	}

	s.handleNotFound(w, r)
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	data := s.commonFrontData(r, "home")
	settings := data["Site"].(map[string]string)

	banners, _ := s.Store.ListBanners(true)
	data["Banners"] = banners
	data["PageTitle"] = settings["seo_title"]
	data["PageKeywords"] = settings["seo_keywords"]
	data["PageDescription"] = settings["seo_description"]
	data["JSONLD"] = seo.OrgJSONLD(settings, data["BaseURL"].(string))

	if s.Cfg.SiteKey == "njhuanwu" {
		if newsCat, err := s.Store.GetCategoryBySlug("news"); err == nil {
			news, newsTotal, _ := s.Store.ListArticles(newsCat.ID, 1, "", 1, 6)
			data["News"] = news
			data["NewsTotal"] = newsTotal
			data["NewsCat"] = newsCat
		} else {
			news, _ := s.Store.ListArticlesBySlug("news", 6)
			data["News"] = news
			data["NewsTotal"] = len(news)
		}
		products, _ := s.Store.ListArticlesBySlug("products", 4)
		honors, _ := s.Store.ListArticlesBySlug("honors", 6)
		data["Products"] = products
		data["Honors"] = honors

		if c, err := s.Store.GetCategoryBySlug("about"); err == nil {
			data["AboutCat"] = c
		}
		if c, err := s.Store.GetCategoryBySlug("culture"); err == nil {
			data["CultureCat"] = c
		}
		if c, err := s.Store.GetCategoryBySlug("network"); err == nil {
			data["NetworkCat"] = c
		}
		if c, err := s.Store.GetCategoryBySlug("careers"); err == nil {
			data["CareersCat"] = c
		}
		if c, err := s.Store.GetCategoryBySlug("products"); err == nil {
			data["ProductsCat"] = c
		}
		if c, err := s.Store.GetCategoryBySlug("honors"); err == nil {
			data["HonorsCat"] = c
		}
		if c, err := s.Store.GetCategoryBySlug("recycle"); err == nil {
			data["RecycleCat"] = c
		}
	} else {
		news, _ := s.Store.ListArticlesBySlug("news", 8)
		data["News"] = news
		services, _ := s.Store.ListArticlesBySlug("services", 4)
		laws, _ := s.Store.ListArticlesBySlug("laws", 6)
		knowledge, _ := s.Store.ListArticlesBySlug("knowledge", 6)
		data["Services"] = services
		data["Laws"] = laws
		data["Knowledge"] = knowledge
	}

	s.renderFront(w, "home.html", data)
}

func (s *Server) handleCategory(w http.ResponseWriter, r *http.Request, cat *db.Category) {
	if cat.ModelType == "external" && cat.ExternalURL != "" {
		http.Redirect(w, r, cat.ExternalURL, http.StatusFound)
		return
	}

	activeSlug := cat.Slug
	var parentCat *db.Category
	var siblings []*db.Category

	if cat.ParentID > 0 {
		if p, err := s.Store.GetCategoryByID(cat.ParentID); err == nil {
			parentCat = p
			activeSlug = p.Slug
			siblings, _ = s.Store.GetChildCategories(p.ID)
		}
	} else {
		children, _ := s.Store.GetChildCategories(cat.ID)
		if len(children) > 0 {
			siblings = children
		}
	}

	data := s.commonFrontData(r, activeSlug)
	settings := data["Site"].(map[string]string)
	data["Category"] = cat
	data["ParentCategory"] = parentCat
	data["Siblings"] = siblings

	title := cat.SEOTitle
	if title == "" {
		title = fmt.Sprintf("%s - %s", cat.Name, settings["site_name"])
	}
	kw := cat.SEOKeywords
	if kw == "" {
		kw = settings["seo_keywords"]
	}
	desc := cat.SEODescription
	if desc == "" {
		desc = settings["seo_description"]
	}
	data["PageTitle"] = title
	data["PageKeywords"] = kw
	data["PageDescription"] = desc

	if cat.ModelType == "single" {
		s.renderFront(w, "single.html", data)
		return
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize := 12
	if cat.ModelType == "gallery" || cat.ModelType == "honors" {
		pageSize = 16
	}
	kwFilter := strings.TrimSpace(r.URL.Query().Get("q"))
	items, total, _ := s.Store.ListArticles(cat.ID, 1, kwFilter, page, pageSize)
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page > 1 && page <= totalPages && kwFilter == "" {
		data["Canonical"] = fmt.Sprintf("%s/%s?page=%d", data["BaseURL"], cat.Slug, page)
		data["PageTitle"] = fmt.Sprintf("%s - 第%d页", title, page)
	}
	data["Articles"] = items
	data["Total"] = total
	data["Page"] = page
	data["TotalPages"] = totalPages
	data["Keyword"] = kwFilter

	// Recent news for sidebar
	recent, _ := s.Store.ListArticlesBySlug("news", 6)
	data["RecentNews"] = recent

	s.renderFront(w, "list.html", data)
}

func (s *Server) handleArticleDetail(w http.ResponseWriter, r *http.Request, id int64) {
	art, err := s.Store.GetArticleByID(id)
	if err != nil || art.Status != 1 {
		s.handleNotFound(w, r)
		return
	}
	s.Store.IncrementViews(art.ID)
	art.Views++

	data := s.commonFrontData(r, art.CategorySlug)
	settings := data["Site"].(map[string]string)
	prev, next := s.Store.GetPrevNextArticle(art.CategoryID, art.ID, art.PublishedAt)
	related, _, _ := s.Store.ListArticles(art.CategoryID, 1, "", 1, 6)

	var filteredRelated []*db.Article
	for _, item := range related {
		if item.ID != art.ID {
			filteredRelated = append(filteredRelated, item)
		}
	}

	title := art.SEOTitle
	if title == "" {
		title = fmt.Sprintf("%s - %s - %s", art.Title, art.CategoryName, settings["site_name"])
	}
	kw := art.SEOKeywords
	if kw == "" {
		kw = art.Title + "," + art.CategoryName + "," + settings["site_short_name"]
	}
	desc := art.SEODescription
	if desc == "" {
		desc = art.Summary
	}

	data["Article"] = art
	data["Prev"] = prev
	data["Next"] = next
	data["Related"] = filteredRelated
	data["PageTitle"] = title
	data["PageKeywords"] = kw
	data["PageDescription"] = desc
	data["JSONLD"] = seo.ArticleJSONLD(art, settings, data["BaseURL"].(string), s.publicCover(art.CoverImage))

	s.renderFront(w, "detail.html", data)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		q = strings.TrimSpace(r.URL.Query().Get("keywords"))
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize := 12
	var items []*db.Article
	var total int
	if q != "" {
		items, total, _ = s.Store.ListArticles(0, 1, q, page, pageSize)
	}
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}

	data := s.commonFrontData(r, "search")
	settings := data["Site"].(map[string]string)
	data["Query"] = q
	data["Articles"] = items
	data["Total"] = total
	data["Page"] = page
	data["TotalPages"] = totalPages
	data["PageTitle"] = fmt.Sprintf("搜索“%s” - %s", q, settings["site_name"])
	data["PageKeywords"] = settings["seo_keywords"]
	data["PageDescription"] = settings["seo_description"]
	s.renderFront(w, "search.html", data)
}

func (s *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
	data := s.commonFrontData(r, "")
	settings := data["Site"].(map[string]string)
	data["PageTitle"] = "页面未找到 - " + settings["site_name"]
	data["PageKeywords"] = settings["seo_keywords"]
	data["PageDescription"] = settings["seo_description"]
	s.renderFront(w, "404.html", data)
}

func (s *Server) handleGuestbookSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	ip := auth.ClientIP(r)
	if !s.Auth.AllowGuestbook(ip) {
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "message": "提交过于频繁，请10分钟后再试"})
		return
	}
	_ = r.ParseForm()
	// Honeypot check against bots
	if strings.TrimSpace(r.FormValue("website")) != "" {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "message": "留言提交成功，我们会尽快联系您！"})
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	phone := strings.TrimSpace(r.FormValue("phone"))
	email := strings.TrimSpace(r.FormValue("email"))
	company := strings.TrimSpace(r.FormValue("company"))
	message := strings.TrimSpace(r.FormValue("message"))

	if name == "" || phone == "" || message == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "message": "请填写姓名、联系电话和留言内容"})
		return
	}
	if len([]rune(message)) > 2000 || len([]rune(name)) > 60 || len([]rune(phone)) > 40 {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "message": "输入内容超过长度限制"})
		return
	}
	entry := &db.GuestbookEntry{
		Name:    name,
		Phone:   phone,
		Email:   email,
		Company: company,
		Message: message,
		IP:      ip,
	}
	if err := s.Store.AddGuestbook(entry); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "message": "保存失败，请稍后重试"})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "message": "留言提交成功！我们的专业顾问将尽快与您联系。"})
}

// ======================= ADMIN CMS ROUTES =======================

func (s *Server) routeAdmin(w http.ResponseWriter, r *http.Request) {
	sub := strings.TrimPrefix(r.URL.Path, s.Cfg.AdminPath)
	if sub == "" {
		sub = "/"
	}

	// Login / Logout
	if sub == "/login" {
		s.handleAdminLogin(w, r)
		return
	}
	if sub == "/logout" {
		s.Auth.ClearSession(w)
		http.Redirect(w, r, s.Cfg.AdminPath+"/login", http.StatusSeeOther)
		return
	}

	// Require valid admin session
	sess, err := s.Auth.ParseSession(r)
	if err != nil {
		http.Redirect(w, r, s.Cfg.AdminPath+"/login", http.StatusSeeOther)
		return
	}

	// CSRF verification for all state-changing requests
	if r.Method == http.MethodPost {
		token := r.Header.Get("X-CSRF-Token")
		if token == "" {
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				_ = r.ParseMultipartForm(32 << 20)
			} else {
				_ = r.ParseForm()
			}
			token = r.FormValue("csrf_token")
		}
		if !s.Auth.VerifyCSRF(sess, token) {
			http.Error(w, "CSRF校验失败，请刷新页面后重试", http.StatusForbidden)
			return
		}
	}

	switch {
	case sub == "/" || sub == "/dashboard":
		s.handleAdminDashboard(w, r, sess)
	case sub == "/publication" && (r.Method == http.MethodGet || r.Method == http.MethodPost):
		s.publication(w, r, sess)
	case sub == "/baidu-config" && r.Method == http.MethodPost:
		s.saveBaiduConfig(w, r)
	case sub == "/articles":
		s.handleAdminArticles(w, r, sess)
	case sub == "/articles/new":
		s.handleAdminArticleEdit(w, r, sess, 0)
	case strings.HasPrefix(sub, "/articles/edit/"):
		id, _ := strconv.ParseInt(strings.TrimPrefix(sub, "/articles/edit/"), 10, 64)
		s.handleAdminArticleEdit(w, r, sess, id)
	case sub == "/articles/save" && r.Method == http.MethodPost:
		s.handleAdminArticleSave(w, r, sess)
	case strings.HasPrefix(sub, "/articles/delete/") && r.Method == http.MethodPost:
		id, _ := strconv.ParseInt(strings.TrimPrefix(sub, "/articles/delete/"), 10, 64)
		_ = s.Store.DeleteArticle(id)
		s.Store.AddAdminLog(sess.AdminID, sess.Username, "删除内容", fmt.Sprintf("ID=%d", id), auth.ClientIP(r))
		http.Redirect(w, r, s.Cfg.AdminPath+"/articles?msg=deleted", http.StatusSeeOther)
	case strings.HasPrefix(sub, "/articles/toggle/") && r.Method == http.MethodPost:
		id, _ := strconv.ParseInt(strings.TrimPrefix(sub, "/articles/toggle/"), 10, 64)
		if err := s.Store.ToggleArticleStatus(id); err != nil {
			http.Error(w, "状态更新失败", 500)
			return
		}
		s.afterPublication(w, r, id)
	case sub == "/categories":
		s.handleAdminCategories(w, r, sess)
	case sub == "/categories/new":
		s.handleAdminCategoryEdit(w, r, sess, 0)
	case strings.HasPrefix(sub, "/categories/edit/"):
		id, _ := strconv.ParseInt(strings.TrimPrefix(sub, "/categories/edit/"), 10, 64)
		s.handleAdminCategoryEdit(w, r, sess, id)
	case sub == "/categories/save" && r.Method == http.MethodPost:
		s.handleAdminCategorySave(w, r, sess)
	case strings.HasPrefix(sub, "/categories/delete/") && r.Method == http.MethodPost:
		id, _ := strconv.ParseInt(strings.TrimPrefix(sub, "/categories/delete/"), 10, 64)
		if err := s.Store.DeleteCategory(id); err != nil {
			http.Redirect(w, r, s.Cfg.AdminPath+"/categories?err="+err.Error(), http.StatusSeeOther)
			return
		}
		s.Store.AddAdminLog(sess.AdminID, sess.Username, "删除栏目", fmt.Sprintf("ID=%d", id), auth.ClientIP(r))
		http.Redirect(w, r, s.Cfg.AdminPath+"/categories?msg=deleted", http.StatusSeeOther)
	case sub == "/banners":
		s.handleAdminBanners(w, r, sess)
	case sub == "/banners/save" && r.Method == http.MethodPost:
		s.handleAdminBannerSave(w, r, sess)
	case strings.HasPrefix(sub, "/banners/delete/") && r.Method == http.MethodPost:
		id, _ := strconv.ParseInt(strings.TrimPrefix(sub, "/banners/delete/"), 10, 64)
		_ = s.Store.DeleteBanner(id)
		http.Redirect(w, r, s.Cfg.AdminPath+"/banners?msg=deleted", http.StatusSeeOther)
	case sub == "/guestbook":
		s.handleAdminGuestbook(w, r, sess)
	case strings.HasPrefix(sub, "/guestbook/update/") && r.Method == http.MethodPost:
		id, _ := strconv.ParseInt(strings.TrimPrefix(sub, "/guestbook/update/"), 10, 64)
		st, _ := strconv.Atoi(r.FormValue("status"))
		note := strings.TrimSpace(r.FormValue("admin_note"))
		_ = s.Store.UpdateGuestbook(id, st, note)
		http.Redirect(w, r, s.Cfg.AdminPath+"/guestbook?msg=updated", http.StatusSeeOther)
	case strings.HasPrefix(sub, "/guestbook/delete/") && r.Method == http.MethodPost:
		id, _ := strconv.ParseInt(strings.TrimPrefix(sub, "/guestbook/delete/"), 10, 64)
		_ = s.Store.DeleteGuestbook(id)
		http.Redirect(w, r, s.Cfg.AdminPath+"/guestbook?msg=deleted", http.StatusSeeOther)
	case sub == "/links":
		s.handleAdminLinks(w, r, sess)
	case sub == "/links/save" && r.Method == http.MethodPost:
		s.handleAdminLinkSave(w, r, sess)
	case strings.HasPrefix(sub, "/links/delete/") && r.Method == http.MethodPost:
		id, _ := strconv.ParseInt(strings.TrimPrefix(sub, "/links/delete/"), 10, 64)
		_ = s.Store.DeleteLink(id)
		http.Redirect(w, r, s.Cfg.AdminPath+"/links?msg=deleted", http.StatusSeeOther)
	case sub == "/media":
		s.handleAdminMedia(w, r, sess)
	case sub == "/upload" && r.Method == http.MethodPost:
		s.handleAdminUpload(w, r, sess)
	case strings.HasPrefix(sub, "/media/delete/") && r.Method == http.MethodPost:
		id, _ := strconv.ParseInt(strings.TrimPrefix(sub, "/media/delete/"), 10, 64)
		if mf, err := s.Store.GetMediaByID(id); err == nil {
			rel := strings.TrimPrefix(mf.URL, "/uploads/")
			full := filepath.Join(s.Cfg.UploadsDir, filepath.Clean("/"+rel))
			if strings.HasPrefix(full, filepath.Clean(s.Cfg.UploadsDir)) {
				_ = os.Remove(full)
			}
		}
		_ = s.Store.DeleteMedia(id)
		http.Redirect(w, r, s.Cfg.AdminPath+"/media?msg=deleted", http.StatusSeeOther)
	case sub == "/settings":
		s.handleAdminSettings(w, r, sess)
	case sub == "/account":
		s.handleAdminAccount(w, r, sess)
	default:
		http.Redirect(w, r, s.Cfg.AdminPath, http.StatusSeeOther)
	}
}

func (s *Server) adminBaseData(sess *auth.Session, activeMenu, pageTitle string, r *http.Request) map[string]interface{} {
	settings, _ := s.Store.GetSettingsMap()
	stats, _ := s.Store.GetDashboardStats()
	return map[string]interface{}{
		"Site":       settings,
		"Stats":      stats,
		"AdminUser":  sess.Username,
		"CSRF":       sess.CSRF,
		"ActiveMenu": activeMenu,
		"PageTitle":  pageTitle,
		"Msg":        r.URL.Query().Get("msg"),
		"Err":        r.URL.Query().Get("err"),
		"SiteKey":    s.Cfg.SiteKey,
	}
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	settings, _ := s.Store.GetSettingsMap()
	if _, err := s.Auth.ParseSession(r); err == nil {
		http.Redirect(w, r, s.Cfg.AdminPath, http.StatusSeeOther)
		return
	}
	errMsg := ""
	if r.Method == http.MethodPost {
		ip := auth.ClientIP(r)
		if s.Auth.IsLoginLocked(ip) {
			errMsg = "登录失败次数过多，账户已临时锁定10分钟，请稍后再试"
		} else {
			_ = r.ParseForm()
			user := strings.TrimSpace(r.FormValue("username"))
			pass := r.FormValue("password")
			adm, err := s.Store.GetAdminByUsername(user)
			if err != nil || !auth.VerifyPassword(adm.PasswordHash, pass) {
				s.Auth.RecordLoginFail(ip)
				s.Store.AddAdminLog(0, user, "登录失败", "用户名或密码错误", ip)
				errMsg = "用户名或密码错误"
			} else {
				s.Auth.ClearLoginFail(ip)
				_ = s.Store.UpdateAdminLogin(adm.ID, ip)
				s.Store.AddAdminLog(adm.ID, adm.Username, "登录成功", "进入管理后台", ip)
				s.Auth.CreateSession(w, adm.ID, adm.Username)
				http.Redirect(w, r, s.Cfg.AdminPath, http.StatusSeeOther)
				return
			}
		}
	}
	s.renderAdminStandalone(w, "login.html", map[string]interface{}{
		"Site":    settings,
		"Error":   errMsg,
		"SiteKey": s.Cfg.SiteKey,
	})
}

func (s *Server) handleAdminDashboard(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	data := s.adminBaseData(sess, "dashboard", "控制台概览", r)
	recentArts, _, _ := s.Store.ListArticles(0, -1, "", 1, 8)
	recentGB, _ := s.Store.ListGuestbook(6)
	logs, _ := s.Store.ListAdminLogs(10)
	data["RecentArticles"] = recentArts
	data["RecentGuestbook"] = recentGB
	data["Logs"] = logs
	s.renderAdmin(w, "dashboard.html", data)
}

func (s *Server) handleAdminArticles(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	data := s.adminBaseData(sess, "articles", "内容管理", r)
	catID, _ := strconv.ParseInt(r.URL.Query().Get("cat"), 10, 64)
	kw := strings.TrimSpace(r.URL.Query().Get("q"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize := 15
	arts, total, _ := s.Store.ListArticles(catID, -1, kw, page, pageSize)
	cats, _ := s.Store.ListCategories(false)
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	data["Articles"] = arts
	data["Categories"] = cats
	data["SelectedCat"] = catID
	data["Keyword"] = kw
	data["Total"] = total
	data["Page"] = page
	data["TotalPages"] = totalPages
	s.renderAdmin(w, "articles.html", data)
}

func (s *Server) handleAdminArticleEdit(w http.ResponseWriter, r *http.Request, sess *auth.Session, id int64) {
	title := "发布新内容"
	art := &db.Article{Status: 1, PublishedAt: time.Now().Unix()}
	if id > 0 {
		if existing, err := s.Store.GetArticleByID(id); err == nil {
			art = existing
			title = "编辑内容"
		}
	}
	data := s.adminBaseData(sess, "articles", title, r)
	cats, _ := s.Store.ListCategories(false)
	data["Article"] = art
	data["Categories"] = cats
	data["PubDateStr"] = time.Unix(art.PublishedAt, 0).Format("2006-01-02T15:04")
	s.renderAdmin(w, "article_edit.html", data)
}

func (s *Server) handleAdminArticleSave(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	catID, _ := strconv.ParseInt(r.FormValue("category_id"), 10, 64)
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" || catID == 0 {
		http.Redirect(w, r, s.Cfg.AdminPath+"/articles?err=标题和栏目不能为空", http.StatusSeeOther)
		return
	}
	cleanContent := sanitize.CleanHTML(r.FormValue("content"))
	attachments := sanitize.ExtractAttachmentsJSON(cleanContent)
	summary := strings.TrimSpace(r.FormValue("summary"))
	if summary == "" && attachments != "[]" {
		settings, _ := s.Store.GetSettingsMap()
		summary = sanitize.AttachmentSummary(settings["site_name"], title, attachments)
	}
	if summary == "" {
		summary = sanitize.MakeSummary(cleanContent, title, 140)
	}
	pubTs := time.Now().Unix()
	if pubStr := strings.TrimSpace(r.FormValue("published_at")); pubStr != "" {
		if t, err := time.ParseInLocation("2006-01-02T15:04", pubStr, time.Local); err == nil {
			pubTs = t.Unix()
		}
	}
	status, _ := strconv.Atoi(r.FormValue("status"))
	art := &db.Article{
		ID:              id,
		CategoryID:      catID,
		Title:           title,
		Subtitle:        strings.TrimSpace(r.FormValue("subtitle")),
		Summary:         summary,
		Content:         cleanContent,
		CoverImage:      strings.TrimSpace(r.FormValue("cover_image")),
		GalleryJSON:     "[]",
		AttachmentsJSON: attachments,
		Author:          strings.TrimSpace(r.FormValue("author")),
		Tags:            strings.TrimSpace(r.FormValue("tags")),
		SEOTitle:        strings.TrimSpace(r.FormValue("seo_title")),
		SEOKeywords:     strings.TrimSpace(r.FormValue("seo_keywords")),
		SEODescription:  strings.TrimSpace(r.FormValue("seo_description")),
		IsFeatured:      r.FormValue("is_featured") == "1",
		IsPinned:        r.FormValue("is_pinned") == "1",
		Status:          status,
		PublishedAt:     pubTs,
	}
	if galLines := strings.TrimSpace(r.FormValue("gallery_lines")); galLines != "" {
		var imgs []string
		for _, line := range strings.Split(galLines, "\n") {
			if u := strings.TrimSpace(line); u != "" {
				imgs = append(imgs, u)
			}
		}
		if b, err := json.Marshal(imgs); err == nil {
			art.GalleryJSON = string(b)
		}
	}
	if err := s.Store.SaveArticle(art); err != nil {
		http.Redirect(w, r, s.Cfg.AdminPath+"/articles?err="+err.Error(), http.StatusSeeOther)
		return
	}
	action := "发布内容"
	if id > 0 {
		action = "更新内容"
	}
	s.Store.AddAdminLog(sess.AdminID, sess.Username, action, art.Title, auth.ClientIP(r))
	s.afterPublication(w, r, art.ID)
}

func (s *Server) handleAdminCategories(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	data := s.adminBaseData(sess, "categories", "栏目与单页管理", r)
	cats, _ := s.Store.ListCategories(false)
	data["Categories"] = cats
	s.renderAdmin(w, "categories.html", data)
}

func (s *Server) handleAdminCategoryEdit(w http.ResponseWriter, r *http.Request, sess *auth.Session, id int64) {
	title := "新增栏目"
	cat := &db.Category{ModelType: "article", SortOrder: 100, IsVisible: true}
	if id > 0 {
		if existing, err := s.Store.GetCategoryByID(id); err == nil {
			cat = existing
			title = "编辑栏目：" + existing.Name
		}
	}
	data := s.adminBaseData(sess, "categories", title, r)
	cats, _ := s.Store.ListCategories(false)
	data["Category"] = cat
	data["AllCategories"] = cats
	s.renderAdmin(w, "category_edit.html", data)
}

func (s *Server) handleAdminCategorySave(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	parentID, _ := strconv.ParseInt(r.FormValue("parent_id"), 10, 64)
	sortOrder, _ := strconv.Atoi(r.FormValue("sort_order"))
	slug := sanitize.SafeSlug(r.FormValue("slug"))
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || slug == "" {
		http.Redirect(w, r, s.Cfg.AdminPath+"/categories?err=栏目名称与英文Slug不能为空", http.StatusSeeOther)
		return
	}
	cat := &db.Category{
		ID:             id,
		ParentID:       parentID,
		Slug:           slug,
		Name:           name,
		EnName:         strings.TrimSpace(r.FormValue("en_name")),
		ModelType:      strings.TrimSpace(r.FormValue("model_type")),
		ExternalURL:    strings.TrimSpace(r.FormValue("external_url")),
		OpenNewTab:     r.FormValue("open_new_tab") == "1",
		CoverImage:     strings.TrimSpace(r.FormValue("cover_image")),
		SEOTitle:       strings.TrimSpace(r.FormValue("seo_title")),
		SEOKeywords:    strings.TrimSpace(r.FormValue("seo_keywords")),
		SEODescription: strings.TrimSpace(r.FormValue("seo_description")),
		Content:        sanitize.CleanHTML(r.FormValue("content")),
		SortOrder:      sortOrder,
		IsVisible:      r.FormValue("is_visible") == "1",
	}
	if err := s.Store.SaveCategory(cat); err != nil {
		http.Redirect(w, r, s.Cfg.AdminPath+"/categories?err="+err.Error(), http.StatusSeeOther)
		return
	}
	s.Store.AddAdminLog(sess.AdminID, sess.Username, "保存栏目", cat.Name, auth.ClientIP(r))
	http.Redirect(w, r, s.Cfg.AdminPath+"/categories?msg=saved", http.StatusSeeOther)
}

func (s *Server) handleAdminBanners(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	data := s.adminBaseData(sess, "banners", "首页Banner管理", r)
	banners, _ := s.Store.ListBanners(false)
	data["Banners"] = banners
	s.renderAdmin(w, "banners.html", data)
}

func (s *Server) handleAdminBannerSave(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	so, _ := strconv.Atoi(r.FormValue("sort_order"))
	b := &db.Banner{
		ID:        id,
		Title:     strings.TrimSpace(r.FormValue("title")),
		Subtitle:  strings.TrimSpace(r.FormValue("subtitle")),
		ImageURL:  strings.TrimSpace(r.FormValue("image_url")),
		LinkURL:   strings.TrimSpace(r.FormValue("link_url")),
		SortOrder: so,
		IsActive:  r.FormValue("is_active") == "1",
	}
	if b.ImageURL == "" {
		http.Redirect(w, r, s.Cfg.AdminPath+"/banners?err=请填写或上传Banner图片", http.StatusSeeOther)
		return
	}
	_ = s.Store.SaveBanner(b)
	s.Store.AddAdminLog(sess.AdminID, sess.Username, "更新Banner", b.Title, auth.ClientIP(r))
	http.Redirect(w, r, s.Cfg.AdminPath+"/banners?msg=saved", http.StatusSeeOther)
}

func (s *Server) handleAdminGuestbook(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	data := s.adminBaseData(sess, "guestbook", "客户留言管理", r)
	list, _ := s.Store.ListGuestbook(0)
	data["Guestbook"] = list
	s.renderAdmin(w, "guestbook.html", data)
}

func (s *Server) handleAdminLinks(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	data := s.adminBaseData(sess, "links", "友情链接管理", r)
	links, _ := s.Store.ListLinks(false)
	data["Links"] = links
	s.renderAdmin(w, "links.html", data)
}

func (s *Server) handleAdminLinkSave(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	so, _ := strconv.Atoi(r.FormValue("sort_order"))
	l := &db.Link{
		ID:        id,
		Title:     strings.TrimSpace(r.FormValue("title")),
		URL:       strings.TrimSpace(r.FormValue("url")),
		SortOrder: so,
		IsActive:  r.FormValue("is_active") == "1",
	}
	if l.Title == "" || l.URL == "" {
		http.Redirect(w, r, s.Cfg.AdminPath+"/links?err=名称与链接不能为空", http.StatusSeeOther)
		return
	}
	_ = s.Store.SaveLink(l)
	http.Redirect(w, r, s.Cfg.AdminPath+"/links?msg=saved", http.StatusSeeOther)
}

func (s *Server) handleAdminMedia(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	data := s.adminBaseData(sess, "media", "媒体与附件库", r)
	filter := r.URL.Query().Get("type")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize := 24
	files, total, _ := s.Store.ListMedia(filter, page, pageSize)
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	data["Files"] = files
	data["Filter"] = filter
	data["Total"] = total
	data["Page"] = page
	data["TotalPages"] = totalPages
	s.renderAdmin(w, "media.html", data)
}

var allowedUploadExts = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".pdf":  "application/pdf",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".zip":  "application/zip",
}

func (s *Server) handleAdminUpload(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	r.Body = http.MaxBytesReader(w, r.Body, 50<<20) // 50MB max
	if err := r.ParseMultipartForm(50 << 20); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "message": "文件过大（最大50MB）"})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "message": "未接收到文件"})
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	expectedMime, ok := allowedUploadExts[ext]
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "message": "出于安全限制，仅允许上传图片(jpg/png/gif/webp)或办公文档(pdf/doc/docx/xls/xlsx/zip)"})
		return
	}

	// Read first 512 bytes for MIME sniffing (blocks disguised scripts/HTML)
	head := make([]byte, 512)
	n, _ := file.Read(head)
	detected := http.DetectContentType(head[:n])
	if strings.Contains(detected, "text/html") || strings.Contains(detected, "javascript") || strings.Contains(detected, "x-php") {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "message": "检测到不安全的文件内容，已拦截"})
		return
	}

	dateDir := time.Now().Format("20060102")
	targetDir := filepath.Join(s.Cfg.UploadsDir, "allimg", dateDir)
	_ = os.MkdirAll(targetDir, 0755)
	randBytes := make([]byte, 8)
	_, _ = rand.Read(randBytes)
	newName := fmt.Sprintf("%d-%s%s", time.Now().Unix(), hex.EncodeToString(randBytes), ext)
	dstPath := filepath.Join(targetDir, newName)

	dst, err := os.Create(dstPath)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "message": "服务器写入失败"})
		return
	}
	defer dst.Close()
	written1, _ := dst.Write(head[:n])
	written2, err := io.Copy(dst, file)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "message": "保存文件出错"})
		return
	}
	totalSize := int64(written1) + written2
	publicURL := fmt.Sprintf("/uploads/allimg/%s/%s", dateDir, newName)

	_ = s.Store.AddMedia(&db.MediaFile{
		Filename:     newName,
		OriginalName: header.Filename,
		URL:          publicURL,
		MimeType:     expectedMime,
		FileSize:     totalSize,
	})
	s.Store.AddAdminLog(sess.AdminID, sess.Username, "上传文件", header.Filename+" -> "+publicURL, auth.ClientIP(r))

	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":            true,
		"url":           publicURL,
		"original_name": header.Filename,
		"mime":          expectedMime,
		"is_image":      strings.HasPrefix(expectedMime, "image/"),
	})
}

func (s *Server) handleAdminSettings(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if r.Method == http.MethodPost {
		keys := []string{
			"site_name", "site_short_name", "site_slogan", "site_logo", "site_url",
			"seo_title", "seo_keywords", "seo_description",
			"contact_phone", "contact_mobile", "contact_email", "contact_address",
			"wechat_id", "wechat_qr", "icp_number", "police_record", "police_record_code", "copyright",
		}
		vals := make(map[string]string)
		for _, k := range keys {
			vals[k] = r.FormValue(k)
		}
		_ = s.Store.UpdateSettings(vals)
		s.Store.AddAdminLog(sess.AdminID, sess.Username, "更新站点设置", "修改基本信息与SEO配置", auth.ClientIP(r))
		http.Redirect(w, r, s.Cfg.AdminPath+"/settings?msg=saved", http.StatusSeeOther)
		return
	}
	data := s.adminBaseData(sess, "settings", "站点与SEO设置", r)
	endpoint, err := s.baiduEndpoint()
	if err != nil {
		http.Error(w, "无法读取百度配置", 500)
		return
	}
	data["BaiduReady"] = endpoint != ""
	s.renderAdmin(w, "settings.html", data)
}

func (s *Server) handleAdminAccount(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if r.Method == http.MethodPost {
		adm, err := s.Store.GetAdminByID(sess.AdminID)
		if err != nil {
			http.Redirect(w, r, s.Cfg.AdminPath+"/account?err=账户异常", http.StatusSeeOther)
			return
		}
		displayName := strings.TrimSpace(r.FormValue("display_name"))
		if displayName == "" {
			displayName = adm.DisplayName
		}
		oldPass := r.FormValue("old_password")
		newPass := r.FormValue("new_password")
		newHash := ""
		if newPass != "" {
			if len(newPass) < 8 {
				http.Redirect(w, r, s.Cfg.AdminPath+"/account?err=新密码长度至少为8位", http.StatusSeeOther)
				return
			}
			if !auth.VerifyPassword(adm.PasswordHash, oldPass) {
				http.Redirect(w, r, s.Cfg.AdminPath+"/account?err=原密码不正确", http.StatusSeeOther)
				return
			}
			h, err := auth.HashPassword(newPass)
			if err != nil {
				http.Redirect(w, r, s.Cfg.AdminPath+"/account?err=密码加密失败", http.StatusSeeOther)
				return
			}
			newHash = h
		}
		_ = s.Store.UpdateAdminPassword(adm.ID, newHash, displayName)
		s.Store.AddAdminLog(sess.AdminID, sess.Username, "安全设置", "更新管理员信息/密码", auth.ClientIP(r))
		http.Redirect(w, r, s.Cfg.AdminPath+"/account?msg=saved", http.StatusSeeOther)
		return
	}
	data := s.adminBaseData(sess, "account", "账号安全与审计日志", r)
	adm, _ := s.Store.GetAdminByID(sess.AdminID)
	logs, _ := s.Store.ListAdminLogs(40)
	data["Admin"] = adm
	data["Logs"] = logs
	s.renderAdmin(w, "account.html", data)
}
