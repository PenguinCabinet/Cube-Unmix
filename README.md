# Cube-Unmix

![into](/img/AI_playing.gif)

[ダウンロード(Download)](https://github.com/PenguinCabinet/Cube-Unmix/releases/latest)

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
