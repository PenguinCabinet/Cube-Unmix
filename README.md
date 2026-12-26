# Cube-Unmix

白いスタジオで遊ぶ、Go製の3×3キューブのシミュレーター。WindowsではCGO不要。

```powershell
$env:CGO_ENABLED = "0"
go run .
```

起動するとネイティブのゲームウィンドウが開く。キューブを左ドラッグすると、色面・縁・隙間のどこからでも層が回る。右ドラッグはキューブ上でも背景でも視点を回す。背景の左ドラッグでは何も起きない。矢印キーは視点を動かす。たとえば `↑` では上から、`→` では右に回り込んで見る。`U D L R F B M E S` で一手、`Shift` と組み合わせると逆回転。

## HTTP / MCP

ゲームと一緒に起動するHTTPサーバーは `http://127.0.0.1:38473` で受け付け、ゲーム画面と同じ状態を操作する。GUIなしでHTTPだけを起動する場合は `go run . serve`。`CUBE_UNMIX_PORT` でポートを変える場合は、HTTPサーバーとMCPサーバーの両方に同じ値を設定する。

| エンドポイント | 用途 |
| --- | --- |
| `GET /scene` | `scene`（`title` / `game`）、詳細な `screen`、利用可能な `action`、`cube` |
| `GET /cube` | その時点の手のリストと色配置。タイトルでは両方 `null`、回転中の手のリストは `[]` |
| `POST /cube` | `{"action":0}` のように一覧の **0始まり**のインデックスで一手を適用。誤ったインデックスは `400`、操作できない状態では `409` |
| `POST /scene` | `{"action":"free"}` など。`free`、`timed`、`settings`、`title`、`reset` を画面に応じて使用 |
| `POST /settings` | `{"motion":false}` でアニメーションを無効化 |

`cube` は `[面][行][列]` の 6×3×3 配列。面と色番号は `R / L / U / D / F / B` の順（赤・オレンジ・白・黄・緑・青）。各面を外側から見た向きで格納する。上面の上端は背面側、下面の上端は正面側。

このディレクトリを開いたOpenCodeでは、更新版のゲームを起動すると `cube_unmix` のMCPツールを利用できる。

1. `get_cube` で現在の盤面を取得する。ゲームを開始していなければ `change_scene({"action":"free"})`。開始・リセット操作は、シャッフルの完了を待ってから応答する。
2. 解法計算には `facelets` を使える。`URFDLB` 順の54文字で、各文字は現在の中心色を基準にした面名。
3. `move_cube({"move":"R'","expected_revision":123})` のように、直前の `revision` を指定して一手ずつ実行する。回転が適用された後に `move`、更新後の盤面、次の `revision` が返る。2回転は同じ90°回転を2回呼ぶ。既存の `{"action":0}` 形式も利用できる。

`get_cube` は既定で操作可能になるまで待つ。アニメーション途中を読みたい場合は `{"wait":false}`。`stale_revision` は盤面が先に変わり、その呼び出しでは手を適用しなかったことを示す。接続切断などで結果が不明な場合も、手を再送する前に `get_cube` で確認する。

編集可能なBlender素材は `model/cube-unmix.blend`、ゲーム用GLBは `model/studio.glb`。UXの検討内容は [docs/UX調査.md](docs/UX調査.md)。
