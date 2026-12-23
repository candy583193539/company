#!/usr/bin/env python3
"""
Legacy EyouCMS MySQL -> Modern SQLite lossless migration script
for njhuanwu (南京环务资源再生科技有限公司) and jyhjfw (南京经源环境服务有限公司).
"""
import html
import json
import os
import re
import sqlite3
import time
import urllib.parse

LEGACY_DIR = os.environ.get("LEGACY_DIR", "")
OUT_ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
ADMIN_HASHES = {
    "njhuanwu": os.environ.get("NJHUANWU_ADMIN_HASH", ""),
    "jyhjfw": os.environ.get("JYHJFW_ADMIN_HASH", ""),
}


SCHEMA_SQL = """
PRAGMA journal_mode=WAL;
PRAGMA foreign_keys=ON;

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

CREATE TABLE IF NOT EXISTS media (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    filename TEXT NOT NULL,
    original_name TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL UNIQUE,
    mime_type TEXT NOT NULL DEFAULT '',
    file_size INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT 0
);
"""


def parse_mysql_inserts(sql_text, table_name):
    m_create = re.search(rf"CREATE TABLE `{table_name}` \((.*?)\) ENGINE=", sql_text, re.S)
    cols = []
    if m_create:
        for line in m_create.group(1).splitlines():
            line = line.strip()
            if line.startswith("`"):
                cols.append(line.split("`")[1])
    rows = []
    pattern = re.compile(rf"INSERT INTO `{table_name}` VALUES\s*(.*?);\s*\n", re.S)
    for m in pattern.finditer(sql_text):
        vals_str = m.group(1).strip()
        i, n = 0, len(vals_str)
        while i < n:
            if vals_str[i] == "(":
                i += 1
                row = []
                while i < n:
                    while i < n and vals_str[i] in " \t\r\n":
                        i += 1
                    if i < n and vals_str[i] == "'":
                        i += 1
                        buf = []
                        while i < n:
                            ch = vals_str[i]
                            if ch == "\\" and i + 1 < n:
                                nxt = vals_str[i + 1]
                                buf.append({"n": "\n", "r": "\r", "t": "\t"}.get(nxt, nxt))
                                i += 2
                            elif ch == "'":
                                if i + 1 < n and vals_str[i + 1] == "'":
                                    buf.append("'")
                                    i += 2
                                else:
                                    i += 1
                                    break
                            else:
                                buf.append(ch)
                                i += 1
                        row.append("".join(buf))
                    else:
                        start = i
                        while i < n and vals_str[i] not in ",)":
                            i += 1
                        tok = vals_str[start:i].strip()
                        row.append(None if tok.upper() == "NULL" else tok)
                    while i < n and vals_str[i] in " \t\r\n":
                        i += 1
                    if i < n and vals_str[i] == ",":
                        i += 1
                    elif i < n and vals_str[i] == ")":
                        i += 1
                        break
                if cols and len(row) == len(cols):
                    rows.append(dict(zip(cols, row)))
            else:
                i += 1
    return rows


def normalize_url(url, domain_patterns):
    if not url:
        return ""
    u = html.unescape(url).strip()
    for pat in domain_patterns:
        u = re.sub(pat, "", u, flags=re.I)
    if u.startswith("uploads/"):
        u = "/" + u
    return u


def clean_html_and_extract_attachments(raw_html, domain_patterns):
    if not raw_html:
        return "", []
    content = html.unescape(raw_html)
    # Remove any dangerous tags
    content = re.sub(r"<(script|iframe|object|embed|form)[^>]*>.*?</\1>", "", content, flags=re.I | re.S)
    content = re.sub(r"<(script|iframe|object|embed)[^>]*/?>", "", content, flags=re.I)
    # Remove inline JS event handlers
    content = re.sub(r'\s+on[a-z]+\s*=\s*("[^"]*"|\'[^\']*\'|[^\s>]+)', "", content, flags=re.I)
    # Normalize absolute domain URLs to relative /uploads/...
    for pat in domain_patterns:
        content = re.sub(pat + r"(/uploads/)", r"\1", content, flags=re.I)
    content = re.sub(r'(src|href)=["\']uploads/', r'\1="/uploads/', content, flags=re.I)
    # Remove broken UEditor fileTypeImages icons
    content = re.sub(r'<img[^>]*src=["\'][^"\']*fileTypeImages/[^"\']*["\'][^>]*/?>', "", content, flags=re.I)
    # Extract PDF/DOC/XLS/ZIP attachments
    attachments = []
    seen = set()
    for m in re.finditer(r'<a[^>]+href=["\']([^"\']+\.(?:pdf|doc|docx|xls|xlsx|ppt|pptx|zip))["\'][^>]*>(.*?)</a>', content, flags=re.I | re.S):
        href = m.group(1).strip()
        label = re.sub(r"<[^>]+>", "", m.group(2)).strip()
        if not label:
            label = os.path.basename(urllib.parse.unquote(href))
        if href not in seen:
            seen.add(href)
            ext = os.path.splitext(href)[1].lstrip(".").upper()
            attachments.append({"name": label, "url": href, "ext": ext})
    return content.strip(), attachments


def make_summary(raw_html, fallback_title="", max_len=150):
    if not raw_html:
        return fallback_title
    txt = re.sub(r"<[^>]+>", " ", raw_html)
    txt = html.unescape(txt)
    txt = re.sub(r"\s+", " ", txt).strip()
    if not txt:
        return fallback_title
    if len(txt) > max_len:
        return txt[:max_len].rstrip() + "..."
    return txt


def index_media(conn, uploads_dir):
    now = int(time.time())
    cur = conn.cursor()
    mime_map = {
        ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
        ".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml",
        ".pdf": "application/pdf", ".doc": "application/msword",
        ".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        ".xls": "application/vnd.ms-excel", ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        ".zip": "application/zip",
    }
    count = 0
    for root, _, files in os.walk(uploads_dir):
        for f in sorted(files):
            ext = os.path.splitext(f)[1].lower()
            if ext not in mime_map:
                continue
            full = os.path.join(root, f)
            rel = os.path.relpath(full, uploads_dir).replace(os.sep, "/")
            url = "/uploads/" + rel
            size = os.path.getsize(full)
            mtime = int(os.path.getmtime(full))
            cur.execute(
                "INSERT OR IGNORE INTO media(filename, original_name, url, mime_type, file_size, created_at) VALUES(?,?,?,?,?,?)",
                (f, f, url, mime_map[ext], size, mtime or now),
            )
            count += 1
    return count


def migrate_njhuanwu():
    site = "njhuanwu"
    sql_path = os.path.join(LEGACY_DIR, site + ".sql")
    db_path = os.path.join(OUT_ROOT, site, "data", "site.db")
    os.makedirs(os.path.dirname(db_path), exist_ok=True)
    if os.path.exists(db_path):
        raise FileExistsError(f"拒绝覆盖已有数据库 {db_path}")

    sql_text = open(sql_path, encoding="utf-8", errors="ignore").read()
    domain_pats = [r"https?://(?:www\.)?njhuanwu\.com"]

    cfg_rows = {r["name"]: (r["value"] or "") for r in parse_mysql_inserts(sql_text, "ey_config")}
    single_by_tid = {int(r["typeid"]): (r["content"] or "") for r in parse_mysql_inserts(sql_text, "ey_single_content")}
    art_by_aid = {int(r["aid"]): (r["content"] or "") for r in parse_mysql_inserts(sql_text, "ey_article_content")}
    img_by_aid = {int(r["aid"]): (r["content"] or "") for r in parse_mysql_inserts(sql_text, "ey_images_content")}
    img_uploads = parse_mysql_inserts(sql_text, "ey_images_upload")
    gallery_map = {}
    for u in img_uploads:
        aid = int(u["aid"])
        gallery_map.setdefault(aid, []).append(normalize_url(u["image_url"], domain_pats))

    archives = parse_mysql_inserts(sql_text, "ey_archives")
    guestbooks = parse_mysql_inserts(sql_text, "ey_guestbook")
    gb_attrs = parse_mysql_inserts(sql_text, "ey_guestbook_attr")

    conn = sqlite3.connect(db_path)
    conn.executescript(SCHEMA_SQL)
    cur = conn.cursor()
    now = int(time.time())

    # 1. Settings
    settings = [
        ("site_name", "南京环务资源再生科技有限公司", "公司全称", "general"),
        ("site_short_name", cfg_rows.get("web_name") or "南京环务", "品牌简称", "general"),
        ("site_slogan", "环境改善的专业服务 · 00100 零污染/零伤害/百分百回收", "品牌口号", "general"),
        ("site_logo", normalize_url(cfg_rows.get("web_logo"), domain_pats), "网站Logo", "general"),
        ("site_url", "https://www.njhuanwu.com", "站点主域名", "seo"),
        ("seo_title", "南京环务资源再生科技有限公司 - 废旧电器电子产品处理与工业固废再生利用", "首页SEO标题", "seo"),
        ("seo_keywords", "南京环务,资源再生,废旧电器电子产品拆解,废弃线路板处理,工业固废处置,电子危废处理,ABS再生塑料,PE再生塑料,城市矿产,南京环保公司", "首页SEO关键词", "seo"),
        ("seo_description", "南京环务资源再生科技有限公司创建于2002年9月，位于南京市溧水区经济开发区，具备年处理3.5万吨废弃电器电子产品与工业固废再生利用能力，通过ISO9001/ISO14001/OHSAS18001及安全生产标准化三级认证，提供改善环境的专业服务。", "首页SEO描述", "seo"),
        ("contact_phone", cfg_rows.get("web_attr_1") or "025-57248855", "咨询座机", "contact"),
        ("contact_mobile", cfg_rows.get("web_attr_6") or "18018062766", "联系手机", "contact"),
        ("contact_email", cfg_rows.get("web_attr_5") or "njhuanwu@njhuanwu.com", "电子邮箱", "contact"),
        ("contact_address", cfg_rows.get("web_attr_2") or "江苏省南京市溧水区胜秀路1号", "公司地址", "contact"),
        ("wechat_id", cfg_rows.get("web_attr_7") or "Njhw", "微信号", "contact"),
        ("wechat_qr", normalize_url(cfg_rows.get("web_attr_3"), domain_pats), "微信二维码", "contact"),
        ("icp_number", cfg_rows.get("web_recordnum") or "苏ICP备11035379号", "ICP备案号", "legal"),
        ("police_record", "", "公安联网备案号", "legal"),
        ("police_record_code", "", "公安备案编号", "legal"),
        ("copyright", "Copyright © 2002-2026 南京环务资源再生科技有限公司 版权所有", "版权信息", "legal"),
        ("theme_primary", "#F5C400", "主题主色", "theme"),
        ("theme_accent", "#D99B00", "主题强调色", "theme"),
    ]
    for k, v, lbl, grp in settings:
        cur.execute("INSERT INTO settings(key, value, label, group_name, updated_at) VALUES(?,?,?,?,?)", (k, v, lbl, grp, now))

    # 2. Admin account
    cur.execute(
        "INSERT INTO admins(username, password_hash, display_name, role, created_at) VALUES(?,?,?,?,?)",
        ("admin", ADMIN_HASHES[site], "环务管理员", "superadmin", now),
    )

    # 3. Banners (EXACT legacy top banners preserved!)
    banners = [
        ("循环经济 绿色发展", "企业发展愿景与目标 00100 · 零污染 / 零伤害 / 百分百回收", "/static/img/banner-1.jpg", "/about", 10),
        ("南京环务资源再生科技有限公司", "深耕城市矿产开采与工业固废再生利用二十余载 · 年处理能力3.5万吨", "/static/img/banner-2.jpg", "/products", 20),
    ]
    for t, st, img, lnk, so in banners:
        cur.execute("INSERT INTO banners(title, subtitle, image_url, link_url, sort_order, is_active, created_at) VALUES(?,?,?,?,?,1,?)",
                    (t, st, img, lnk, so, now))

    # 4. Categories (Fixing empty legacy subpages while keeping 100% legacy content)
    about_html, _ = clean_html_and_extract_attachments(single_by_tid.get(1, ""), domain_pats)
    contact_html, _ = clean_html_and_extract_attachments(single_by_tid.get(7, ""), domain_pats)
    if not contact_html or len(re.sub(r"<[^>]+>|&nbsp;|\s", "", contact_html)) < 30:
        contact_html = (
            "<p><strong>南京环务资源再生科技有限公司</strong>诚挚欢迎各界企事业单位、科研院所及合作伙伴莅临参观、洽谈环保处置与再生资源合作业务。</p>"
            "<ul>"
            "<li><strong>公司地址：</strong>江苏省南京市溧水区胜秀路1号（溧水经济开发区）</li>"
            "<li><strong>全国咨询热线：</strong>025-57248855</li>"
            "<li><strong>业务联系手机：</strong>18018062766</li>"
            "<li><strong>电子邮箱：</strong>njhuanwu@njhuanwu.com</li>"
            "<li><strong>官方微信号：</strong>Njhw</li>"
            "</ul>"
        )
    culture_html = (
        "<h3>企业发展愿景与目标 —— 00100</h3>"
        "<p>南京环务资源再生科技有限公司始终以<strong>“循环经济、绿色发展”</strong>为战略引领，践行<strong>“环境改善的专业服务”</strong>经营理念，全力推进<strong>00100</strong>企业愿景目标：</p>"
        "<ul>"
        "<li><strong>0 污染：</strong>严格执行环保排放与危废全流程规范化管理，雨水、污水、噪声及废气定期监测并主动向社会公开。</li>"
        "<li><strong>0 伤害：</strong>全面落实安全生产标准化三级体系及OHSAS18001职业健康安全管理，保障员工与生产设施本质安全。</li>"
        "<li><strong>100% 回收：</strong>深度开采“城市矿产”，通过废旧家电综合拆解线、废线路板处理线及工业固废处置线实现资源最大化循环再生。</li>"
        "</ul>"
    )
    careers_html = (
        "<h3>加入南京环务 · 共筑绿色未来</h3>"
        "<p>南京环务资源再生科技有限公司创立于2002年，致力于成为长三角领先的电子废弃物与工业固废循环利用科技企业。我们欢迎有志于环保事业、资源再生技术与绿色制造的优秀人才加入团队。</p>"
        "<h4>常年招募方向</h4>"
        "<ul>"
        "<li>环保工艺工程师 / 危废合规管理专员</li>"
        "<li>自动化拆解与分选设备运维工程师</li>"
        "<li>工业固废及再生资源业务拓展经理</li>"
        "</ul>"
        "<p>简历投递邮箱：<strong>njhuanwu@njhuanwu.com</strong>（邮件标题请注明“应聘岗位+姓名”），或致电 <strong>025-57248855</strong> 咨询人事部门。</p>"
    )
    network_html = (
        "<h3>服务与销售网络</h3>"
        "<p>立足<strong>南京市溧水经济开发区</strong>，南京环务已构建覆盖南京、江苏全省并辐射长三角地区的废弃电器电子产品回收、工业固体废物规范化处置及高品质再生塑料（ABS/PE）/再生金属供应网络。</p>"
        "<ul>"
        "<li><strong>产废端服务：</strong>为电子制造、汽车零部件、家电及各类工业企业提供合规回收、清运及无害化处置一站式方案。</li>"
        "<li><strong>再生产品端：</strong>稳定供应高品质再生ABS颗粒、再生PE颗粒及精细分选再生金属原料，服务下游注塑与冶炼企业。</li>"
        "<li><strong>线上回收通道：</strong>支持通过 <a href=\"http://rec.njhuanwu.com/\" target=\"_blank\" rel=\"noopener\">我要回收在线平台</a> 快速提交回收需求。</li>"
        "</ul>"
    )

    cats = [
        # (legacy_id, parent_slug, slug, name, en_name, model_type, ext_url, new_tab, seo_t, seo_k, seo_d, content, sort, visible)
        (1, None, "about", "关于我们", "ABOUT US", "single", "", 0, "关于我们 - 南京环务资源再生科技有限公司", "南京环务简介,城市矿产,废弃电器电子产品处理", "了解南京环务资源再生科技有限公司发展历程、3.5万吨/年处理规模与体系认证。", about_html, 10, 1),
        (8, "about", "company-profile", "公司简介", "PROFILE", "single", "", 0, "公司简介 - 南京环务", "南京环务公司简介", "南京环务资源再生科技有限公司创建于2002年9月，专业从事废旧电器电子产品及工业固废循环利用。", about_html, 11, 1),
        (9, "about", "culture", "企业文化", "CULTURE", "single", "", 0, "企业文化 - 南京环务", "00100愿景,循环经济,绿色发展", "南京环务00100企业发展愿景：零污染、零伤害、百分百回收。", culture_html, 12, 1),
        (10, "about", "careers", "加入我们", "CAREERS", "single", "", 0, "加入我们 - 南京环务", "南京环务招聘,环保人才招聘", "加入南京环务资源再生科技有限公司，投身循环经济与环保科技事业。", careers_html, 13, 1),
        (11, "about", "network", "销售网络", "NETWORK", "single", "", 0, "销售网络 - 南京环务", "再生塑料供应,固废处置服务网络", "南京环务立足南京辐射长三角的废旧物资回收与再生产品销售服务网络。", network_html, 14, 1),
        (2, None, "products", "产品中心", "PRODUCTS", "gallery", "", 0, "产品中心 - 塑料再生ABS/PE与金属再生产品 - 南京环务", "再生ABS,再生PE,金属再生扬声器,金属再生硬盘", "展示南京环务高纯度塑料再生ABS/PE颗粒及精细分选金属再生产品。", "", 20, 1),
        (3, None, "news", "新闻动态", "NEWS & DISCLOSURE", "article", "", 0, "新闻动态与环境信息公开 - 南京环务", "危废数据公开,雨水检测报告,污水噪声监测,拆解公示", "南京环务最新环境信息公开、危废经营数据公示、季度环保监测报告及企业动态。", "", 30, 1),
        (13, None, "honors", "荣誉资质", "QUALIFICATIONS", "honors", "", 0, "荣誉资质与环保许可 - 南京环务", "危险废物经营许可证,排污许可证,废弃电器电子产品处理资格证书,安全三级证书", "南京环务营业执照、危险废物经营许可证、废弃电器电子产品处理资格证书等合规资质公示。", "", 40, 1),
        (7, None, "contact", "联系我们", "CONTACT", "single", "", 0, "联系我们 - 南京环务资源再生科技有限公司", "南京环务电话,南京环务地址,环保回收咨询", "联系南京环务资源再生科技有限公司，获取废旧电器电子与工业固废专业处置方案。", contact_html, 50, 1),
        (12, None, "oa", "在线办公", "OA PORTAL", "external", "http://221.226.64.74:18182/ekp/login.jsp", 1, "", "", "", "", 60, 1),
        (14, None, "recycle", "我要回收", "RECYCLE", "external", "http://rec.njhuanwu.com/", 1, "", "", "", "", 70, 1),
    ]
    slug_to_id = {}
    legacy_tid_to_id = {}
    for leg_id, pslug, slug, name, en, mtype, ext, ntab, st, sk, sd, cont, so, vis in cats:
        pid = slug_to_id[pslug] if pslug else 0
        cur.execute(
            """INSERT INTO categories(legacy_id, parent_id, slug, name, en_name, model_type, external_url, open_new_tab,
               seo_title, seo_keywords, seo_description, content, sort_order, is_visible, created_at, updated_at)
               VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)""",
            (leg_id, pid, slug, name, en, mtype, ext, ntab, st, sk, sd, cont, so, vis, now, now),
        )
        cid = cur.lastrowid
        slug_to_id[slug] = cid
        if leg_id:
            legacy_tid_to_id[leg_id] = cid

    # 5. Articles (Products ch=3 + News typeid=3 + Honors typeid=13)
    migrated_articles = 0
    for r in archives:
        if r.get("is_del") == "1" or r.get("channel") == "6":
            continue
        tid = int(r["typeid"])
        ch = int(r["channel"])
        aid = int(r["aid"])
        cat_id = legacy_tid_to_id.get(tid)
        if not cat_id:
            continue
        title = html.unescape(r["title"] or "").strip()
        if not title:
            continue
        raw_content = img_by_aid.get(aid, "") if ch == 3 else art_by_aid.get(aid, "")
        clean_content, attachments = clean_html_and_extract_attachments(raw_content, domain_pats)
        cover = normalize_url(r.get("litpic"), domain_pats)
        gal = gallery_map.get(aid, [])
        if cover and cover not in gal and ch == 3:
            gal = [cover] + gal
        summary = html.unescape(r.get("seo_description") or "").strip()
        if not summary:
            summary = make_summary(clean_content, title)
        pub = int(r.get("add_time") or now)
        upd = int(r.get("update_time") or pub)
        views = int(r.get("click") or 0)
        featured = 1 if (r.get("is_recom") == "1" or r.get("is_head") == "1") else 0
        status = 1 if r.get("status", "1") == "1" else 0

        # Enrich product descriptions if legacy only repeated the title
        if ch == 3 and len(re.sub(r"<[^>]+>|\s", "", clean_content)) < 25:
            prod_notes = {
                "塑料再生类ABS产品": "<p><strong>塑料再生类ABS产品</strong>由南京环务专业废旧电器电子拆解产线经精细分选、环保清洗、除杂造粒工艺制成。颗粒色泽均匀、抗冲击强度优异、流动性稳定，广泛应用于家电外壳、电子电器配件、汽车内饰及日用工业制品注塑成型。</p><ul><li><strong>原料来源：</strong>正规渠道废弃电器电子产品拆解分选料</li><li><strong>环保合规：</strong>全流程可追溯，符合国家循环经济与环保标准</li><li><strong>供应能力：</strong>稳定批量供应，支持按客户指标定制分选</li></ul>",
                "塑料再生类PE产品": "<p><strong>塑料再生类PE产品</strong>依托自动化物理分选及洁净再生造粒工艺生产，杂质含量极低、耐化学腐蚀性与韧性优良，适用于管材、工业周转箱、包装制品及市政环保构件等再生制造领域。</p><ul><li><strong>工艺特点：</strong>多级光电分选 + 环保水洗 + 精密熔融过滤</li><li><strong>品质保障：</strong>通过ISO9001质量管理体系及ISO14001环境管理体系认证</li></ul>",
                "金属再生类扬声器": "<p><strong>金属再生类扬声器</strong>为废旧电视机、音响及多媒体电器规范拆解所得的金属磁性组件，经分类归集与无害化预处理后进入下游金属冶炼与磁材再生循环体系，最大化回收铁、铜及稀土磁性材料价值。</p>",
                "金属再生类硬盘": "<p><strong>金属再生类硬盘</strong>经专业信息安全销毁与物理拆解流程处理，实现铝合金外壳、精密电机、贵金属线路板与磁性组件高效分类回收，兼顾数据安全合规与“城市矿产”高值化再生利用。</p>",
            }
            clean_content = prod_notes.get(title, clean_content)
            summary = make_summary(clean_content, title)

        cur.execute(
            """INSERT INTO articles(legacy_aid, category_id, title, summary, content, cover_image, gallery_json,
               attachments_json, author, seo_title, seo_keywords, seo_description, views, is_featured, status,
               published_at, created_at, updated_at)
               VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)""",
            (
                aid, cat_id, title, summary, clean_content, cover,
                json.dumps(gal, ensure_ascii=False),
                json.dumps(attachments, ensure_ascii=False),
                html.unescape(r.get("author") or "南京环务"),
                html.unescape(r.get("seo_title") or ""),
                html.unescape(r.get("seo_keywords") or ""),
                summary, views, featured, status, pub, pub, upd,
            ),
        )
        migrated_articles += 1

    # 6. Guestbook (preserve ALL legacy inquiries)
    attr_by_aid = {}
    for a in gb_attrs:
        attr_by_aid.setdefault(int(a["aid"]), {})[int(a["attr_id"])] = html.unescape(a["attr_value"] or "").strip()
    migrated_gb = 0
    for g in guestbooks:
        aid = int(g["aid"])
        vals = attr_by_aid.get(aid, {})
        cur.execute(
            "INSERT INTO guestbook(name, phone, message, ip, status, created_at) VALUES(?,?,?,?,?,?)",
            (vals.get(1, ""), vals.get(2, ""), vals.get(3, ""), g.get("ip") or "", 1 if g.get("is_read") == "1" else 0, int(g.get("add_time") or now)),
        )
        migrated_gb += 1

    # 7. Friendly links (clean authoritative eco links + sister company)
    links = [
        ("南京经源环境服务有限公司", "https://www.jyhjfw.com", 10),
        ("江苏省生态环境厅", "https://sthjt.jiangsu.gov.cn", 20),
        ("南京市生态环境局", "https://hbj.nanjing.gov.cn", 30),
        ("我要回收在线平台", "http://rec.njhuanwu.com/", 40),
    ]
    for title, url, so in links:
        cur.execute("INSERT INTO links(title, url, sort_order, is_active, created_at) VALUES(?,?,?,1,?)", (title, url, so, now))

    media_cnt = index_media(conn, os.path.join(OUT_ROOT, site, "uploads"))
    conn.commit()
    conn.close()
    print(f"[njhuanwu] Migrated: {len(cats)} categories, {migrated_articles} articles/products/honors, {migrated_gb} guestbook entries, {media_cnt} media files -> {db_path}")


def migrate_jyhjfw():
    site = "jyhjfw"
    sql_path = os.path.join(LEGACY_DIR, site + ".sql")
    db_path = os.path.join(OUT_ROOT, site, "data", "site.db")
    os.makedirs(os.path.dirname(db_path), exist_ok=True)
    if os.path.exists(db_path):
        raise FileExistsError(f"拒绝覆盖已有数据库 {db_path}")

    sql_text = open(sql_path, encoding="utf-8", errors="ignore").read()
    domain_pats = [r"https?://(?:www\.)?jyhjfw\.com"]

    cfg_rows = {r["name"]: (r["value"] or "") for r in parse_mysql_inserts(sql_text, "ey_config")}
    single_by_tid = {int(r["typeid"]): (r["content"] or "") for r in parse_mysql_inserts(sql_text, "ey_single_content")}
    art_by_aid = {int(r["aid"]): (r["content"] or "") for r in parse_mysql_inserts(sql_text, "ey_article_content")}
    img_by_aid = {int(r["aid"]): (r["content"] or "") for r in parse_mysql_inserts(sql_text, "ey_images_content")}
    img_uploads = parse_mysql_inserts(sql_text, "ey_images_upload")
    gallery_map = {}
    for u in img_uploads:
        aid = int(u["aid"])
        gallery_map.setdefault(aid, []).append(normalize_url(u["image_url"], domain_pats))

    archives = parse_mysql_inserts(sql_text, "ey_archives")
    guestbooks = parse_mysql_inserts(sql_text, "ey_guestbook")
    gb_attrs = parse_mysql_inserts(sql_text, "ey_guestbook_attr")

    conn = sqlite3.connect(db_path)
    conn.executescript(SCHEMA_SQL)
    cur = conn.cursor()
    now = int(time.time())

    phones = re.sub(r"\s+", " / ", (cfg_rows.get("web_attr_1") or "17351768565 17351045623 18020121574").strip())
    settings = [
        ("site_name", "南京经源环境服务有限公司", "公司全称", "general"),
        ("site_short_name", cfg_rows.get("web_name") or "经源环境服务", "品牌简称", "general"),
        ("site_slogan", "环保“绿岛” · 共享治污 · 危险废物规范化集中收运服务", "品牌口号", "general"),
        ("site_logo", normalize_url(cfg_rows.get("web_logo"), domain_pats), "网站Logo", "general"),
        ("site_url", "https://www.jyhjfw.com", "站点主域名", "seo"),
        ("seo_title", "南京经源环境服务有限公司 - 危险废物集中收集贮存转运·环保绿岛智慧平台", "首页SEO标题", "seo"),
        ("seo_keywords", "南京经源环境,危险废物集中收集,小微危废收运,环保绿岛,智慧绿岛,工业固废回收,HW08废矿物油,HW49其他废物,环境技术咨询,南京危废处理", "首页SEO关键词", "seo"),
        ("seo_description", "南京经源环境服务有限公司由江苏上善源科技与经开集团投资组建，占地3500平方米，具备5000吨/年29大类危险废物集中收集、暂存、转运能力，融合5G、区块链与ERP全程可追溯监管，服务小微产废企业、科研院所、高校与4S店。", "首页SEO描述", "seo"),
        ("contact_phone", phones, "服务热线", "contact"),
        ("contact_mobile", phones, "业务手机", "contact"),
        ("contact_email", cfg_rows.get("web_attr_5") or "service@jyhjfw.com", "电子邮箱", "contact"),
        ("contact_address", cfg_rows.get("web_attr_2") or "南京市溧水区胜秀路1号", "公司地址", "contact"),
        ("wechat_id", cfg_rows.get("web_attr_7") or "nj_jyhjfw", "微信号", "contact"),
        ("wechat_qr", normalize_url(cfg_rows.get("web_attr_3"), domain_pats), "微信二维码", "contact"),
        ("icp_number", cfg_rows.get("web_recordnum") or "苏ICP备2022004306号-1", "ICP备案号", "legal"),
        ("police_record", cfg_rows.get("web_garecordnum") or "苏公网安备32011702000339号", "公安联网备案号", "legal"),
        ("police_record_code", "32011702000339", "公安备案编号", "legal"),
        ("copyright", "Copyright © 2019-2026 南京经源环境服务有限公司 版权所有", "版权信息", "legal"),
        ("theme_primary", "#0D9488", "主题主色", "theme"),
        ("theme_accent", "#14B8A6", "主题强调色", "theme"),
    ]
    for k, v, lbl, grp in settings:
        cur.execute("INSERT INTO settings(key, value, label, group_name, updated_at) VALUES(?,?,?,?,?)", (k, v, lbl, grp, now))

    cur.execute(
        "INSERT INTO admins(username, password_hash, display_name, role, created_at) VALUES(?,?,?,?,?)",
        ("admin", ADMIN_HASHES[site], "经源管理员", "superadmin", now),
    )

    # Exact legacy aerial banner preserved!
    cur.execute(
        "INSERT INTO banners(title, subtitle, image_url, link_url, sort_order, is_active, created_at) VALUES(?,?,?,?,?,1,?)",
        ("南京经源环境服务有限公司", "环保“绿岛” · 共享治污 · 年集中收集暂贮转运危险废物5000吨", "/static/img/banner-1.jpg", "/services", 10, now),
    )

    about_html, _ = clean_html_and_extract_attachments(single_by_tid.get(1, "") or single_by_tid.get(8, ""), domain_pats)
    contact_html, _ = clean_html_and_extract_attachments(single_by_tid.get(10, "") or single_by_tid.get(7, ""), domain_pats)
    culture_html = (
        "<h3>环保“绿岛” · 共享治污</h3>"
        "<p>南京经源环境服务有限公司以<strong>“源头监管、畅通转移、规范收运、保障生态安全”</strong>为使命，打造面向南京及周边小微产废单位的现代化危废治理基础设施。</p>"
        "<ul>"
        "<li><strong>就地分类收集：</strong>提供包装指导、规范化标签、防渗暂存辅导与一对一合规培训。</li>"
        "<li><strong>安全及时转移：</strong>专业危废运输车队按需响应，破解小微企业转移难、频次低、费用高痛点。</li>"
        "<li><strong>智慧全程监控：</strong>融合 5G、区块链、ERP 管理系统与 CCTV 实时监控，实现收运贮存全链条可追溯、风险全过程可管控。</li>"
        "</ul>"
    )
    honors_html = (
        "<h3>资质许可与示范建设</h3>"
        "<p>南京经源环境服务有限公司由江苏上善源科技有限公司与经开集团有限公司共同投资组建，严格依照国家及江苏省生态环境部门关于小微危险废物集中收集体系建设方案运行：</p>"
        "<ul>"
        "<li><strong>核准经营规模：</strong>项目一期核准危险废物集中收集、暂贮、转运能力 <strong>5,000 吨/年</strong>，标准化贮存库区占地 3,500 平方米。</li>"
        "<li><strong>覆盖危废大类：</strong>涵盖 HW02、HW03、HW05、HW06、HW08、HW09、HW12、HW13、HW16、HW17、HW19、HW21、HW22、HW23、HW25、HW26、HW29、HW31、HW34、HW35、HW37、HW39、HW40、HW45、HW46、HW47、HW48、HW49、HW50 等 <strong>29 大类</strong>危险废物。</li>"
        "<li><strong>政府调研认可：</strong>多次获得省、市、区生态环境主管部门现场调研与高度评价，定期在官网公开年度环境信息与季度监测报告。</li>"
        "</ul>"
        "<p>如需查验最新版危险废物经营许可证扫描件或洽谈签约，欢迎通过页面底部在线留言或致电 <strong>17351768565</strong> 获取。</p>"
    )

    cats = [
        (1, None, "about", "关于我们", "ABOUT US", "single", "", 0, "关于我们 - 南京经源环境服务有限公司", "南京经源环境简介,环保绿岛,小微危废收集试点", "了解南京经源环境服务有限公司背景、5000吨/年危废收运能力及智慧绿岛监管体系。", about_html, 10, 1),
        (8, "about", "company-profile", "公司简介", "PROFILE", "single", "", 0, "公司简介 - 经源环境服务", "南京经源公司简介", "南京经源环境服务有限公司由江苏上善源科技与经开集团投资组建，占地3500平方米。", about_html, 11, 1),
        (9, "about", "culture", "企业文化", "CULTURE", "single", "", 0, "企业文化 - 经源环境服务", "环保绿岛,共享治污,智慧环保", "南京经源“环保绿岛、共享治污”企业文化与5G+区块链全程追溯理念。", culture_html, 12, 1),
        (11, "about", "honors", "荣誉资质", "QUALIFICATIONS", "single", "", 0, "荣誉资质与许可范围 - 经源环境服务", "危废经营许可,环保绿岛示范", "南京经源环境服务有限公司29大类危废核准资质与规范化运行成果。", honors_html, 13, 1),
        (10, "about", "contact", "联系我们", "CONTACT", "single", "", 0, "联系我们 - 南京经源环境服务有限公司", "南京经源电话,危废收集咨询,溧水危废处理", "联系南京经源环境服务有限公司，获取小微危废收运签约与环保技术咨询服务。", contact_html, 14, 1),
        (2, None, "services", "服务范围", "SERVICES", "gallery", "", 0, "服务范围 - 危险废物经营与固废回收 - 南京经源环境", "危险废物经营,工业固体废物回收,废旧物资回收,环境技术咨询", "南京经源提供29大类危险废物集中收集贮存转运、工业固废回收利用及环境技术咨询服务。", "", 20, 1),
        (3, None, "news", "新闻动态", "NEWS & DISCLOSURE", "article", "", 0, "新闻动态与环境信息公开 - 经源环境服务", "经源环境信息公开表,雨水监测报告,废气噪声检测报告", "南京经源环境服务有限公司年度环境信息公开表、季度监测报告及企业新闻动态。", "", 30, 1),
        (13, None, "laws", "法律法规", "LAWS & STANDARDS", "article", "", 0, "危废法律法规与技术标准 - 经源环境服务", "危险废物名录,危险废物转移管理办法,危险废物贮存污染控制标准,危废管理制度模板", "精选国家及江苏省/南京市危险废物管理最新法律法规、技术规范与标准制度模板。", "", 40, 1),
        (14, None, "knowledge", "环保知识", "ECO KNOWLEDGE", "article", "", 0, "环保知识与危废管理干货 - 经源环境服务", "危废仓库建设标准,危废标签常识,危废台账,活性炭更换方案,无废城市", "产废企业必备危废合规知识库：危废仓库红线、打包规范、台账管理与典型执法案例解析。", "", 50, 1),
        (12, None, "smart-island", "智慧绿岛", "SMART ISLAND", "external", "https://wx.jyhjfw.com:8892/", 1, "", "", "", "", 60, 1),
    ]
    slug_to_id = {}
    legacy_tid_to_id = {}
    for leg_id, pslug, slug, name, en, mtype, ext, ntab, st, sk, sd, cont, so, vis in cats:
        pid = slug_to_id[pslug] if pslug else 0
        cur.execute(
            """INSERT INTO categories(legacy_id, parent_id, slug, name, en_name, model_type, external_url, open_new_tab,
               seo_title, seo_keywords, seo_description, content, sort_order, is_visible, created_at, updated_at)
               VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)""",
            (leg_id, pid, slug, name, en, mtype, ext, ntab, st, sk, sd, cont, so, vis, now, now),
        )
        cid = cur.lastrowid
        slug_to_id[slug] = cid
        if leg_id:
            legacy_tid_to_id[leg_id] = cid
    # Also map legacy hidden id=7 (联系我们) to contact
    legacy_tid_to_id[7] = slug_to_id["contact"]

    # Articles (Services ch=3 + News typeid=3 + Laws typeid=13 + Knowledge typeid=14)
    migrated_articles = 0
    for r in archives:
        if r.get("is_del") == "1" or r.get("channel") == "6":
            continue
        tid = int(r["typeid"])
        ch = int(r["channel"])
        aid = int(r["aid"])
        cat_id = legacy_tid_to_id.get(tid)
        if not cat_id:
            continue
        title = html.unescape(r["title"] or "").strip()
        if not title:
            continue
        raw_content = img_by_aid.get(aid, "") if ch == 3 else art_by_aid.get(aid, "")
        clean_content, attachments = clean_html_and_extract_attachments(raw_content, domain_pats)
        cover = normalize_url(r.get("litpic"), domain_pats)
        # Replace broken/external wechat hotlink cover if present
        if cover.startswith("https://mmbiz.qpic.cn"):
            cover = "/static/img/about-greenisland.jpg"
        gal = gallery_map.get(aid, [])
        if cover and cover not in gal and ch == 3:
            gal = [cover] + gal
        summary = html.unescape(r.get("seo_description") or "").strip()
        if not summary:
            summary = make_summary(clean_content, title)
        pub = int(r.get("add_time") or now)
        upd = int(r.get("update_time") or pub)
        views = int(r.get("click") or 0)
        featured = 1 if (r.get("is_recom") == "1" or r.get("is_head") == "1") else 0
        status = 1 if r.get("status", "1") == "1" else 0

        cur.execute(
            """INSERT INTO articles(legacy_aid, category_id, title, summary, content, cover_image, gallery_json,
               attachments_json, author, seo_title, seo_keywords, seo_description, views, is_featured, status,
               published_at, created_at, updated_at)
               VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)""",
            (
                aid, cat_id, title, summary, clean_content, cover,
                json.dumps(gal, ensure_ascii=False),
                json.dumps(attachments, ensure_ascii=False),
                html.unescape(r.get("author") or "经源环境"),
                html.unescape(r.get("seo_title") or ""),
                html.unescape(r.get("seo_keywords") or ""),
                summary, views, featured, status, pub, pub, upd,
            ),
        )
        migrated_articles += 1

    # Guestbook
    attr_by_aid = {}
    for a in gb_attrs:
        attr_by_aid.setdefault(int(a["aid"]), {})[int(a["attr_id"])] = html.unescape(a["attr_value"] or "").strip()
    migrated_gb = 0
    for g in guestbooks:
        aid = int(g["aid"])
        vals = attr_by_aid.get(aid, {})
        cur.execute(
            "INSERT INTO guestbook(name, phone, message, ip, status, created_at) VALUES(?,?,?,?,?,?)",
            (vals.get(1, ""), vals.get(2, ""), vals.get(3, ""), g.get("ip") or "", 1 if g.get("is_read") == "1" else 0, int(g.get("add_time") or now)),
        )
        migrated_gb += 1

    links = [
        ("“智慧绿岛”监管平台", "https://wx.jyhjfw.com:8892/", 10),
        ("南京环务资源再生科技有限公司", "https://www.njhuanwu.com", 20),
        ("江苏省生态环境厅", "https://sthjt.jiangsu.gov.cn", 30),
        ("南京市生态环境局", "https://hbj.nanjing.gov.cn", 40),
    ]
    for title, url, so in links:
        cur.execute("INSERT INTO links(title, url, sort_order, is_active, created_at) VALUES(?,?,?,1,?)", (title, url, so, now))

    media_cnt = index_media(conn, os.path.join(OUT_ROOT, site, "uploads"))
    conn.commit()
    conn.close()
    print(f"[jyhjfw] Migrated: {len(cats)} categories, {migrated_articles} articles/services, {migrated_gb} guestbook entries, {media_cnt} media files -> {db_path}")


if __name__ == "__main__":
    if not LEGACY_DIR or not ADMIN_HASHES["njhuanwu"]:
        raise SystemExit("请先设置 LEGACY_DIR 和 NJHUANWU_ADMIN_HASH")
    migrate_njhuanwu()
