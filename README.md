# goda-kasane

[kasane](https://github.com/gw31415/kasane)(Migemo とローマ字読みに対応した
Rust の日本語 fuzzy 検索エンジン)を Go から呼ぶためのパッケージです。
[goda.vim](https://github.com/Shougo/goda.vim) のプラグインのように、Go で
ビルドする 1 つのバイナリに検索エンジンを組み込む用途を想定しています。

サーバーや stdio 経由の別プロセスは使いません。kasane の C ABI
(`kasane-ffi`)を各プラットフォーム向けの静的ライブラリにしてこのリポジトリに
同梱しており、cgo でそのままリンクします。Rust のツールチェーンは不要です。

## 必要なもの

- Go 1.24 以降
- cgo が使える C コンパイラ(Linux は gcc か clang、macOS は Xcode Command
  Line Tools)。`CGO_ENABLED=0` ではビルドできません。

対応プラットフォーム:

| GOOS/GOARCH  | ライブラリ                          |
| ------------ | ----------------------------------- |
| linux/amd64  | `lib/linux_amd64/libkasane_ffi.a`   |
| linux/arm64  | `lib/linux_arm64/libkasane_ffi.a`   |
| darwin/arm64 | `lib/darwin_arm64/libkasane_ffi.a`  |

## 使い方

```sh
go get github.com/gw31415/goda-kasane
```

```go
import kasane "github.com/gw31415/goda-kasane"

engine, err := kasane.New(kasane.Options{
	Expander: kasane.RomanKana, // ローマ字入力をかなとして照合(既定)
})
if err != nil {
	return err
}
defer engine.Close()

src, err := engine.Source("buffer")
if err != nil {
	return err
}
defer src.Close()

_, err = src.Upsert(
	kasane.Item{Key: "1", Fields: []kasane.Field{kasane.Text("line", "今日は簡単な検索")}},
	kasane.Item{Key: "2", Fields: []kasane.Field{kasane.Text("line", "かんたんに探す")}},
)
if err != nil {
	return err
}
if err := src.SetState(kasane.SourceReady, ""); err != nil {
	return err
}

snap, err := engine.Search(ctx, "kantan")
if errors.Is(err, kasane.ErrSuperseded) {
	return nil // もっと新しいクエリが投げられた
}
if err != nil {
	return err
}
for _, r := range snap.Results {
	for _, h := range r.Highlights {
		// h.Field の h.ValueIndex 番目の値の [h.Start, h.End) バイトが一致箇所
	}
}
```

- `Search` はクエリを設定し、そのクエリの結果が確定したスナップショットを
  待って返します。入力のたびに呼ぶ使い方では、後から来たクエリに置き換えられた
  古い呼び出しが `ErrSuperseded` を返します。
- 途中経過も表示したいときは `Subscribe` と `SetQuery` を使い、
  `Subscription.Next` で届くスナップショットを順に描画します
  (`Snapshot.Complete` が立つまで部分的な結果が届きます)。
- 項目の追加・更新・削除は `Source.Upsert` / `Remove` / `Apply`、一括の
  入れ替えは `Source.Replace`(`ReplaceLive` か `ReplaceAtomic`)です。
- Migemo を使うときは `Expander: kasane.Migemo` と、compact 辞書のパスを
  `Dictionary` に渡します。辞書は同梱していません。
- 本文の漢字に読みを付けるときは、Lindera の IPADIC 辞書
  ([lindera の Release](https://github.com/lindera/lindera/releases) の
  `lindera-ipadic-*.zip` を展開したディレクトリ)を `ReadingDictionary` に
  渡します。`kensa` で「検索」、`atukai` で「扱い」全体のように、読みの
  どの途中までの入力でも語に届き、Migemo 辞書がなくても漢字にマッチします。

`Engine`・`Source`・`Subscription` は複数の goroutine から使えます。

## kasane の更新

`KASANE_REF` に、同梱しているライブラリのビルド元になった kasane のコミットが
書かれています。ライブラリを作り直すには:

- Actions の **Build kasane** を「Run workflow」で実行し、kasane のブランチ・
  タグ・コミットを指定する(空なら `KASANE_REF`)。または
- `KASANE_REF` を書き換えて main に push する。

ワークフローが 3 プラットフォームの `libkasane_ffi.a` をビルドしてテストし、
`lib/`・`include/kasane.h`・`KASANE_REF`・`THIRD_PARTY_LICENSES.md` を
更新するコミットを main に積みます。ライブラリは 1 つあたり数 MB なので、
更新を重ねるとリポジトリの履歴はその分だけ大きくなります。

## ライセンス

MIT。同梱の静的ライブラリに含まれる kasane と、その依存のライセンス表示は
[THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md) にあります。
