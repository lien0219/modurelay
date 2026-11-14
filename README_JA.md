# ModuRelay

**ModuRelay AI Gateway**

Connect once. Route any model.

[English](README.md) | [简体中文](README_CN.md) | [日本語](README_JA.md)

---

[![License: LGPL v3](https://img.shields.io/badge/License-LGPL%20v3-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27.4-00ADD8.svg)](https://golang.org/)
[![Vue](https://img.shields.io/badge/Vue-3.4+-4FC08D.svg)](https://vuejs.org/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-15+-336791.svg)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/Redis-7+-DC382D.svg)](https://redis.io/)
[![Docker](https://img.shields.io/badge/Docker-Ready-2496ED.svg)](https://www.docker.com/)

> **Translation note:** 本文は英語版 README と同じ構成です。一部の表現は *translation pending* として、英語版を正とします。

## Overview

ModuRelay は、複数プロバイダ対応のルーティング、アカウントプール、利用量計測、API 管理を行うオープンソースの AI API ゲートウェイです。

できること：

- 複数の上流 AI プロバイダを一つのゲートウェイに集約
- アカウントプール管理と API Key 配布
- スケジューリングと sticky session によるルーティング
- Token 利用量の計測と同時実行 / レート制限
- 管理コンソールによる運用
- 設定時に内蔵決済とユーザーセルフチャージをサポート
- composite groups で要求モデルを具体的な上流プロバイダへ解決
- チケット管理などの外部システムを iframe で管理画面に埋め込み

ModuRelay は、OpenAI 互換 API やプロバイダ固有 API を使う自作 Agent、IDE プラグイン、その他 AI ツールのモデル接続層としても利用できます。

> Langflow や ComfyUI 向け連携は計画段階です。[Roadmap](#roadmap) を参照してください。

## Important notice

デプロイまたは利用前に以下を確認してください：

- 本ソフトウェアを上流プロバイダと併用すると、各プロバイダの利用規約に抵触する可能性があります。各自で確認してください。
- 所在国・地域の法令に従って利用してください。
- 設定したアカウント、API Key、認証情報の管理責任は利用者にあります。
- 上流アカウントの安定性とプロバイダの可用性は保証されません。
- 本プロジェクトは AI プロバイダからの公式認可を提供しません。
- デプロイと運用リスクは利用者が負担します。
- 違法用途には使用しないでください。
- ModuRelay は、本プロジェクト名義で第三者が商用運用を行うことを許可していません。

## Project relationship

ModuRelay は [Sub2API](https://github.com/Wei-Shaw/sub2api) を基にした、独立して保守される派生オープンソースプロジェクトです。

- ModuRelay は Sub2API 公式プロジェクトではありません
- 上流メンテナによる公式 endorsement はありません
- 上流リポジトリ: [Wei-Shaw/sub2api](https://github.com/Wei-Shaw/sub2api)
- ライセンスと著作権: [LICENSE](LICENSE) および [NOTICE.md](NOTICE.md)

## Core features

| Feature | Description |
| --- | --- |
| Multi-account management | 対応プロバイダの上流アカウントを管理 |
| Credential types | プロバイダが対応する場合、OAuth / API Key などを利用 |
| API Key management | エンドユーザー向け Key の発行・更新・制御 |
| Smart scheduling | 負荷を考慮したアカウント選択と sticky session |
| Usage metering | Token とリクエスト統計を記録 |
| Precise billing | Token レベルの利用追跡、倍率、残高などの課金設定 |
| Concurrency control | ユーザー / グループ / アカウント単位の同時実行制限 |
| RPM / rate limits | RPM などのレート制限 |
| Admin console | Vue ベースの管理 UI |
| Payments | 設定時、EasyPay、Alipay、WeChat Pay、Stripe などの内蔵決済を利用可能 |
| Composite groups | 複数プロバイダグループで要求モデルを具体的なプロバイダへ解決（[operator guide](docs/COMPOSITE_GROUPS.md)） |
| External system integration | チケット管理などの外部システムを iframe で管理画面に埋め込み |
| Docker deployment | Docker Compose でソースから構築可能 |

## Architecture

```mermaid
flowchart LR
  clients[Clients / Agents / IDE plugins]
  gateway[ModuRelay Gateway]
  control[Auth / Routing / Rate limit / Metering]
  providers[OpenAI / Claude / Gemini / Grok / Other providers]
  data[(PostgreSQL)]
  cache[(Redis)]

  clients --> gateway
  gateway --> control
  control --> providers
  gateway --> data
  gateway --> cache
```

<!-- 上流のスポンサー広告、招待コード、プロモーションは ModuRelay を代表しないため掲載しません。 -->

---

## Nginx リバースプロキシに関する注意

ModuRelay（または CRS）を Nginx でリバースプロキシし、Codex CLI と組み合わせて使用する場合、Nginx の `http` ブロックに以下の設定を追加してください:

```nginx
underscores_in_headers on;
```

## Tech stack

| Layer | Technology |
| --- | --- |
| Backend | Go `1.27.4` (`backend/go.mod`) |
| Frontend | Vue `^3.4`, Vite, TypeScript, pnpm (`frontend/package.json`) |
| Database | PostgreSQL 15+ |
| Cache | Redis 7+ |
| Deployment | Docker / Docker Compose、Linux systemd、ソースビルド |

## Quick start

公開済みの ModuRelay Docker Hub / GHCR イメージはまだありません。ソースからビルドしてください。

### Prerequisites

- Docker と Docker Compose v2+
- またはローカルの Go + Node.js 環境（[Local development](#local-development)）

### Docker Compose でビルドして起動

```bash
git clone https://github.com/lien0219/modurelay.git
cd modurelay/deploy
cp .env.example .env
# .env を編集し、少なくとも POSTGRES_PASSWORD を設定（ADMIN_PASSWORD / JWT_SECRET も推奨）
docker compose -f docker-compose.dev.yml up --build -d
```

`SERVER_PORT`（既定 `8080`）でアクセスします。

> 現在の Compose サービス名、ボリューム、既定 DB 識別子は互換性のため旧名称を保持しています。目標命名は [BRANDING.md](BRANDING.md) を参照。未公開の ModuRelay イメージを `docker pull` しないでください。

詳細: [deploy/README.md](deploy/README.md)

## Local development

[DEV_GUIDE.md](DEV_GUIDE.md) も参照してください。

### Backend

必要: Go `1.27.4+`、PostgreSQL、Redis。

```bash
cd backend
go run ./cmd/server/
```

```bash
make -C backend build
make -C backend test-unit
cd backend && go generate ./ent
```

### Frontend

必要: Node.js と pnpm（`packageManager` は `pnpm@10.33.2`）。

```bash
cd frontend
pnpm install
pnpm dev
pnpm typecheck
pnpm build
pnpm test:run
```

```bash
make build
make test-frontend
make test-backend
```

> **注意:** `-tags embed` フラグはフロントエンドをバイナリに組み込みます。このフラグがない場合、バイナリはフロントエンド UI を提供しません。

**`config.yaml` の主要設定:**

```yaml
server:
  host: "0.0.0.0"
  port: 8080
  mode: "release"

database:
  host: "localhost"
  port: 5432
  user: "postgres"
  password: "your_password"
  dbname: "sub2api"

redis:
  host: "localhost"
  port: 6379
  username: ""
  password: ""

jwt:
  secret: "change-this-to-a-secure-random-string"
  expire_hour: 24

default:
  user_concurrency: 5
  user_balance: 0
  api_key_prefix: "sk-"
  rate_multiplier: 1.0
```

`config.yaml` では CORS 許可リスト、上流 URL 許可リスト、レスポンスヘッダーフィルタリング、CSP、課金サーキットブレーカー、信頼済みプロキシ、カスタム転送クライアント IP ヘッダー、Turnstile 要件などのセキュリティ関連オプションも利用できます。

カスタムクライアント IP ヘッダーは環境変数でも設定できます:
`config.yaml` では追加のセキュリティ関連オプションも利用できます:

- `cors.allowed_origins` - CORS 許可リスト
- `security.url_allowlist` - 上流/価格/CRS ホストの許可リスト
- `security.url_allowlist.enabled` - URL バリデーションの無効化（注意して使用）
- `security.url_allowlist.allow_insecure_http` - バリデーション無効時に HTTP URL を許可
- `security.url_allowlist.allow_private_hosts` - プライベート/ローカル IP アドレスを許可
- `security.response_headers.enabled` - 設定可能なレスポンスヘッダーフィルタリングを有効化（無効時はデフォルトの許可リストを使用）
- `security.csp` - Content-Security-Policy ヘッダーの制御
- `billing.circuit_breaker` - 課金エラー時にフェイルクローズ
- `security.trust_forwarded_ip_for_api_key_acl` - 従来の生転送ヘッダーによる上書きを制御（アップグレード互換性のため既定で有効）。無効にすると `server.trusted_proxies` を厳格に使用し、ModuRelay に直接接続するプロキシの正確な CIDR のみを指定
- `security.forwarded_client_ip_headers` - サードパーティ CDN のクライアント IP ヘッダーを最大 16 個指定。従来モードが有効な場合のみ、設定順で組み込みヘッダーより先に評価
- `turnstile.required` - リリースモードでの Turnstile 必須化

カスタムクライアント IP ヘッダーは YAML またはカンマ区切りの環境変数で設定できます:

```bash
SECURITY_FORWARDED_CLIENT_IP_HEADERS=True-Client-IP,X-CDN-Client-IP
```

本番環境では、ネットワーク境界が明確に制御されている場合を除き、安全でない HTTP 上流 URL を許可しないでください:

```bash
SECURITY_URL_ALLOWLIST_ENABLED=false
SECURITY_URL_ALLOWLIST_ALLOW_INSECURE_HTTP=false
```

### Nginx reverse proxy note

Nginx で ModuRelay をリバースプロキシし、Codex CLI などのクライアントと組み合わせる場合は、アンダースコアを含むヘッダーが破棄されないよう Nginx の `http` ブロックに以下を追加してください:

```nginx
underscores_in_headers on;
```

## Branches and contribution

| Branch | Role |
| --- | --- |
| `develop` | 日常統合 |
| `main` | 安定リリース |
| `upstream-main` | 上流 `main` のミラーのみ（二開禁止） |
| `feature/*` / `fix/*` | `develop` へマージする作業ブランチ |

1. `develop` からブランチ作成
2. PR は `develop` 向け
3. 検証後に `main` へ昇格

ドキュメント:

- [docs/BRANCHING.md](docs/BRANCHING.md)
- [UPSTREAM.md](UPSTREAM.md)
- [CUSTOM_CHANGELOG.md](CUSTOM_CHANGELOG.md)
- [BRANDING.md](BRANDING.md)
- [NOTICE.md](NOTICE.md)

## Configuration

`deploy/.env.example` または `deploy/config.example.yaml` を使用してください。秘密情報をコミットしないでください。

| Variable | Purpose |
| --- | --- |
| `SERVER_PORT` | HTTP ポート（既定 `8080`） |
| `SERVER_MODE` | 例: `debug` |
| `RUN_MODE` | `standard` または `simple` |
| `DATABASE_HOST` / `DATABASE_PORT` / `DATABASE_USER` / `DATABASE_PASSWORD` / `DATABASE_DBNAME` | PostgreSQL 接続 |
| `REDIS_HOST` / `REDIS_PORT` / `REDIS_PASSWORD` / `REDIS_DB` | Redis 接続 |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | 自動セットアップ時の管理者 |
| `JWT_SECRET` | JWT 署名秘密鍵 |
| `TOTP_ENCRYPTION_KEY` | 任意の TOTP 暗号化鍵 |
| `XAI_GROK_CLI_VERSION` | 任意の Grok CLI クライアント識別子。受け入れ可能な最低バージョンは `0.2.114` |
| `TZ` | タイムゾーン |

現時点で `MODURELAY_` プレフィックスの環境変数は未実装です。[BRANDING.md](BRANDING.md) を参照。

#### OpenAI Responses WebSocket の接続制限

`gateway.openai_ws` はクライアント側 Responses WebSocket の接続時間と総接続数を制限します。
ターン終了時に解放されるユーザー・アカウントの同時実行枠とは独立した制限です。

```yaml
gateway:
  openai_ws:
    client_first_message_timeout_seconds: 30
    ingress_inter_turn_idle_timeout_seconds: 300
    max_ingress_connections_per_api_key: 64
```

最初のメッセージの受信・解凍全体にタイムアウトが適用され、HTTP bridge の経路選択より先に動作します。
低速回線や大きなコンテキストでは 120–300 秒へ調整できます。ターン間のアイドル制限と接続数制限は
`0` で無効化できます。接続数は共有 Redis の 60 秒リースで調整し、20 秒ごとに更新します。
リース期間内に更新を確認できないプロセスは接続を閉じます。クラスタの各インスタンスで Redis を共有してください。

アカウントの `http_bridge` には `gateway.openai_ws.mode_router_v2_enabled`
（環境変数 `GATEWAY_OPENAI_WS_MODE_ROUTER_V2_ENABLED=true`）が必要です。
全体設定 `GATEWAY_OPENAI_WS_FORCE_HTTP=true` はこのルーターを有効にせずに上流 HTTP/SSE を選べます。
クライアント側プロトコルは保持されます。上流 HTTP/2 は `gateway.openai_http2.enabled` で個別に設定します。
アップグレードやコンテナ再作成後も読み込まれるよう、設定は `.env` または `config.yaml` に保存してください。

#### 初期管理者の作成

初期管理者は Web ウィザード、CLI `--setup`、または `AUTO_SETUP=true` で作成します。
Compose の例では自動セットアップが有効で、`ADMIN_EMAIL` / `ADMIN_PASSWORD` を使用します。
省略時の生成済み認証情報は初回起動ログに出力されます。旧 YAML フィールド
`default.admin_email` / `default.admin_password` はアカウントを作成しません。
ソースから起動する場合は先に setup を完了してください。既存の `config.yaml` があると初回 Web ウィザードは省略されます。

## Deployment

| Method | Notes |
| --- | --- |
| Docker Compose（ソースビルド） | 公式イメージ公開までは `deploy/docker-compose.dev.yml` を推奨 |
| Docker image build | ルート `Dockerfile` |
| Linux / systemd | `deploy/` 配下の unit。ModuRelay への改名は未完了 |
| Source run | `go run` / `make -C backend build` + フロントエンドビルド |

> *translation pending:* 正式なバイナリ / パッケージ / イメージ改名の進捗は [BRANDING.md](BRANDING.md) を正とします。

## Roadmap

計画（未実装として明示）:

- ModuRelay ブランド資産とデプロイ識別子の移行完了
- マルチテナント
- Langflow 連携ガイド
- ComfyUI 向けワークフロー接続パターン
- より高度なモデルルーティング戦略
- コスト分析
- 企業向けプライベート導入パッケージ
- Provider / プラグイン拡張点

## Security and compliance

これは ModuRelay プロジェクトとしての注意事項です。上流の商用認可に関する主張を再掲するものではありません。デプロイ前に [Important notice](#important-notice) を確認してください。

## Sponsors

上流 Sub2API のスポンサー広告・招待コード・プロモーションはここに転載しません。これらは ModuRelay のスポンサー関係を表すものではありません。

上流のスポンサー情報は [Sub2API リポジトリ](https://github.com/Wei-Shaw/sub2api) を参照してください。

## Contact

- GitHub Issues: [lien0219/modurelay/issues](https://github.com/lien0219/modurelay/issues)
- Repository: [lien0219/modurelay](https://github.com/lien0219/modurelay)

現時点で ModuRelay 専用の公式サイト、メール、Discord、チャットグループは公開していません。

## License and attribution

- [LICENSE](LICENSE)（GNU LGPL v3）に従います
- 上流の著作権とライセンス表示を保持します
- ModuRelay 固有の変更は [NOTICE.md](NOTICE.md) と [CUSTOM_CHANGELOG.md](CUSTOM_CHANGELOG.md) を参照
- `LICENSE` と上流著作権表示を削除しないでください
- ModuRelay は Sub2API 上流と公式な所属関係を持ちません
```bash
export ANTHROPIC_BASE_URL="http://localhost:8080/antigravity"
export ANTHROPIC_AUTH_TOKEN="sk-xxx"
```

### ハイブリッドスケジューリングモード

Antigravity アカウントはオプションの**ハイブリッドスケジューリング**をサポートしています。有効にすると、汎用エンドポイント `/v1/messages` および `/v1beta/` も Antigravity アカウントにリクエストをルーティングします。

> **⚠️ 警告**: Anthropic Claude と Antigravity Claude は**同じ会話コンテキスト内で混在させることはできません**。グループを使用して適切に分離してください。

---

## OpenAI 画像モデル

`gpt-image-2.6-flare` と `gpt-image-2.6-sunburst` を既存の 2.5 モデルおよび
2.5 の `2026-09-08` スナップショットに追加し、`/v1/images/generations` と
`/v1/images/edits` で利用できます。明示された `complexity`（`low` / `medium` / `high`）を保持し、
省略時には既定値を追加しません。quality、カスタムサイズ、usage の詳細も転送します。

OAuth / Setup Token の 1.5、2、2.5、2.6 画像リクエストは Codex ネイティブ Images エンドポイントを使用します。
旧モデルは 404 / 405 で Responses にフォールバックできますが、2.6 はモデルと complexity の意味を保持するため
フォールバックしません。他のモデルは Responses の `image_generation` ツールを使用し、
`SUB2API_IMAGES_MAIN_MODEL` はこのブリッジのテキストモデルだけを変更します。
ネイティブ編集は JSON / multipart の markup、GIF フレーム、SVG author の各パラメータを保持します。
出力形式の利用可否は上流のアカウントとエンドポイントに依存します。
ストリーミング編集への完全な JSON 応答は usage を保持した完了イベントに変換します。

無制限アカウントには新モデルが表示されます。明示的なアカウントマッピングやグループ許可リストには
2.6 の 2 モデルを管理者が追加してください。保存済み権限は拡大しません。
動的価格が利用できない場合はテキスト・画像・キャッシュ入力と画像出力の組み込み単価を使用します。
画像単位またはトークン単位の課金は従来のグループ・チャネル設定に従います。
新しいマイグレーションや環境変数は不要です。

## プロジェクト構成

```
modurelay/
├── backend/                  # Go バックエンドサービス
│   ├── cmd/server/           # アプリケーションエントリ
│   ├── internal/             # 内部モジュール
│   │   ├── config/           # 設定
│   │   ├── model/            # データモデル
│   │   ├── service/          # ビジネスロジック
│   │   ├── handler/          # HTTP ハンドラー
│   │   └── gateway/          # API ゲートウェイコア
│   └── resources/            # 静的リソース
│
├── frontend/                 # Vue 3 フロントエンド
│   └── src/
│       ├── api/              # API 呼び出し
│       ├── stores/           # 状態管理
│       ├── views/            # ページコンポーネント
│       └── components/       # 再利用可能なコンポーネント
│
└── deploy/                   # デプロイファイル
    ├── docker-compose.yml    # Docker Compose 設定
    ├── .env.example          # Docker Compose 用環境変数
    ├── config.example.yaml   # バイナリデプロイ用フル設定ファイル
    └── install.sh            # ワンクリックインストールスクリプト
```

## スター履歴

<a href="https://star-history.dera.page/#Wei-Shaw/sub2api&Date">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://star-history.dera.page/svg?repos=Wei-Shaw/sub2api&type=Date&theme=dark" />
   <source media="(prefers-color-scheme: light)" srcset="https://star-history.dera.page/svg?repos=Wei-Shaw/sub2api&type=Date" />
   <img alt="Star History Chart" src="https://star-history.dera.page/svg?repos=Wei-Shaw/sub2api&type=Date" />
 </picture>
</a>

---

## ライセンス

本プロジェクトは [GNU Lesser General Public License v3.0](LICENSE)（またはそれ以降のバージョン）の下でライセンスされています。

Copyright (c) 2026 Wesley Liddick

---

<div align="center">

**このプロジェクトが役に立ったら、ぜひスターをお願いします！**

</div>
