# Cube-Unmix

Go製の3×3キューブのシミュレーター。

実装してあるゲームモードは下記のとおりです。

* 自由に遊べるフリーモード
* 5分間でたくさん解いて、解いた数を計測する「5分はや解きモード」

http操作とMCPサーバーを実装してあるので、LLMやプログラムに解かせることもできます。

```powershell
go run .
```
## 操作方法
左クリックでキューブを動かし、右クリックで視点移動。

キーボードでも操作できる。     
矢印キーは視点を動かす。たとえば `↑` では上から、`→` では右に回り込んで見る。     
`U D L R F B M E S` で回転、`Shift` と組み合わせると逆回転。     

## HTTP / MCP
[HTTP / MCPの詳細はこちら](./docs/http-and-MCP.md)

## 5分はや解きとランキング

持ち時間は操作できる間だけ減ります。シャッフル、層の回転、成功表示中は時計が止まります。完走した記録はタイトルの **Leaderboard** に表示されます。解けた数だけで順位を決め、同じ数は同順位です。

HTTP/MCPで5分モードを開始した場合や、プレイ中に一度でもゲームAPIを呼んだ場合は、状態取得だけでもAI部門に入ります。それ以外は人間部門です。ランキングはユーザー設定フォルダーの `Cube-Unmix/leaderboard.json` に保存します。`CUBE_UNMIX_DATA_DIR` で保存先を変更できます。

## Pythonソルバー

ゲーム起動後、HTTPで現在のキューブを取得して解きます。LLMは使わず、Kociembaの二段階探索で同じ盤面に同じ手順を返します。

```powershell
python -m pip install -r algorithm-solver/requirements.txt
python algorithm-solver/solve.py
```

手順だけ表示するには `--plan-only`、接続先を変えるには `--url` を使います。
