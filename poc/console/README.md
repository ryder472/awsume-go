# コンソール認証の検証手順

商用 AWS の検証用アカウントを使う。認証情報を取得し、STS で本人確認して、AWS からサインイントークンを取得する。シェルの環境変数や AWS 設定ファイルを変更しない。

## 準備

1. Go 1.25 以上、AWS CLI、[credsd](https://github.com/aws/credential-daemon/blob/main/docs/getting-started.md) を用意し、work のログインを済ませる。導入版と認証方式（SSO など）を控える。
2. テスト用の設定ファイルを用意する。下のアカウント番号とロールは、work が AssumeRole できる検証先に置き換える。credential_process はシェル経由で実行するため、信頼できる設定だけを使う。
3. AWS_CONFIG_FILE で設定ファイルを、必要に応じて AWS_SHARED_CREDENTIALS_FILE で空の検証用ファイルを指定する。既存の同名プロファイルやキーを混ぜない。

```ini
[profile work]
region = ap-northeast-1
credential_process = creds get --credential work --format credential-process

[profile dev]
source_profile = work
role_arn = arn:aws:iam::111111111111:role/Dev
```

## 実行

リポジトリのルートで、まずブラウザを開かずに試す。どちらも実際の AWS に接続する。

```sh
go run ./poc/console --profile work
go run ./poc/console --profile dev
```

成功時の OK はトークンの取得までを示す。次に、成功した経路だけを個別に試す。CLI の本人確認結果はローカルでのみ参照し、ブラウザ右上のアカウントとロール名を照合する。セッション名は異なる場合がある。

```sh
aws sts get-caller-identity --profile work
go run ./poc/console --profile work --open

aws sts get-caller-identity --profile dev
go run ./poc/console --profile dev --open
```

**注意**　--open は macOS の open または Linux の xdg-open にログイン URL を引数で渡す。プロセス一覧、ブラウザ履歴や端末監視から参照され得るため、信頼できる個人環境でのみ実施する。既存のコンソールセッションに影響し得る。起動コマンドの成功だけではログイン成功を判定できない。

## 記録と切り分け

| credsd 版・認証方式 | 経路 | 取得 | AssumeRole | GetCallerIdentity | getSigninToken | 画面の一致 |
| --- | --- | --- | --- | --- | --- | --- |
| 未記入 | work | 未 | 対象外 | 未 | 未 | 未 |
| 未記入 | dev | 未 | 未 | 未 | 未 | 未 |

- 最初に失敗した段階と、後続の未実行を区別する。Issue には成否と HTTP ステータスのみを記載し、識別子や URL、キー、トークン、画面キャプチャを貼らない。
- credential_process の失敗時は daemon の稼働とログイン状態を確認する。AssumeRole の失敗時は権限と信頼ポリシーを確認する。Federation が拒否した場合は元の発行経路を記録し、許可済みの dev があれば別途比較する。
- daemon 停止の試験は普段のサービスを止めず、検証用設定の取得コマンドを false に差し替える。ブラウザが開かず非ゼロで終了することを確認する。
- 対象は credential_process 直結と、その上の 1 段のロールのみ。独自の期間、MFA 指定、外部 ID、セッション名には未対応。直接利用時は本人確認 API の応答を検査し、dev ではロールとアカウントも照合する。

[認証経路別の制約と根拠](../../docs/research/compatibility-matrix.md)
