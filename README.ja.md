# hitoiki

[English](README.md)

ターミナルに、ドット絵の雨・雪・星空を映す CLI。コマンドを 1 つ打つと、ターミナルの画面がそのまま夜の景色になる。

![左のペインでコマンドを打つと、右のペインに街の雨、寺の雪、駅の星空が順に映る](docs/demo.ja.gif)

- 雨の夜は濡れた路面に街の明かりが映り、雪の夜は屋根や地面に少しずつ積もる。降り方を弱めていくと、やんで月と天の川が出る
- 背景は街・山と田んぼ・海・工場地帯・寺・駅。工場の炎は星空のときだけ燃え、駅の奥の高架にはときどき新幹線が通る。駅に並ぶ電車は、首都圏か関西の実際の路線の色で、どちらになるかは起動のたびに変わる
- `enter` で雷が落ちる。星空では星が流れる
- `q` で終わり、元の画面に戻る
- [OSC 7577](https://www.superlogical.com/rex/docs/build/program-resume) に対応したターミナルでは、ターミナルを落として起動し直しても元の背景や天気の設定のまま再開する
- 軽いので、作業の横で出したままにできる。メモリは約 23MB、CPU は 120×40 の画面で 1 コアの 6% 以下（Apple M4 Max・24fps での実測。ターミナルが描画に使う分は含まない）

## インストール・起動

macOS と Linux では [Homebrew](https://brew.sh/) で入れられる。

```sh
brew install sho-hata/tap/hitoiki
```

Go 1.27 以降があれば、`go install` でも入る。

```sh
go install github.com/sho-hata/hitoiki@latest
```

`$(go env GOPATH)/bin` に入るので、そこに PATH を通しておく。

ビルド済みの実行ファイル（macOS / Linux / Windows）は [リリースページ](https://github.com/sho-hata/hitoiki/releases) にある。GitHub Actions でビルドし、どのソースとワークフローから作ったかの証明書を付けてある。[GitHub CLI](https://cli.github.com/) で検証できる。

```sh
gh attestation verify hitoiki_v1.0.0_darwin_arm64.zip --repo sho-hata/hitoiki \
  --signer-workflow sho-hata/hitoiki/.github/workflows/release-build.yaml
```

```sh
hitoiki                 # 雨
hitoiki -snow           # 雪
hitoiki -stars          # 星空
hitoiki -thunder        # 雷雨
hitoiki -snow -thunder  # 雪の雷
hitoiki -bg sea -stars  # 海の星空
```

### 更新

新しい版が出ていると、キーの案内のすぐ上に `update available` と薄く出る（幅が狭いときは出ない。更新まわりの表示は英語だけ）。次のコマンドで入れ替えられる。

```sh
hitoiki -update
```

Homebrew で入れたものは `brew upgrade` で、それ以外はリリースの配布物をダウンロードし、`SHA256SUMS` と照らし合わせてから入れ替える。

起動のたびに、最新の版を GitHub に問い合わせている。止めるには、環境変数 `HITOIKI_NO_UPDATE_CHECK` に `1` などの値を入れる。

## 操作

起動したあとは、キー入力だけで天気も背景も変えられる。

![キー入力だけで、街の雨と雷から雪、田んぼの吹雪、海の嵐、星空へと変わり、工場、寺、駅を巡る](docs/keys.ja.gif)

| キー | 動き |
|---|---|
| `b` | 背景を街 → 山と田んぼ → 海 → 工場地帯 → 寺 → 駅の順に切り替える |
| `s` | 雨と雪を切り替える（積もった雪は、雨で解ける） |
| `t` | 雷を付ける / 消す |
| `enter` | その場で雷を落とす。星空では星を流す |
| `↑` `↓`（`k` `j`） | 強く / 弱く（0〜5）。0 で雨も雪もやんで星空になり、強くすると元の天気に戻る。雨の 5「嵐」では、雷を付けなくても時々落ちる |
| `←` `→`（`h` `l`） | 風を左へ / 右へ |
| `space` | 一時停止 |
| `q` `esc` `Ctrl-C` | 終了 |

今の天気と使えるキーは、画面の一番下にいつも薄く出ている（幅が狭いときは天気だけ）。星空では、`s`・`t`・風のキーは効かず、案内からも消える。積もった雪は残る。

## オプション

| オプション | 既定 | 内容 |
|---|---|---|
| `-bg PLACE` | `city` | 背景。`city`（街）/ `paddy`（山と田んぼ）/ `sea`（海）/ `factory`（工場地帯）/ `temple`（寺）/ `station`（駅） |
| `-snow` | なし | 雨の代わりに雪を降らせる |
| `-thunder` | なし | 雷を落とす。`-snow` と一緒に使える |
| `-level 0..5` | 3 | 降り方の強さ。0 は星空。`-thunder` のときは強いほど雷も増える |
| `-stars` | なし | 星空にする。`-level 0` と同じ（`-level` より優先）。`-snow` と一緒に使うと、雪の積もった星空になる |
| `-wind -3..3` | 1 | 風。マイナスは左、プラスは右 |
| `-fps 1..60` | 24 | 1 秒あたりのコマ数 |
| `-seed N` | ランダム | 景色を決める数。同じ数と同じ画面サイズなら同じ景色になる |
| `-color MODE` | `auto` | `truecolor` / `256` / `auto`（`COLORTERM` を見て決める） |
| `-lang MODE` | `auto` | 画面・使い方・エラーの言語。`en` / `ja` / `auto`（`LC_ALL`・`LC_MESSAGES`・`LANG` を見て、日本語の設定なら日本語、ほかは英語） |
| `-update` | なし | 新しい版が出ていれば入れ替えて、終了する |

80×24 以上の画面を想定している。256 色では紺色を出せず、夜空が灰色になる。SSH 越しなどで描画が重いときは `-fps` を下げる。

雷が落ちると画面が少し光る。まぶしくならないよう光は弱めにしているが、`enter` で続けて落とせるので、光の点滅が苦手な人は注意すること。

## 仕組み

上半分のブロック（`▀`）の文字色と背景色を塗り分けて、1 文字を縦 2 ピクセルとして使う。画像は使わず、文字だけで描いている。

## ライセンス

[MIT](LICENSE)
