# credsd とコンソール認証の互換性調査（#1）

**SDK による取得と Federation による受理は別の判定になる。** credsd が返す形式だけでは、元の STS 操作やロールチェーンの有無は特定できない。認証に失敗しても別プロファイルや追加のロールを自動で選ばない。

| 認証経路 | 仕様に基づく判断 | 自動テストの範囲 | AWS 実機 |
| --- | --- | --- | --- |
| credsd → Federation | 元セッションの発行経路に依存 | work の取得・本人確認・交換・起動 | 未検証 |
| credsd → AssumeRole → Federation | 権限と信頼関係が必要。期間指定を省く | dev の STS リクエストと本人確認、交換処理は単体で確認 | 未検証 |
| credsd (SSO) → Federation | SSO 由来の受理可否を要確認 | 共通 JSON の読み込みのみ | 未検証 |
| credsd (SSO) → AssumeRole → Federation | ロールチェーンの制約を確認 | 共通の STS リクエストのみ | 未検証 |
| IAM → GetSessionToken → Federation | AWS のカスタム URL 手順の対象外。直接利用を前提にしない | 発行処理は対象外 | 未検証 |
| IAM → GetSessionToken → AssumeRole → Federation | 一時キー起点なので期間指定を省く | 共通の STS リクエストのみ | 未検証 |
| IAM → AssumeRole → Federation | AWS が案内する方式 | 長期キー起点は PoC 対象外 | 未検証 |

[実機での比較方法](../../poc/console/README.md)では、直接利用と明示したロールの結果を別々に記録する。

## 実装上の根拠

- [credsd の get.rs](https://github.com/aws/credential-daemon/blob/f499ab1408bac19407a984424500267d93c95d0f/crates/credsd-core/src/get.rs#L104-L113) は AWS の一時キーを Version 1 の credential_process JSON に変換する。トークン単体はこの形式で使えない。プレビュー版のソケットには依存しない。
- [SDK の processcreds](https://github.com/aws/aws-sdk-go-v2/blob/credentials/v1.22.4/credentials/processcreds/provider.go) は子プロセスの標準エラーを継承し、JSON の解析エラーに出力内容を含める。PoC は標準エラーを破棄し、固定のエラーに置換する。対話認証は事前に済ませる。
- [AWS のカスタム URL 手順](https://docs.aws.amazon.com/IAM/latest/UserGuide/id_roles_providers_enable-console-custom-url.html) は一時キー起点の AssumeRole で DurationSeconds を指定した場合の Federation 失敗を明記している。[SDK の標準ロールプロバイダー](https://github.com/aws/aws-sdk-go-v2/blob/credentials/v1.22.4/credentials/stscreds/assume_role_provider.go#L285) は既定でもこれを設定する。PoC は STS を直接呼び、この項目を送らない。ロールチェーンは最長 1 時間。Federation 側の SessionDuration も省略する。
- [Console Plugin](https://github.com/trek10inc/awsume-console-plugin/blob/28797b2f936a0e904eb8f4d4c7534dfcc6ad448b/console.py#L222) と [Granted](https://github.com/common-fate/granted/blob/dca360dbb6cbe9997dc7979b0d8801e5468f7565/pkg/console/aws.go#L55) はセッションをクエリに入れて交換する。PoC は AWS がサポートする HTTPS POST を使用し、リダイレクトを拒否する。発行されたログイン URL は 15 分間有効で、ブラウザのセッション有効期間とは異なる。
