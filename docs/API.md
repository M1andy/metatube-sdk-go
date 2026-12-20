# MetaTube SDK Go — API 文档

MetaTube SDK Go 是一个元数据抓取服务，内置 20+ 个网站数据源（provider），对外提供统一的 RESTful API，支持影片/演员元数据查询、图片处理、文本翻译等功能。默认使用 SQLite 存储，也可切换 PostgreSQL。

- **Base URL**：`http://<host>:<port>`（默认端口 `8080`）
- **所有接口均为 GET 请求**，参数通过路径与查询字符串传递
- 相关规范文件：[openapi.yaml](./openapi.yaml)（可导入 Swagger UI / Postman / Apifox 等工具）

---

## 目录

- [通用说明](#通用说明)
  - [认证](#认证)
  - [统一响应格式](#统一响应格式)
  - [错误格式](#错误格式)
  - [全局重定向中间件](#全局重定向中间件)
  - [缓存策略](#缓存策略)
- [端点详情](#端点详情)
  - [GET /](#get-)
  - [GET /healthz](#get-healthz)
  - [GET /v1/modules](#get-v1modules)
  - [GET /v1/providers](#get-v1providers)
  - [GET /v1/translate](#get-v1translate)
  - [GET /v1/images/{type}/:provider/:id](#get-v1imagestypeproviderid)
  - [GET /v1/db/version](#get-v1dbversion)
  - [GET /v1/actors/search](#get-v1actorssearch)
  - [GET /v1/actors/:provider/:id](#get-v1actorsproviderid)
  - [GET /v1/movies/search](#get-v1moviessearch)
  - [GET /v1/movies/:provider/:id](#get-v1moviesproviderid)
  - [GET /v1/reviews/:provider/:id](#get-v1reviewsproviderid)
- [数据模型](#数据模型)
- [错误码一览](#错误码一览)
- [可选功能：女优艺名标准化](#可选功能女优艺名标准化)
- [服务配置项](#服务配置项)

---

## 通用说明

### 认证

服务端通过 `-token` 启动参数启用认证（未设置时所有接口无需认证）。启用后，**私有组接口**（`/v1/actors`、`/v1/movies`、`/v1/reviews`、`/v1/db`）需要在请求头中携带 Bearer Token：

```http
Authorization: Bearer <your-token>
```

Token 错误或缺失时返回 `401 Unauthorized`。公开组接口（`/`、`/healthz`、`/v1/modules`、`/v1/providers`、`/v1/translate`、`/v1/images/*`）不需要认证。

### 统一响应格式

除图片端点（返回原始 JPEG）与 `/v1/modules` 外，所有接口的 JSON 响应都包裹在统一结构中：

```json
{
  "data": { ... }
}
```

`data` 字段的具体类型见各端点说明。

### 错误格式

请求失败时返回对应的 HTTP 状态码，并携带如下 JSON 结构：

```json
{
  "error": {
    "code": 404,
    "message": "info not found"
  }
}
```

`code` 与 HTTP 状态码一致。未匹配到路由返回 `404`，不支持的 HTTP 方法返回 `405`，服务内部异常返回 `500`。

### 全局重定向中间件

任意请求都可以附带 `?redirect=<provider>:<id>` 查询参数，服务会抓取对应演员/影片的元数据，并以 `307 Temporary Redirect` 重定向到其官方主页。参数格式非法返回 `400`。

`GET /v1/movies/search?redirect=javbus:ABP-123` 会以 `307` 跳转到该片主页。

### 缓存策略

- 系统组（`/healthz`、`/v1/modules`、`/v1/providers`）：`Cache-Control: no-store`
- 公开组（`/v1/translate`、`/v1/images/*`）：`Cache-Control: public, s-maxage=15552000`（180 天，适合 CDN 缓存）
- 私有组：默认无缓存头

---

## 端点详情

### GET /

返回服务基本信息，无需认证。

**响应示例**

```json
{
  "data": {
    "app": "metatube",
    "version": "unknown"
  }
}
```

### GET /healthz

服务能响应 HTTP 请求时返回 `200 OK`，无需认证，响应头为 `Cache-Control: no-store`。此接口不检查数据库或外部数据源的可用性。

```json
{"data":{"status":"ok"}}
```

### GET /v1/modules

返回构建时的模块信息，无需认证，`no-store`。

**响应示例**

```json
{
  "modules": [{"Path": "github.com/gin-gonic/gin", "Version": "v1.12.0"}]
}
```

> 注意：此端点不使用 `data` 包裹结构。

### GET /v1/providers

列出当前启用的数据源，无需认证，`no-store`。本分支默认注册 `FC2DB`，禁用 `DUGA`。

**响应示例**

```json
{
  "data": {
    "actor_providers": {
      "Gfriends": "https://github.com/gfriends/gfriends",
      "av-league": "https://www.av-league.com/"
    },
    "movie_providers": {
      "javbus": "https://www.javbus.com/",
      "fanza": "https://www.dmm.co.jp/"
    }
  }
}
```

### GET /v1/translate

文本翻译，无需认证。基于查询参数动态配置各翻译引擎。

**查询参数**

| 参数 | 类型 | 必填 | 默认值 | 说明 |
|---|---|---|---|---|
| `q` | string | 是 | — | 待翻译文本 |
| `from` | string | 否 | `auto` | 源语言 |
| `to` | string | 是 | — | 目标语言 |
| `engine` | string | 是 | — | 翻译引擎：`baidu` / `deepl` / `google` / `googlefree` / `openai` |
| 其他 | — | — | — | 按引擎配置项透传，见下方说明 |

**引擎配置参数**（作为额外查询参数传递）

| 引擎 | 参数 |
|---|---|
| `baidu` | `baidu-app-id`、`baidu-app-key` |
| `openai` | `openai-api-key`、`openai-api-url`、`openai-model`、`openai-prompt` |

**响应示例**

```json
{
  "data": {
    "from": "auto",
    "to": "zh",
    "translated_text": "你好世界"
  }
}
```

### GET /v1/images/{type}/:provider/:id

获取图片（实时处理），无需认证，CDN 长缓存。`{type}` 取值：

- `primary`：主图
- `thumb`：缩略图（演员数据源需指定 `url`）
- `backdrop`：背景图（演员数据源需指定 `url`）

**路径参数**

| 参数 | 说明 |
|---|---|
| `provider` | 数据源名称（见 `/v1/providers`） |
| `id` | 演员/影片 ID |

**查询参数**

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `url` | string | — | 直接指定图片 URL（跳过按 ID 取图） |
| `ratio` | float | 各类型内置比例 | 裁剪比例，仅对 primary 类型生效 |
| `pos` | float | `-1`（自动） | 人脸检测的裁剪位置偏移 |
| `auto` | bool | `false` | 指定 `url` 时启用自动裁剪 |
| `badge` | string | — | 叠加到左上角的徽章图片 URL |
| `quality` | int | `90` | JPEG 编码质量 |

**响应**：`Content-Type: image/jpeg` 的原始图片数据（非 JSON），并附带响应头：

- `X-MetaTube-Image-Width`：图片宽度（像素）
- `X-MetaTube-Image-Height`：图片高度（像素）

### GET /v1/db/version

返回 SQLite 或 PostgreSQL 的版本字符串。启用认证时需要令牌。

**响应示例**

```json
{
  "data": {
    "version": "3.50.0"
  }
}
```

### GET /v1/actors/search

搜索演员。需要认证。启用[艺名标准化](#可选功能女优艺名标准化)后，结果中的 `name`/`aliases` 会被标准化。

**查询参数**

| 参数 | 类型 | 必填 | 默认值 | 说明 |
|---|---|---|---|---|
| `q` | string | 是 | — | 搜索关键词；**若为合法 URL 则直接按 URL 抓取演员信息** |
| `provider` | string | 否 | —（搜索全部） | 指定数据源 |
| `fallback` | bool | `true` | 开启数据库回退查询 |
| `is_actor_name_normalization` | bool | 否 | —（跟随服务端配置） | 按请求覆盖艺名标准化开关（见[艺名标准化](#可选功能女优艺名标准化)） |

> 关键词支持多名字：按 `、` `;` `,` `(` `)`（含全角）分隔后分别搜索。

**响应示例**

```json
{
  "data": [
    {
      "id": "1038854",
      "name": "深田えいみ",
      "provider": "av-league",
      "homepage": "https://www.av-league.com/actor/1038854",
      "aliases": ["深田えいめ", "ふかだえいみ"],
      "images": ["https://..."]
    }
  ]
}
```

结果为空时返回 `404`。

### GET /v1/actors/:provider/:id

按数据源 ID 获取演员完整信息。需要认证。启用[艺名标准化](#可选功能女优艺名标准化)后，`name`/`aliases` 会被标准化。

**路径参数**：`provider`（数据源名称）、`id`（演员 ID）

**查询参数**

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `lazy` | bool | `true` | `true` 时优先读数据库缓存（未命中再抓取）；`false` 时强制从数据源抓取 |
| `is_actor_name_normalization` | bool | —（跟随服务端配置） | 按请求覆盖艺名标准化开关（见[艺名标准化](#可选功能女优艺名标准化)） |

**响应示例**

```json
{
  "data": {
    "id": "1038854",
    "name": "深田えいみ",
    "provider": "av-league",
    "homepage": "https://www.av-league.com/actor/1038854",
    "summary": "...",
    "hobby": "...",
    "skill": "...",
    "blood_type": "O",
    "cup_size": "E",
    "measurements": "B88/W60/H86",
    "nationality": "日本",
    "height": 158,
    "aliases": ["ふかだえいみ"],
    "images": ["https://..."],
    "birthday": "1998-03-18",
    "debut_date": "2018-01-01"
  }
}
```

字段说明见 [ActorInfo](#actorinfo)。

### GET /v1/movies/search

搜索影片。需要认证。

**查询参数**

| 参数 | 类型 | 必填 | 默认值 | 说明 |
|---|---|---|---|---|
| `q` | string | 是 | — | 番号或关键词；**若为合法 URL 则直接按 URL 抓取影片信息** |
| `provider` | string | 否 | —（搜索全部） | 指定数据源 |
| `fallback` | bool | `true` | 开启数据库回退查询 |

全数据源搜索时结果按「番号相似度 × 数据源优先级」排序并去重；结果为空返回 `404`。

**响应示例**

```json
{
  "data": [
    {
      "id": "ABP-123",
      "number": "ABP-123",
      "title": "...",
      "provider": "javbus",
      "homepage": "https://www.javbus.com/ABP-123",
      "thumb_url": "https://...",
      "cover_url": "https://...",
      "score": 8.5,
      "actors": ["深田えいみ"],
      "release_date": "2018-01-01"
    }
  ]
}
```

### GET /v1/movies/:provider/:id

按数据源 ID 获取影片完整信息。需要认证。

**路径参数**：`provider`（数据源名称）、`id`（影片 ID）

**查询参数**

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `lazy` | bool | `true` | 同演员接口 |

**响应示例（节选，完整字段见 [MovieInfo](#movieinfo)）**

```json
{
  "data": {
    "id": "ABP-123",
    "number": "ABP-123",
    "title": "...",
    "summary": "...",
    "provider": "javbus",
    "homepage": "https://www.javbus.com/ABP-123",
    "director": "...",
    "actors": ["深田えいみ"],
    "thumb_url": "https://...",
    "big_thumb_url": "https://...",
    "cover_url": "https://...",
    "big_cover_url": "https://...",
    "preview_video_url": "https://...",
    "preview_video_hls_url": "https://...",
    "preview_images": ["https://..."],
    "maker": "...",
    "label": "...",
    "series": "...",
    "genres": ["..."],
    "score": 8.5,
    "runtime": 120,
    "release_date": "2018-01-01"
  }
}
```

### GET /v1/reviews/:provider/:id

获取影片用户评论，支持 `KIN8` 等实现了评论功能的数据源。非影片数据源返回 `400`。启用认证时需要令牌。

**路径参数**：`provider`（数据源名称）、`id`（影片 ID）

**查询参数**

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `homepage` | string | — | 按影片主页 URL 查询，忽略 `id` 的值，路径仍须指定有效的影片数据源 |
| `lazy` | bool | `true` | 同上 |

**响应示例**

```json
{
  "data": [
    {
      "title": "...",
      "author": "...",
      "comment": "...",
      "score": 4.5,
      "date": "2020-01-01"
    }
  ]
}
```

---

## 数据模型

### ActorSearchResult

演员搜索结果（`/v1/actors/search` 的 `data` 数组元素）。

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | string | 数据源内的演员 ID |
| `name` | string | 姓名 |
| `provider` | string | 数据源名称 |
| `homepage` | string | 官方主页 |
| `aliases` | string[] | 别名（可省略） |
| `images` | string[] | 图片 URL 列表 |

### ActorInfo

演员完整信息（`/v1/actors/:provider/:id` 的 `data`）。

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | string | 数据源内的演员 ID |
| `name` | string | 姓名 |
| `provider` | string | 数据源名称 |
| `homepage` | string | 官方主页 |
| `summary` | string | 简介 |
| `hobby` | string | 爱好 |
| `skill` | string | 特长 |
| `blood_type` | string | 血型 |
| `cup_size` | string | 罩杯 |
| `measurements` | string | 三围（B/W/H） |
| `nationality` | string | 国籍 |
| `height` | int | 身高（cm） |
| `aliases` | string[] | 别名 |
| `images` | string[] | 图片 URL 列表 |
| `birthday` | string (date) | 生日 |
| `debut_date` | string (date) | 出道日期 |

### MovieSearchResult

影片搜索结果（`/v1/movies/search` 的 `data` 数组元素）。

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | string | 数据源内的影片 ID |
| `number` | string | 番号 |
| `title` | string | 标题 |
| `provider` | string | 数据源名称 |
| `homepage` | string | 官方主页 |
| `thumb_url` | string | 缩略图 |
| `cover_url` | string | 封面 |
| `score` | float | 评分 |
| `actors` | string[] | 演员名单（可省略） |
| `release_date` | string (date) | 发行日期 |

### MovieInfo

影片完整信息（`/v1/movies/:provider/:id` 的 `data`）。在 `MovieSearchResult` 基础上增加：

| 字段 | 类型 | 说明 |
|---|---|---|
| `summary` | string | 简介 |
| `director` | string | 导演 |
| `big_thumb_url` | string | 大缩略图 |
| `big_cover_url` | string | 大封面 |
| `preview_video_url` | string | 预告视频 |
| `preview_video_hls_url` | string | 预告视频（HLS） |
| `preview_images` | string[] | 预览图列表 |
| `maker` | string | 制片商 |
| `label` | string | 发行 label |
| `series` | string | 系列 |
| `genres` | string[] | 分类标签 |
| `runtime` | int | 时长（分钟） |

---

## 错误码一览

| 状态码 | 场景 |
|---|---|
| `400` | 参数缺失/非法、不支持的数据源类型、非法 URL |
| `401` | Token 缺失或错误 |
| `404` | 路由不存在、数据源不存在（`provider not found`）、未找到数据（`info not found`）、搜索结果为空 |
| `405` | HTTP 方法不支持 |
| `500` | 数据源抓取失败、内部错误 |

---

## 可选功能：女优艺名标准化

通过启动参数 `-actor-name-normalization`（或环境变量 `ACTOR_NAME_NORMALIZATION=1`）开启，**默认关闭**。开启后仅影响演员相关接口（`/v1/actors/search`、`/v1/actors/:provider/:id`）返回的 `name` 与 `aliases` 字段，数据库中保存的仍是数据源原始数据。

### 按请求开启

除服务端全局开关外，演员相关接口支持按请求覆盖标准化开关：携带查询参数 `is_actor_name_normalization=true` 时对该次请求启用标准化，`=false` 时禁用，未携带时跟随服务端全局配置。适用于服务端保持默认关闭、仅个别客户端（如 metatube-cli-rs）需要标准化的场景。

### 解决的问题

不同数据源返回的女优姓名格式各异：全角/半角字符混用、夹杂多余空格与装饰符号、日文名与罗马音名并存。同一女优在不同数据源中的写法无法直接对齐。

### 标准化规则

对候选名（`name` + 全部 `aliases`）先做格式标准化（NFKC 全半角统一、去除首尾空白与装饰符号、压缩连续空格），然后按以下优先级选出标准名：

1. **gfriends 精确命中**：gfriends 是社区维护的最全日文标准艺名图库，其命名即公认标准写法。若某候选名能精确命中 gfriends 数据库，则该名成为标准 `name`。
2. **日文名优先**：若无命中，但 `name` 为纯拉丁名而某别名为日文名，则提升该日文别名为标准名。
3. **保留原名**：否则仅做格式标准化。

**原名永不丢失**：被替换的原名与其他候选名（去重后）保留在 `aliases` 中，原名排在首位。

### 示例

开启前：

```json
{
  "name": "★ Ｅｉｍｉ Ｆｕｋａｄａ ★",
  "aliases": [" 深田えいみ "]
}
```

开启后：

```json
{
  "name": "深田えいみ",
  "aliases": ["Eimi Fukada"]
}
```

### 对其他功能的影响

开启后，演员图片注入（gfriends 主图）会使用标准化后的名字查找，注入成功率更高。

---

## 服务配置项

所有配置同时支持命令行参数与环境变量（变量名 = 参数名大写、`-` 替换为 `_`，如 `-request-timeout` ↔ `REQUEST_TIMEOUT`）。

| 参数 | 环境变量 | 默认值 | 说明 |
|---|---|---|---|
| `-bind` | `BIND` | — | 绑定地址 |
| `-port` | `PORT` | `8080` | 监听端口 |
| `-token` | `TOKEN` | —（不启用认证） | API 访问令牌 |
| `-dsn` | `DSN` | —（SQLite） | 数据库连接串（支持 PostgreSQL） |
| `-request-timeout` | `REQUEST_TIMEOUT` | `60s` | 单请求超时 |
| `-fingerprint-mode` | `FINGERPRINT_MODE`（`MT_FINGERPRINT_MODE` 优先） | `utls` | `utls` 自动降级，`header` 使用 Go 标准传输并保留浏览器请求头，`off` 使用 Go 标准传输并关闭指纹模拟 |
| `-actor-name-normalization` | `ACTOR_NAME_NORMALIZATION` | `false` | 开启女优艺名标准化（见上文） |
| `-db-max-idle-conns` | `DB_MAX_IDLE_CONNS` | `0` | 数据库最大空闲连接数 |
| `-db-max-open-conns` | `DB_MAX_OPEN_CONNS` | `0` | 数据库最大打开连接数 |
| `-db-auto-migrate` | `DB_AUTO_MIGRATE` | `false`（SQLite 自动开启） | 自动迁移数据表结构 |
| `-db-prepared-stmt` | `DB_PREPARED_STMT` | `false` | 启用预编译语句 |
| `-version` | `VERSION` | `false` | 打印版本信息并退出 |

### HTTP 传输

默认的 `utls` 模式由 Go 的 `net/http` 处理 HTTP/1.1 和 HTTP/2。uTLS 握手失败时，客户端在发送 HTTP 请求前通过相同路径尝试一次 Go 标准 TLS 握手。证书校验失败、请求已取消或已收到 HTTP 响应时不会触发降级。HTTPS 代理和 SOCKS 代理由 Go 标准传输处理。

要直接使用 Go 标准传输，可设置 `-fingerprint-mode off` 或在进程启动前设置 `MT_FINGERPRINT_MODE=off`。直接创建 provider 时也会读取该环境变量。SDK 可通过 `engine.WithFingerprintMode(fingerprint.ModeOff)` 单独配置某个引擎，显式配置优先于进程默认值。数据源自定义的传输仍然生效。

### 数据源级配置（环境变量）

以 `MT_` 为前缀对单个数据源进行配置，`__`（双下划线）分隔键名：

- `MT_ACTOR_PROVIDER_<NAME>__<KEY>=value`：演员数据源
- `MT_MOVIE_PROVIDER_<NAME>__<KEY>=value`：影片数据源
- `MT_PROVIDER_<NAME>__<KEY>=value`：两者通用（会被更具体的配置覆盖）

数据源名称大小写不敏感，下划线与连字符等价。内置键：

| 键 | 说明 |
|---|---|
| `PRIORITY` | 数据源优先级；设为 `0` 可禁用该数据源 |
| `PROXY` | 该数据源使用的代理（http/socks5） |
| `TIMEOUT` | 该数据源单独的请求超时 |

其余键由各数据源自行解析（例如 theporndb 的 `ACCESS_TOKEN`）。
