# 南京环务资源再生科技有限公司 官网

Go + SQLite 服务，默认端口 8081。另含 `check/` 日常安全检查前端静态文件。以下命令在 `njhuanwu/` 下执行。

## 本机预览

安装 Go 1.20 或兼容版本，执行以下命令后访问 http://127.0.0.1:8081/ 。

```sh
mkdir -p data uploads
test -f .env || cp .env.example .env
LISTEN_HOST=127.0.0.1 go run ./cmd/server
```

首次启动会创建空库。仓库未提供管理员密码和线上内容。恢复原站时，请在启动前从受控备份恢复该站的 `data/site.db` 和 `uploads/`，并核对文件权限。SQLite 处于 WAL 模式时，应使用一致性备份。

## Linux amd64 部署

```sh
mkdir -p bin data uploads
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/server-linux-amd64 ./cmd/server
LISTEN_HOST=127.0.0.1 ./deploy/start.sh start
./deploy/start.sh status
```

可参考 `deploy/nginx.conf` 配置反向代理，指向 `http://127.0.0.1:8081`。如使用 `deploy/systemd.service` 托管，先核对路径、运行用户和环境变量，避免重复启动。也可单独使用 `docker compose up -d --build`，配置见 `docker-compose.yml`。

后台路径由 `ADMIN_PATH` 控制。启用 HTTPS 后应设置 `SECURE_COOKIE=true`。每个站点使用独立的 `SESSION_SECRET`，留空时由程序生成并保存到 `data/.session_secret`。如需域名校验，请自行配置 `web/static/fileauth.txt`。

## 可选的旧库迁移

仅在隔离副本中执行。将旧站 MySQL 导出文件命名为 `njhuanwu.sql`，将其所在目录设为环境变量 `LEGACY_DIR`，通过环境变量 `NJHUANWU_ADMIN_HASH` 注入新管理员密码的 bcrypt 哈希。准备好对应的 `uploads/` 后运行 `python3 scripts/migrate_mysql.py`。脚本只处理本站，检测到已有 `data/site.db` 时会停止。迁移后需另行核对数据。
