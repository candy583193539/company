package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB *sql.DB
}

type Setting struct {
	Key       string
	Value     string
	Label     string
	GroupName string
	UpdatedAt int64
}

type Admin struct {
	ID           int64
	Username     string
	PasswordHash string
	DisplayName  string
	Role         string
	LastLoginAt  int64
	LastLoginIP  string
	CreatedAt    int64
}

type AdminLog struct {
	ID        int64
	AdminID   int64
	Username  string
	Action    string
	Detail    string
	IP        string
	CreatedAt int64
}

type Category struct {
	ID             int64
	LegacyID       int64
	ParentID       int64
	Slug           string
	Name           string
	EnName         string
	ModelType      string
	ExternalURL    string
	OpenNewTab     bool
	CoverImage     string
	SEOTitle       string
	SEOKeywords    string
	SEODescription string
	Content        string
	SortOrder      int
	IsVisible      bool
	CreatedAt      int64
	UpdatedAt      int64
	Children       []*Category
	ArticleCount   int
}

type Attachment struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Ext  string `json:"ext"`
}

type Article struct {
	ID              int64
	LegacyAID       int64
	CategoryID      int64
	CategorySlug    string
	CategoryName    string
	CategoryModel   string
	Title           string
	Subtitle        string
	Summary         string
	Content         string
	CoverImage      string
	GalleryJSON     string
	Gallery         []string
	AttachmentsJSON string
	Attachments     []Attachment
	Author          string
	Source          string
	Tags            string
	SEOTitle        string
	SEOKeywords     string
	SEODescription  string
	Views           int
	IsFeatured      bool
	IsPinned        bool
	Status          int
	PublishedAt     int64
	CreatedAt       int64
	UpdatedAt       int64
}

type Banner struct {
	ID        int64
	Title     string
	Subtitle  string
	ImageURL  string
	LinkURL   string
	SortOrder int
	IsActive  bool
	CreatedAt int64
}

type GuestbookEntry struct {
	ID        int64
	Name      string
	Phone     string
	Email     string
	Company   string
	Message   string
	IP        string
	Status    int
	AdminNote string
	CreatedAt int64
}

type Link struct {
	ID        int64
	Title     string
	URL       string
	SortOrder int
	IsActive  bool
	CreatedAt int64
}

type MediaFile struct {
	ID           int64
	Filename     string
	OriginalName string
	URL          string
	MimeType     string
	FileSize     int64
	CreatedAt    int64
}

type DashboardStats struct {
	ArticleCount    int
	PublishedCount  int
	CategoryCount   int
	GuestbookCount  int
	UnreadGuestbook int
	MediaCount      int
	TotalViews      int
}

func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)", path)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	if err := conn.Ping(); err != nil {
		return nil, err
	}
	s := &Store{DB: conn}
	if err := s.ensureSchema(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.DB.Close()
}

func (s *Store) ensureSchema() error {
	const schema = `
CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL DEFAULT '',
    group_name TEXT NOT NULL DEFAULT 'general',
    updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS admins (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name TEXT NOT NULL DEFAULT '管理员',
    role TEXT NOT NULL DEFAULT 'admin',
    last_login_at INTEGER NOT NULL DEFAULT 0,
    last_login_ip TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS admin_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    admin_id INTEGER NOT NULL DEFAULT 0,
    username TEXT NOT NULL DEFAULT '',
    action TEXT NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    ip TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS categories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    legacy_id INTEGER NOT NULL DEFAULT 0,
    parent_id INTEGER NOT NULL DEFAULT 0,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    en_name TEXT NOT NULL DEFAULT '',
    model_type TEXT NOT NULL DEFAULT 'article',
    external_url TEXT NOT NULL DEFAULT '',
    open_new_tab INTEGER NOT NULL DEFAULT 0,
    cover_image TEXT NOT NULL DEFAULT '',
    seo_title TEXT NOT NULL DEFAULT '',
    seo_keywords TEXT NOT NULL DEFAULT '',
    seo_description TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 100,
    is_visible INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS articles (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    legacy_aid INTEGER NOT NULL DEFAULT 0,
    category_id INTEGER NOT NULL,
    title TEXT NOT NULL,
    subtitle TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL DEFAULT '',
    cover_image TEXT NOT NULL DEFAULT '',
    gallery_json TEXT NOT NULL DEFAULT '[]',
    attachments_json TEXT NOT NULL DEFAULT '[]',
    author TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT '',
    tags TEXT NOT NULL DEFAULT '',
    seo_title TEXT NOT NULL DEFAULT '',
    seo_keywords TEXT NOT NULL DEFAULT '',
    seo_description TEXT NOT NULL DEFAULT '',
    views INTEGER NOT NULL DEFAULT 0,
    is_featured INTEGER NOT NULL DEFAULT 0,
    is_pinned INTEGER NOT NULL DEFAULT 0,
    status INTEGER NOT NULL DEFAULT 1,
    published_at INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    FOREIGN KEY (category_id) REFERENCES categories(id)
);
CREATE INDEX IF NOT EXISTS idx_articles_cat_pub ON articles(category_id, status, is_pinned DESC, published_at DESC);
CREATE INDEX IF NOT EXISTS idx_articles_legacy ON articles(legacy_aid);
CREATE TABLE IF NOT EXISTS banners (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL DEFAULT '',
    subtitle TEXT NOT NULL DEFAULT '',
    image_url TEXT NOT NULL,
    link_url TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 10,
    is_active INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS guestbook (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL DEFAULT '',
    company TEXT NOT NULL DEFAULT '',
    message TEXT NOT NULL DEFAULT '',
    ip TEXT NOT NULL DEFAULT '',
    status INTEGER NOT NULL DEFAULT 0,
    admin_note TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS links (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    url TEXT NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 10,
    is_active INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS baidu_config (
    id INTEGER PRIMARY KEY CHECK(id=1),
    endpoint TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS article_discovery (
    article_id INTEGER PRIMARY KEY REFERENCES articles(id) ON DELETE CASCADE,
    version TEXT NOT NULL DEFAULT '',
    submission TEXT NOT NULL DEFAULT '',
    submitted_at INTEGER NOT NULL DEFAULT 0,
    indexed_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS media (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    filename TEXT NOT NULL,
    original_name TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL UNIQUE,
    mime_type TEXT NOT NULL DEFAULT '',
    file_size INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT 0
);`
	_, err := s.DB.Exec(schema)
	return err
}

// Settings
func (s *Store) GetSettingsMap() (map[string]string, error) {
	rows, err := s.DB.Query("SELECT key, value FROM settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

func (s *Store) ListSettings() ([]Setting, error) {
	rows, err := s.DB.Query("SELECT key, value, label, group_name, updated_at FROM settings ORDER BY group_name, key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Setting
	for rows.Next() {
		var st Setting
		if err := rows.Scan(&st.Key, &st.Value, &st.Label, &st.GroupName, &st.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, st)
	}
	return list, rows.Err()
}

func (s *Store) UpdateSettings(vals map[string]string) error {
	now := time.Now().Unix()
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare("INSERT INTO settings(key, value, updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for k, v := range vals {
		if _, err := stmt.Exec(k, strings.TrimSpace(v), now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Admins
func (s *Store) GetAdminByUsername(username string) (*Admin, error) {
	var a Admin
	err := s.DB.QueryRow(
		"SELECT id, username, password_hash, display_name, role, last_login_at, last_login_ip, created_at FROM admins WHERE username = ?",
		username,
	).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.DisplayName, &a.Role, &a.LastLoginAt, &a.LastLoginIP, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) GetAdminByID(id int64) (*Admin, error) {
	var a Admin
	err := s.DB.QueryRow(
		"SELECT id, username, password_hash, display_name, role, last_login_at, last_login_ip, created_at FROM admins WHERE id = ?",
		id,
	).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.DisplayName, &a.Role, &a.LastLoginAt, &a.LastLoginIP, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) UpdateAdminLogin(id int64, ip string) error {
	_, err := s.DB.Exec("UPDATE admins SET last_login_at=?, last_login_ip=? WHERE id=?", time.Now().Unix(), ip, id)
	return err
}

func (s *Store) UpdateAdminPassword(id int64, hash, displayName string) error {
	if hash != "" {
		_, err := s.DB.Exec("UPDATE admins SET password_hash=?, display_name=? WHERE id=?", hash, displayName, id)
		return err
	}
	_, err := s.DB.Exec("UPDATE admins SET display_name=? WHERE id=?", displayName, id)
	return err
}

func (s *Store) AddAdminLog(adminID int64, username, action, detail, ip string) {
	_, _ = s.DB.Exec(
		"INSERT INTO admin_logs(admin_id, username, action, detail, ip, created_at) VALUES(?,?,?,?,?,?)",
		adminID, username, action, detail, ip, time.Now().Unix(),
	)
}

func (s *Store) ListAdminLogs(limit int) ([]AdminLog, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.DB.Query("SELECT id, admin_id, username, action, detail, ip, created_at FROM admin_logs ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []AdminLog
	for rows.Next() {
		var l AdminLog
		if err := rows.Scan(&l.ID, &l.AdminID, &l.Username, &l.Action, &l.Detail, &l.IP, &l.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	return list, rows.Err()
}

// Categories
func (s *Store) ListCategories(visibleOnly bool) ([]*Category, error) {
	q := `SELECT c.id, c.legacy_id, c.parent_id, c.slug, c.name, c.en_name, c.model_type,
	             c.external_url, c.open_new_tab, c.cover_image, c.seo_title, c.seo_keywords,
	             c.seo_description, c.content, c.sort_order, c.is_visible, c.created_at, c.updated_at,
	             (SELECT COUNT(*) FROM articles a WHERE a.category_id = c.id) AS cnt
	      FROM categories c`
	if visibleOnly {
		q += " WHERE c.is_visible = 1"
	}
	q += " ORDER BY c.sort_order ASC, c.id ASC"
	rows, err := s.DB.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*Category
	for rows.Next() {
		c := &Category{}
		var ntab, vis int
		if err := rows.Scan(
			&c.ID, &c.LegacyID, &c.ParentID, &c.Slug, &c.Name, &c.EnName, &c.ModelType,
			&c.ExternalURL, &ntab, &c.CoverImage, &c.SEOTitle, &c.SEOKeywords,
			&c.SEODescription, &c.Content, &c.SortOrder, &vis, &c.CreatedAt, &c.UpdatedAt,
			&c.ArticleCount,
		); err != nil {
			return nil, err
		}
		c.OpenNewTab = ntab == 1
		c.IsVisible = vis == 1
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Store) GetNavTree() ([]*Category, error) {
	all, err := s.ListCategories(true)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*Category, len(all))
	for _, c := range all {
		byID[c.ID] = c
	}
	var roots []*Category
	for _, c := range all {
		if c.ParentID == 0 {
			roots = append(roots, c)
		} else if p, ok := byID[c.ParentID]; ok {
			p.Children = append(p.Children, c)
		}
	}
	return roots, nil
}

func (s *Store) GetCategoryBySlug(slug string) (*Category, error) {
	return s.scanCategory(s.DB.QueryRow(`SELECT id, legacy_id, parent_id, slug, name, en_name, model_type,
		external_url, open_new_tab, cover_image, seo_title, seo_keywords, seo_description, content,
		sort_order, is_visible, created_at, updated_at FROM categories WHERE slug = ?`, slug))
}

func (s *Store) GetCategoryByID(id int64) (*Category, error) {
	return s.scanCategory(s.DB.QueryRow(`SELECT id, legacy_id, parent_id, slug, name, en_name, model_type,
		external_url, open_new_tab, cover_image, seo_title, seo_keywords, seo_description, content,
		sort_order, is_visible, created_at, updated_at FROM categories WHERE id = ?`, id))
}

func (s *Store) GetCategoryByLegacyID(legacyID int64) (*Category, error) {
	return s.scanCategory(s.DB.QueryRow(`SELECT id, legacy_id, parent_id, slug, name, en_name, model_type,
		external_url, open_new_tab, cover_image, seo_title, seo_keywords, seo_description, content,
		sort_order, is_visible, created_at, updated_at FROM categories WHERE legacy_id = ? LIMIT 1`, legacyID))
}

func (s *Store) scanCategory(row *sql.Row) (*Category, error) {
	c := &Category{}
	var ntab, vis int
	err := row.Scan(
		&c.ID, &c.LegacyID, &c.ParentID, &c.Slug, &c.Name, &c.EnName, &c.ModelType,
		&c.ExternalURL, &ntab, &c.CoverImage, &c.SEOTitle, &c.SEOKeywords,
		&c.SEODescription, &c.Content, &c.SortOrder, &vis, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	c.OpenNewTab = ntab == 1
	c.IsVisible = vis == 1
	return c, nil
}

func (s *Store) GetChildCategories(parentID int64) ([]*Category, error) {
	rows, err := s.DB.Query(`SELECT id, legacy_id, parent_id, slug, name, en_name, model_type,
		external_url, open_new_tab, cover_image, seo_title, seo_keywords, seo_description, content,
		sort_order, is_visible, created_at, updated_at FROM categories WHERE parent_id = ? AND is_visible = 1 ORDER BY sort_order ASC, id ASC`, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*Category
	for rows.Next() {
		c := &Category{}
		var ntab, vis int
		if err := rows.Scan(
			&c.ID, &c.LegacyID, &c.ParentID, &c.Slug, &c.Name, &c.EnName, &c.ModelType,
			&c.ExternalURL, &ntab, &c.CoverImage, &c.SEOTitle, &c.SEOKeywords,
			&c.SEODescription, &c.Content, &c.SortOrder, &vis, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		c.OpenNewTab = ntab == 1
		c.IsVisible = vis == 1
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Store) SaveCategory(c *Category) error {
	now := time.Now().Unix()
	ntab, vis := 0, 0
	if c.OpenNewTab {
		ntab = 1
	}
	if c.IsVisible {
		vis = 1
	}
	if c.ID == 0 {
		res, err := s.DB.Exec(`INSERT INTO categories(parent_id, slug, name, en_name, model_type, external_url, open_new_tab,
			cover_image, seo_title, seo_keywords, seo_description, content, sort_order, is_visible, created_at, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			c.ParentID, c.Slug, c.Name, c.EnName, c.ModelType, c.ExternalURL, ntab,
			c.CoverImage, c.SEOTitle, c.SEOKeywords, c.SEODescription, c.Content, c.SortOrder, vis, now, now)
		if err != nil {
			return err
		}
		c.ID, _ = res.LastInsertId()
		return nil
	}
	_, err := s.DB.Exec(`UPDATE categories SET parent_id=?, slug=?, name=?, en_name=?, model_type=?, external_url=?, open_new_tab=?,
		cover_image=?, seo_title=?, seo_keywords=?, seo_description=?, content=?, sort_order=?, is_visible=?, updated_at=? WHERE id=?`,
		c.ParentID, c.Slug, c.Name, c.EnName, c.ModelType, c.ExternalURL, ntab,
		c.CoverImage, c.SEOTitle, c.SEOKeywords, c.SEODescription, c.Content, c.SortOrder, vis, now, c.ID)
	return err
}

func (s *Store) DeleteCategory(id int64) error {
	var cnt int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM articles WHERE category_id=?", id).Scan(&cnt); err != nil {
		return err
	}
	if cnt > 0 {
		return fmt.Errorf("该栏目下还有 %d 篇内容，请先转移或删除后再删除栏目", cnt)
	}
	_, err := s.DB.Exec("DELETE FROM categories WHERE id=?", id)
	return err
}

// Articles
func hydrateArticle(a *Article) {
	if a.GalleryJSON != "" && a.GalleryJSON != "[]" {
		_ = json.Unmarshal([]byte(a.GalleryJSON), &a.Gallery)
	}
	if a.AttachmentsJSON != "" && a.AttachmentsJSON != "[]" {
		_ = json.Unmarshal([]byte(a.AttachmentsJSON), &a.Attachments)
	}
}

func (s *Store) ListArticles(categoryID int64, status int, keyword string, page, pageSize int) ([]*Article, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 12
	}
	var conds []string
	var args []interface{}
	if categoryID > 0 {
		conds = append(conds, "a.category_id = ?")
		args = append(args, categoryID)
	}
	if status >= 0 {
		conds = append(conds, "a.status = ?")
		args = append(args, status)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		conds = append(conds, "(a.title LIKE ? OR a.summary LIKE ? OR a.content LIKE ?)")
		like := "%" + kw + "%"
		args = append(args, like, like, like)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	var total int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM articles a"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT a.id, a.legacy_aid, a.category_id, c.slug, c.name, c.model_type,
	             a.title, a.subtitle, a.summary, a.content, a.cover_image, a.gallery_json,
	             a.attachments_json, a.author, a.source, a.tags, a.seo_title, a.seo_keywords,
	             a.seo_description, a.views, a.is_featured, a.is_pinned, a.status,
	             a.published_at, a.created_at, a.updated_at
	      FROM articles a JOIN categories c ON a.category_id = c.id` + where +
		` ORDER BY a.is_pinned DESC, a.published_at DESC, a.id DESC LIMIT ? OFFSET ?`
	qArgs := append(args, pageSize, (page-1)*pageSize)
	rows, err := s.DB.Query(q, qArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var list []*Article
	for rows.Next() {
		a := &Article{}
		var feat, pin int
		if err := rows.Scan(
			&a.ID, &a.LegacyAID, &a.CategoryID, &a.CategorySlug, &a.CategoryName, &a.CategoryModel,
			&a.Title, &a.Subtitle, &a.Summary, &a.Content, &a.CoverImage, &a.GalleryJSON,
			&a.AttachmentsJSON, &a.Author, &a.Source, &a.Tags, &a.SEOTitle, &a.SEOKeywords,
			&a.SEODescription, &a.Views, &feat, &pin, &a.Status,
			&a.PublishedAt, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		a.IsFeatured = feat == 1
		a.IsPinned = pin == 1
		hydrateArticle(a)
		list = append(list, a)
	}
	return list, total, rows.Err()
}

func (s *Store) ListArticlesBySlug(slug string, limit int) ([]*Article, error) {
	cat, err := s.GetCategoryBySlug(slug)
	if err != nil {
		return nil, nil
	}
	list, _, err := s.ListArticles(cat.ID, 1, "", 1, limit)
	return list, err
}

func (s *Store) GetArticleByID(id int64) (*Article, error) {
	return s.scanArticle(s.DB.QueryRow(`SELECT a.id, a.legacy_aid, a.category_id, c.slug, c.name, c.model_type,
		a.title, a.subtitle, a.summary, a.content, a.cover_image, a.gallery_json,
		a.attachments_json, a.author, a.source, a.tags, a.seo_title, a.seo_keywords,
		a.seo_description, a.views, a.is_featured, a.is_pinned, a.status,
		a.published_at, a.created_at, a.updated_at
		FROM articles a JOIN categories c ON a.category_id = c.id WHERE a.id = ?`, id))
}

func (s *Store) GetArticleByLegacyAID(aid int64) (*Article, error) {
	return s.scanArticle(s.DB.QueryRow(`SELECT a.id, a.legacy_aid, a.category_id, c.slug, c.name, c.model_type,
		a.title, a.subtitle, a.summary, a.content, a.cover_image, a.gallery_json,
		a.attachments_json, a.author, a.source, a.tags, a.seo_title, a.seo_keywords,
		a.seo_description, a.views, a.is_featured, a.is_pinned, a.status,
		a.published_at, a.created_at, a.updated_at
		FROM articles a JOIN categories c ON a.category_id = c.id WHERE a.legacy_aid = ? LIMIT 1`, aid))
}

func (s *Store) scanArticle(row *sql.Row) (*Article, error) {
	a := &Article{}
	var feat, pin int
	err := row.Scan(
		&a.ID, &a.LegacyAID, &a.CategoryID, &a.CategorySlug, &a.CategoryName, &a.CategoryModel,
		&a.Title, &a.Subtitle, &a.Summary, &a.Content, &a.CoverImage, &a.GalleryJSON,
		&a.AttachmentsJSON, &a.Author, &a.Source, &a.Tags, &a.SEOTitle, &a.SEOKeywords,
		&a.SEODescription, &a.Views, &feat, &pin, &a.Status,
		&a.PublishedAt, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	a.IsFeatured = feat == 1
	a.IsPinned = pin == 1
	hydrateArticle(a)
	return a, nil
}

func (s *Store) IncrementViews(id int64) {
	_, _ = s.DB.Exec("UPDATE articles SET views = views + 1 WHERE id = ?", id)
}

func (s *Store) GetPrevNextArticle(categoryID, currentID, publishedAt int64) (prev *Article, next *Article) {
	p := &Article{}
	if err := s.DB.QueryRow(
		`SELECT id, title FROM articles WHERE category_id=? AND status=1 AND (published_at > ? OR (published_at = ? AND id > ?))
		 ORDER BY published_at ASC, id ASC LIMIT 1`, categoryID, publishedAt, publishedAt, currentID,
	).Scan(&p.ID, &p.Title); err == nil {
		prev = p
	}
	n := &Article{}
	if err := s.DB.QueryRow(
		`SELECT id, title FROM articles WHERE category_id=? AND status=1 AND (published_at < ? OR (published_at = ? AND id < ?))
		 ORDER BY published_at DESC, id DESC LIMIT 1`, categoryID, publishedAt, publishedAt, currentID,
	).Scan(&n.ID, &n.Title); err == nil {
		next = n
	}
	return
}

func (s *Store) SaveArticle(a *Article) error {
	now := time.Now().Unix()
	if a.PublishedAt == 0 {
		a.PublishedAt = now
	}
	if a.GalleryJSON == "" {
		a.GalleryJSON = "[]"
	}
	if a.AttachmentsJSON == "" {
		a.AttachmentsJSON = "[]"
	}
	feat, pin := 0, 0
	if a.IsFeatured {
		feat = 1
	}
	if a.IsPinned {
		pin = 1
	}
	if a.ID == 0 {
		res, err := s.DB.Exec(`INSERT INTO articles(category_id, title, subtitle, summary, content, cover_image,
			gallery_json, attachments_json, author, source, tags, seo_title, seo_keywords, seo_description,
			is_featured, is_pinned, status, published_at, created_at, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			a.CategoryID, a.Title, a.Subtitle, a.Summary, a.Content, a.CoverImage,
			a.GalleryJSON, a.AttachmentsJSON, a.Author, a.Source, a.Tags, a.SEOTitle, a.SEOKeywords, a.SEODescription,
			feat, pin, a.Status, a.PublishedAt, now, now)
		if err != nil {
			return err
		}
		a.ID, _ = res.LastInsertId()
		return nil
	}
	_, err := s.DB.Exec(`UPDATE articles SET category_id=?, title=?, subtitle=?, summary=?, content=?, cover_image=?,
		gallery_json=?, attachments_json=?, author=?, source=?, tags=?, seo_title=?, seo_keywords=?, seo_description=?,
		is_featured=?, is_pinned=?, status=?, published_at=?, updated_at=? WHERE id=?`,
		a.CategoryID, a.Title, a.Subtitle, a.Summary, a.Content, a.CoverImage,
		a.GalleryJSON, a.AttachmentsJSON, a.Author, a.Source, a.Tags, a.SEOTitle, a.SEOKeywords, a.SEODescription,
		feat, pin, a.Status, a.PublishedAt, now, a.ID)
	return err
}

func (s *Store) DeleteArticle(id int64) error {
	_, err := s.DB.Exec("DELETE FROM articles WHERE id=?", id)
	return err
}

func (s *Store) ToggleArticleStatus(id int64) error {
	_, err := s.DB.Exec("UPDATE articles SET status = CASE WHEN status = 1 THEN 0 ELSE 1 END, updated_at = ? WHERE id = ?", time.Now().Unix(), id)
	return err
}

func (s *Store) ListAllPublishedForSitemap() ([]*Article, error) {
	rows, err := s.DB.Query("SELECT id, updated_at, published_at FROM articles WHERE status=1 ORDER BY published_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*Article
	for rows.Next() {
		a := &Article{}
		if err := rows.Scan(&a.ID, &a.UpdatedAt, &a.PublishedAt); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// Banners
func (s *Store) ListBanners(activeOnly bool) ([]Banner, error) {
	q := "SELECT id, title, subtitle, image_url, link_url, sort_order, is_active, created_at FROM banners"
	if activeOnly {
		q += " WHERE is_active = 1"
	}
	q += " ORDER BY sort_order ASC, id ASC"
	rows, err := s.DB.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Banner
	for rows.Next() {
		var b Banner
		var act int
		if err := rows.Scan(&b.ID, &b.Title, &b.Subtitle, &b.ImageURL, &b.LinkURL, &b.SortOrder, &act, &b.CreatedAt); err != nil {
			return nil, err
		}
		b.IsActive = act == 1
		list = append(list, b)
	}
	return list, rows.Err()
}

func (s *Store) SaveBanner(b *Banner) error {
	act := 0
	if b.IsActive {
		act = 1
	}
	if b.ID == 0 {
		res, err := s.DB.Exec("INSERT INTO banners(title, subtitle, image_url, link_url, sort_order, is_active, created_at) VALUES(?,?,?,?,?,?,?)",
			b.Title, b.Subtitle, b.ImageURL, b.LinkURL, b.SortOrder, act, time.Now().Unix())
		if err != nil {
			return err
		}
		b.ID, _ = res.LastInsertId()
		return nil
	}
	_, err := s.DB.Exec("UPDATE banners SET title=?, subtitle=?, image_url=?, link_url=?, sort_order=?, is_active=? WHERE id=?",
		b.Title, b.Subtitle, b.ImageURL, b.LinkURL, b.SortOrder, act, b.ID)
	return err
}

func (s *Store) DeleteBanner(id int64) error {
	_, err := s.DB.Exec("DELETE FROM banners WHERE id=?", id)
	return err
}

// Guestbook
func (s *Store) AddGuestbook(g *GuestbookEntry) error {
	res, err := s.DB.Exec(
		"INSERT INTO guestbook(name, phone, email, company, message, ip, status, created_at) VALUES(?,?,?,?,?,?,0,?)",
		g.Name, g.Phone, g.Email, g.Company, g.Message, g.IP, time.Now().Unix(),
	)
	if err != nil {
		return err
	}
	g.ID, _ = res.LastInsertId()
	return nil
}

func (s *Store) ListGuestbook(limit int) ([]GuestbookEntry, error) {
	q := "SELECT id, name, phone, email, company, message, ip, status, admin_note, created_at FROM guestbook ORDER BY id DESC"
	var rows *sql.Rows
	var err error
	if limit > 0 {
		rows, err = s.DB.Query(q+" LIMIT ?", limit)
	} else {
		rows, err = s.DB.Query(q)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []GuestbookEntry
	for rows.Next() {
		var g GuestbookEntry
		if err := rows.Scan(&g.ID, &g.Name, &g.Phone, &g.Email, &g.Company, &g.Message, &g.IP, &g.Status, &g.AdminNote, &g.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, g)
	}
	return list, rows.Err()
}

func (s *Store) UpdateGuestbook(id int64, status int, note string) error {
	_, err := s.DB.Exec("UPDATE guestbook SET status=?, admin_note=? WHERE id=?", status, note, id)
	return err
}

func (s *Store) DeleteGuestbook(id int64) error {
	_, err := s.DB.Exec("DELETE FROM guestbook WHERE id=?", id)
	return err
}

// Links
func (s *Store) ListLinks(activeOnly bool) ([]Link, error) {
	q := "SELECT id, title, url, sort_order, is_active, created_at FROM links"
	if activeOnly {
		q += " WHERE is_active = 1"
	}
	q += " ORDER BY sort_order ASC, id ASC"
	rows, err := s.DB.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Link
	for rows.Next() {
		var l Link
		var act int
		if err := rows.Scan(&l.ID, &l.Title, &l.URL, &l.SortOrder, &act, &l.CreatedAt); err != nil {
			return nil, err
		}
		l.IsActive = act == 1
		list = append(list, l)
	}
	return list, rows.Err()
}

func (s *Store) SaveLink(l *Link) error {
	act := 0
	if l.IsActive {
		act = 1
	}
	if l.ID == 0 {
		res, err := s.DB.Exec("INSERT INTO links(title, url, sort_order, is_active, created_at) VALUES(?,?,?,?,?)",
			l.Title, l.URL, l.SortOrder, act, time.Now().Unix())
		if err != nil {
			return err
		}
		l.ID, _ = res.LastInsertId()
		return nil
	}
	_, err := s.DB.Exec("UPDATE links SET title=?, url=?, sort_order=?, is_active=? WHERE id=?",
		l.Title, l.URL, l.SortOrder, act, l.ID)
	return err
}

func (s *Store) DeleteLink(id int64) error {
	_, err := s.DB.Exec("DELETE FROM links WHERE id=?", id)
	return err
}

// Media
func (s *Store) AddMedia(m *MediaFile) error {
	res, err := s.DB.Exec(
		"INSERT OR REPLACE INTO media(filename, original_name, url, mime_type, file_size, created_at) VALUES(?,?,?,?,?,?)",
		m.Filename, m.OriginalName, m.URL, m.MimeType, m.FileSize, time.Now().Unix(),
	)
	if err != nil {
		return err
	}
	m.ID, _ = res.LastInsertId()
	return nil
}

func (s *Store) ListMedia(filter string, page, pageSize int) ([]MediaFile, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 36
	}
	where := ""
	var args []interface{}
	if filter == "image" {
		where = " WHERE mime_type LIKE 'image/%'"
	} else if filter == "doc" {
		where = " WHERE mime_type NOT LIKE 'image/%'"
	}
	var total int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM media"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.Query(
		"SELECT id, filename, original_name, url, mime_type, file_size, created_at FROM media"+where+" ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?",
		append(args, pageSize, (page-1)*pageSize)...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var list []MediaFile
	for rows.Next() {
		var m MediaFile
		if err := rows.Scan(&m.ID, &m.Filename, &m.OriginalName, &m.URL, &m.MimeType, &m.FileSize, &m.CreatedAt); err != nil {
			return nil, 0, err
		}
		list = append(list, m)
	}
	return list, total, rows.Err()
}

func (s *Store) GetMediaByID(id int64) (*MediaFile, error) {
	var m MediaFile
	err := s.DB.QueryRow("SELECT id, filename, original_name, url, mime_type, file_size, created_at FROM media WHERE id=?", id).
		Scan(&m.ID, &m.Filename, &m.OriginalName, &m.URL, &m.MimeType, &m.FileSize, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) DeleteMedia(id int64) error {
	_, err := s.DB.Exec("DELETE FROM media WHERE id=?", id)
	return err
}

func (s *Store) GetDashboardStats() (DashboardStats, error) {
	var st DashboardStats
	_ = s.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(CASE WHEN status=1 THEN 1 ELSE 0 END),0), COALESCE(SUM(views),0) FROM articles").
		Scan(&st.ArticleCount, &st.PublishedCount, &st.TotalViews)
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM categories").Scan(&st.CategoryCount)
	_ = s.DB.QueryRow("SELECT COUNT(*), COALESCE(SUM(CASE WHEN status=0 THEN 1 ELSE 0 END),0) FROM guestbook").
		Scan(&st.GuestbookCount, &st.UnreadGuestbook)
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM media").Scan(&st.MediaCount)
	return st, nil
}
