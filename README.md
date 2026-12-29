# awsume-go

[AWSume](https://github.com/trek10inc/awsume) の操作感を引き継ぐ非公式の Go 実装。現在は [初版の計画](https://github.com/ryder472/awsume-go/issues/7) に沿って、credsd と AWS マネジメントコンソールの連携を検証しています。

- [検証用コマンドと実機確認の手順](poc/console/README.md)
- [認証経路ごとの調査結果](docs/research/compatibility-matrix.md)
- [TDD の開発手順](AGENTS.md) と [検証用テストリスト](poc/console/TESTLIST.md)

Go 1.25 以上と macOS または Linux で以下を実行します。テストは一時ディレクトリ内の設定、模擬コマンド、模擬 HTTP 応答を使用します。AWS アカウントは不要です。

```sh
go test ./...
go vet ./...
go build ./...
```
