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

このディレクトリを開いたOpenCodeでは、HTTPサーバーを起動すると `cube_unmix` のMCPツールが利用できる。`get_scene` → `change_scene` → `get_cube` → `move_cube` の順で操作できる。

編集可能なBlender素材は `model/cube-unmix.blend`、ゲーム用GLBは `model/studio.glb`。UXの検討内容は [docs/UX調査.md](docs/UX調査.md)。
