# PHP Site Manager

一个轻量的 Wails 桌面工具，用来管理 Docker 容器里的 PHP 开发站点。

## 功能

- 新增站点配置：名称、容器、端口、项目目录、启动命令
- 启动站点：通过 `docker exec -d -w <目录> <容器> sh -lc <命令>` 执行
- 关闭站点：扫描容器内 `php artisan serve` / `php -S` 并按端口发送 `TERM`
- 重启站点：先关闭再启动
- 删除站点配置：默认会先关闭站点，但不会删除项目目录
- 端口监控：按目标范围扫描残留进程，例如 `host:3000,5173,8080-8090, php83:8000-8010`
- 端口清理：关闭选中端口或关闭全部匹配进程

端口监控支持两类目标：

- `host:端口`：扫描 Mac 本机端口，适合 Go/Gin、Vite、uniapp、`npm run dev` 等本机进程
- `容器名:端口`：扫描 Docker 容器内部进程，适合 `php83:8000-8010`、`php74:7000-7010`

示例：

```bash
host:3000,5173,8080-8090, php83:8000-8010, php74:7000-7010
```

注意：Docker 映射端口在 Mac 上通常会显示为 Docker Desktop 进程监听，所以 PHP 容器端口建议继续用 `php83:8000-8010` 这类容器目标，不建议用 `host:8000` 去关闭。

启动命令支持变量：

- `{{port}}`
- `{{dir}}`
- `{{container}}`

默认命令：

```bash
php artisan serve --host=0.0.0.0 --port={{port}}
```

## 配置文件

配置保存在：

```bash
~/Library/Application Support/php-site-manager/sites.json
```

## 运行

已构建好的 App：

```bash
open "/Users/huang/project/other/monitor/php-site-manager/build/bin/php-site-manager.app"
```

开发模式：

```bash
wails dev
```

重新打包：

```bash
wails build
```

## 图标

App 图标源文件是：

```bash
build/appicon.png
```

当前图标由下面的脚本生成：

```bash
swift tools/make_app_icon.swift build/appicon.png
sips -z 1024 1024 build/appicon.png --out build/appicon.png
wails build -clean
```

## 合并说明

原先 Swift 版的端口监控能力已经合并进这个 Wails App 的「端口监控」页。日常只需要打开这个 App。
