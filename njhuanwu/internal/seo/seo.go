package seo

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"njhuanwu-web/internal/db"
)

// LegacySlugMap maps legacy EyouCMS directory slugs to modern clean slugs for 301 SEO redirects.
var LegacySlugMap = map[string]string{
	"guanyuwomen":     "/about",
	"gongsijianjie":   "/company-profile",
	"qiyewenhua":      "/culture",
	"jiaruwomen":      "/careers",
	"xiaoshouwangluo": "/network",
	"chanpinzhongxin": "/products",
	"serservice":      "/services",
	"xinwendongtai":   "/news",
	"rongyuzizhi":     "/honors",
	"rongyuzizhi656":  "/honors",
	"rongyu":          "/honors",
	"lianxiwomen":     "/contact",
	"lianxi":          "/contact",
	"zaixianliuyan":   "/contact#inquiry",
	"falufagui":       "/laws",
	"hgzs":            "/knowledge",
}

func HandleLegacyQuery(w http.ResponseWriter, r *http.Request, store *db.Store) bool {
	if r.URL.Path != "/index.php" && r.URL.Path != "/index4.html" {
		return false
	}
	if r.URL.Path == "/index4.html" {
		http.Redirect(w, r, "/news", http.StatusMovedPermanently)
		return true
	}
	q := r.URL.Query()
	if aidStr := q.Get("aid"); aidStr != "" {
		if aid, err := strconv.ParseInt(aidStr, 10, 64); err == nil {
			if art, err := store.GetArticleByLegacyAID(aid); err == nil {
				http.Redirect(w, r, fmt.Sprintf("/article/%d.html", art.ID), http.StatusMovedPermanently)
				return true
			}
		}
	}
	if tidStr := q.Get("tid"); tidStr != "" {
		if tid, err := strconv.ParseInt(tidStr, 10, 64); err == nil {
			if cat, err := store.GetCategoryByLegacyID(tid); err == nil {
				http.Redirect(w, r, "/"+cat.Slug, http.StatusMovedPermanently)
				return true
			}
		}
	}
	http.Redirect(w, r, "/", http.StatusMovedPermanently)
	return true
}

func BuildSitemapXML(baseURL string, store *db.Store) (string, error) {
	baseURL = strings.TrimRight(baseURL, "/")
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	sb.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")

	today := time.Now().Format("2006-01-02")
	sb.WriteString(fmt.Sprintf("  <url><loc>%s/</loc><lastmod>%s</lastmod><changefreq>daily</changefreq><priority>1.0</priority></url>\n", baseURL, today))

	cats, _ := store.ListCategories(true)
	for _, c := range cats {
		if c.ModelType == "external" {
			continue
		}
		lm := today
		if c.UpdatedAt > 0 {
			lm = time.Unix(c.UpdatedAt, 0).Format("2006-01-02")
		}
		sb.WriteString(fmt.Sprintf("  <url><loc>%s/%s</loc><lastmod>%s</lastmod><changefreq>weekly</changefreq><priority>0.8</priority></url>\n", baseURL, c.Slug, lm))
	}

	arts, _ := store.ListAllPublishedForSitemap()
	for _, a := range arts {
		ts := a.UpdatedAt
		if ts == 0 {
			ts = a.PublishedAt
		}
		lm := today
		if ts > 0 {
			lm = time.Unix(ts, 0).Format("2006-01-02")
		}
		sb.WriteString(fmt.Sprintf("  <url><loc>%s/article/%d.html</loc><lastmod>%s</lastmod><changefreq>monthly</changefreq><priority>0.7</priority></url>\n", baseURL, a.ID, lm))
	}
	sb.WriteString("</urlset>\n")
	return sb.String(), nil
}

func BuildSitemapTXT(baseURL string, store *db.Store) string {
	baseURL = strings.TrimRight(baseURL, "/")
	var lines []string
	lines = append(lines, baseURL+"/")
	cats, _ := store.ListCategories(true)
	for _, c := range cats {
		if c.ModelType != "external" {
			lines = append(lines, fmt.Sprintf("%s/%s", baseURL, c.Slug))
		}
	}
	arts, _ := store.ListAllPublishedForSitemap()
	for _, a := range arts {
		lines = append(lines, fmt.Sprintf("%s/article/%d.html", baseURL, a.ID))
	}
	return strings.Join(lines, "\n") + "\n"
}

func BuildRobotsTXT(baseURL string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	return fmt.Sprintf(`User-agent: *
Allow: /
Disallow: /admin
Disallow: /api/

Sitemap: %s/sitemap.xml
`, baseURL)
}

func OrgJSONLD(settings map[string]string, baseURL string) template.JS {
	baseURL = strings.TrimRight(baseURL, "/")
	logo := settings["site_logo"]
	if logo != "" && !strings.HasPrefix(logo, "http") {
		logo = baseURL + logo
	}
	obj := map[string]interface{}{
		"@context":    "https://schema.org",
		"@type":       "Organization",
		"name":        settings["site_name"],
		"url":         baseURL + "/",
		"logo":        logo,
		"description": settings["seo_description"],
		"email":       settings["contact_email"],
		"telephone":   settings["contact_phone"],
		"address": map[string]interface{}{
			"@type":           "PostalAddress",
			"streetAddress":   settings["contact_address"],
			"addressLocality": "南京市",
			"addressRegion":   "江苏省",
			"addressCountry":  "CN",
		},
	}
	b, _ := json.Marshal(obj)
	return template.JS(b)
}

func ArticleJSONLD(art *db.Article, settings map[string]string, baseURL string, hasCover bool) template.JS {
	baseURL = strings.TrimRight(baseURL, "/")
	img := art.CoverImage
	if img != "" && !strings.HasPrefix(img, "http") {
		img = baseURL + img
	}
	obj := map[string]interface{}{
		"@context":         "https://schema.org",
		"@type":            "NewsArticle",
		"headline":         art.Title,
		"description":      art.Summary,
		"datePublished":    time.Unix(art.PublishedAt, 0).Format(time.RFC3339),
		"dateModified":     time.Unix(art.UpdatedAt, 0).Format(time.RFC3339),
		"mainEntityOfPage": fmt.Sprintf("%s/article/%d.html", baseURL, art.ID),
		"author": map[string]interface{}{
			"@type": "Organization",
			"name":  settings["site_name"],
		},
		"publisher": map[string]interface{}{
			"@type": "Organization",
			"name":  settings["site_name"],
		},
	}
	if hasCover && img != "" {
		obj["image"] = []string{img}
	}
	b, _ := json.Marshal(obj)
	return template.JS(b)
}
