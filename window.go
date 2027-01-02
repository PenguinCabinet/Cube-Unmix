package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	etext "github.com/hajimehoshi/ebiten/v2/text/v2"
	shape "github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/gofont/goregular"
)

var (
	paper   = color.RGBA{242, 245, 246, 255}
	ink     = color.RGBA{0, 0, 0, 255}
	accent  = color.RGBA{0, 95, 73, 255}
	white   = color.RGBA{255, 255, 255, 255}
	palette = [6]point{
		{.69, .035, .065}, {.92, .22, .035}, {.84, .85, .88},
		{.91, .67, .045}, {.025, .46, .24}, {.035, .23, .72},
	}
)

type projected struct{ x, y, depth float64 }

type triangle struct {
	screen [3]projected
	shade  [3]byte
}

type cubeHit struct {
	center point
	normal point
	layer  vector
}

type button struct {
	action, label string
	rect          image.Rectangle
	disabled      bool
}

type gesture struct {
	x, y     int
	revision int64
	button   ebiten.MouseButton
	hit      *cubeHit
}

type window struct {
	state                 *service
	font, heading         *etext.GoTextFaceSource
	body, sticker         mesh
	surface, shadow       *ebiten.Image
	depth                 []float32
	pixels                []byte
	width, height         int
	yaw, elevation, zoom  float64
	framing               float64
	previousScreen        string
	boardPage, boardPages int
	boardMode             string
	gesture               *gesture
	project               func(point) projected
	camera                point
	ray                   func(float64, float64) point
	cubeHeight            float64
	triangles             []triangle
}

func newWindow(state *service) (*window, error) {
	body, sticker, err := loadMeshes(studioGLB)
	if err != nil {
		return nil, err
	}
	font, err := etext.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		return nil, err
	}
	bodyFont := font
	for _, path := range []string{
		filepath.Join(os.Getenv("WINDIR"), "Fonts", "YuGothM.ttc"),
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/System/Library/Fonts/ヒラギノ角ゴシック W3.ttc",
	} {
		if data, err := os.ReadFile(path); err == nil {
			if fonts, err := etext.NewGoTextFaceSourcesFromCollection(bytes.NewReader(data)); err == nil && len(fonts) > 0 {
				bodyFont = fonts[0]
				break
			}
		}
	}
	shadow := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := range 128 {
		for x := range 128 {
			radius := math.Hypot(float64(x)-64, float64(y)-64) / 64
			alpha := uint8(62 * math.Pow(max(0, 1-radius), 1.7))
			shadow.Set(x, y, color.NRGBA{43, 66, 87, alpha})
		}
	}
	return &window{
		state: state, body: body, sticker: sticker,
		shadow: ebiten.NewImageFromImage(shadow), font: bodyFont, heading: font,
		width: 1040, height: 720, yaw: .63, elevation: .46, zoom: 1,
	}, nil
}

func (w *window) Layout(width, height int) (int, int) {
	w.width, w.height = max(1, width), max(1, height)
	return w.width, w.height
}

func (w *window) buttons(g game) []button {
	edge := 42
	switch g.screen {
	case "title":
		y := w.height/2 - 12
		return []button{
			{"free", "フリーモード", image.Rect(edge, y, edge+242, y+42), false},
			{"timed", "5分はや解きモード", image.Rect(edge, y+49, edge+242, y+91), false},
			{"time_attack", "タイムアタック", image.Rect(edge, y+98, edge+242, y+140), false},
			{"settings", "設定", image.Rect(edge, y+147, edge+242, y+189), false},
			{"leaderboard", "Leaderboard", image.Rect(edge, y+196, edge+242, y+238), false},
		}
	case "game":
		items := []button{{"title", "タイトルへ", image.Rect(w.width-154, edge, w.width-42, edge+42), false}}
		if g.mode == "free" {
			items = append(items, button{"reset", "リセット", image.Rect(w.width-275, edge, w.width-163, edge+42), !g.ready()})
		}
		return items
	case "settings":
		label := "アニメーション：オフ"
		if g.motion {
			label = "アニメーション：オン"
		}
		return []button{
			{"motion", label, image.Rect(edge, w.height/2+20, edge+250, w.height/2+62), false},
			{"title", "タイトルへ", image.Rect(edge, w.height/2+74, edge+150, w.height/2+116), false},
		}
	case "result":
		return []button{{"title", "タイトルへ", image.Rect(edge, w.height/2+105, edge+150, w.height/2+147), false}}
	case "leaderboard":
		return []button{
			{"title", "タイトルへ", image.Rect(w.width-154, edge, w.width-42, edge+42), false},
			{"board_timed", "5分はや解き", image.Rect(edge, 100, edge+142, 142), false},
			{"board_attack", "タイムアタック", image.Rect(edge+150, 100, edge+292, 142), false},
			{"board_prev", "前へ", image.Rect(w.width-206, w.height-64, w.width-128, w.height-22), w.boardPage == 0},
			{"board_next", "次へ", image.Rect(w.width-120, w.height-64, w.width-42, w.height-22), w.boardPage+1 >= w.boardPages},
		}
	}
	return nil
}

func (w *window) Update() error {
	now := time.Now()
	w.state.mu.Lock()
	defer w.state.mu.Unlock()
	g := &w.state.game
	g.tick(now)
	if g.screen != w.previousScreen {
		w.gesture = nil
		w.boardPage = 0
		if g.screen != "game" {
			w.yaw, w.elevation, w.zoom = .63, .46, 1
		}
		w.previousScreen = g.screen
	}
	x, y := ebiten.CursorPosition()
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		for _, button := range w.buttons(*g) {
			if image.Pt(x, y).In(button.rect) {
				if !button.disabled {
					switch button.action {
					case "motion":
						g.motion = !g.motion
					case "board_prev":
						w.boardPage--
					case "board_next":
						w.boardPage++
					case "board_timed":
						w.boardMode, w.boardPage = "timed", 0
					case "board_attack":
						w.boardMode, w.boardPage = "time_attack", 0
					default:
						g.change(button.action, now)
					}
				}
				return nil
			}
		}
		if g.ready() && !ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) {
			if hit := w.pickCube(x, y); hit != nil {
				w.gesture = &gesture{x, y, g.revision, ebiten.MouseButtonLeft, hit}
			}
		}
	}
	if g.screen != "game" {
		if g.screen != "title" && inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			g.change("title", now)
		}
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.change("title", now)
		return nil
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		w.gesture = &gesture{x, y, g.revision, ebiten.MouseButtonRight, nil}
	}
	if drag := w.gesture; drag != nil {
		if inpututil.IsMouseButtonJustReleased(drag.button) {
			w.gesture = nil
			if drag.hit != nil && drag.revision == g.revision && g.ready() {
				w.finishDrag(g, *drag, x, y, now)
			}
		} else if drag.hit == nil && ebiten.IsMouseButtonPressed(drag.button) {
			w.orbit(float64(x-drag.x)*.008, float64(y-drag.y)*.008)
			drag.x, drag.y = x, y
		}
	}
	_, wheel := ebiten.Wheel()
	if wheel != 0 {
		w.zoom = min(1.5, max(.83, w.zoom*math.Exp(-wheel*.07)))
	}
	for _, arrow := range []struct {
		key    ebiten.Key
		dx, dy float64
	}{
		// Keys move the viewpoint; dragging moves the visible surface with the pointer.
		{ebiten.KeyArrowLeft, .045, 0}, {ebiten.KeyArrowRight, -.045, 0},
		{ebiten.KeyArrowUp, 0, .04}, {ebiten.KeyArrowDown, 0, -.04},
	} {
		if ebiten.IsKeyPressed(arrow.key) {
			w.orbit(arrow.dx, arrow.dy)
		}
	}
	keys := []ebiten.Key{ebiten.KeyR, ebiten.KeyL, ebiten.KeyU, ebiten.KeyD,
		ebiten.KeyF, ebiten.KeyB, ebiten.KeyM, ebiten.KeyE, ebiten.KeyS}
	for i, key := range keys {
		if inpututil.IsKeyJustPressed(key) {
			index := i * 2
			if ebiten.IsKeyPressed(ebiten.KeyShift) {
				index++
			}
			g.play(index, now)
			break
		}
	}
	return nil
}

func (w *window) orbit(dx, dy float64) {
	w.yaw -= dx
	w.elevation = math.Remainder(w.elevation+dy, 2*math.Pi)
}

func (w *window) finishDrag(g *game, drag gesture, x, y int, now time.Time) {
	dx, dy := float64(x-drag.x), float64(y-drag.y)
	if math.Hypot(dx, dy) < 9 {
		return
	}
	hit := drag.hit
	origin := w.project(hit.center)
	var spin point
	best := 0.0
	for _, axis := range axes {
		tangent := fromVector(axis)
		if hit.normal.dot(tangent) != 0 {
			continue
		}
		end := w.project(hit.center.add(tangent.mul(.4)))
		tx, ty := end.x-origin.x, end.y-origin.y
		length := math.Hypot(tx, ty)
		if length < .001 {
			continue
		}
		score := (dx*tx + dy*ty) / length
		if math.Abs(score) > best {
			best = math.Abs(score)
			spin = hit.normal.cross(tangent).mul(math.Copysign(1, score))
		}
	}
	for i, move := range moves {
		if float64(move.Direction) == spin[move.Axis] && hit.layer[move.Axis] == move.Layer {
			g.play(i, now)
			return
		}
	}
}

func (w *window) pickCube(x, y int) *cubeHit {
	if w.ray == nil {
		return nil
	}
	return intersectCube(w.camera, w.ray(float64(x)+.5, float64(y)+.5), w.cubeHeight)
}

func intersectCube(origin, direction point, height float64) *cubeHit {
	// The solved-position surface covers the body, stickers, and gaps between them.
	const halfSize = 1.503
	offset := point{0, height, 0}
	origin = origin.sub(offset)
	nearest := math.Inf(1)
	var hit *cubeHit
	for _, face := range faces {
		axis := face.Axis
		side := float64(face.Layer)
		if direction[axis]*side >= 0 {
			continue
		}
		distance := (side*halfSize - origin[axis]) / direction[axis]
		if distance < 0 || distance >= nearest {
			continue
		}
		position := origin.add(direction.mul(distance))
		a, b := (axis+1)%3, (axis+2)%3
		if math.Abs(position[a]) > halfSize || math.Abs(position[b]) > halfSize {
			continue
		}
		layer := vector{}
		layer[axis] = face.Layer
		layer[a] = int(max(-1, min(1, math.Round(position[a]))))
		layer[b] = int(max(-1, min(1, math.Round(position[b]))))
		hit = &cubeHit{position.add(offset), fromVector(axes[axis]).mul(side), layer}
		nearest = distance
	}
	return hit
}

// Inverse camera depth is linear across a triangle in screen coordinates.
func (t triangle) at(x, y float64) float32 {
	a, b, c := t.screen[0], t.screen[1], t.screen[2]
	det := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
	if det == 0 {
		return 0
	}
	u := ((x-a.x)*(c.y-a.y) - (y-a.y)*(c.x-a.x)) / det
	v := ((b.x-a.x)*(y-a.y) - (b.y-a.y)*(x-a.x)) / det
	if u < -1e-8 || v < -1e-8 || u+v > 1+1e-8 {
		return 0
	}
	return float32((1-u-v)/a.depth + u/b.depth + v/c.depth)
}

func (w *window) Draw(dst *ebiten.Image) {
	w.state.mu.Lock()
	g := w.state.game
	w.state.mu.Unlock()
	now := time.Now()
	dst.Fill(paper)
	if g.screen == "leaderboard" {
		w.drawLeaderboard(dst, g.leaderboard)
	} else {
		w.drawCube(dst, g, now)
		if g.screen == "game" {
			w.drawGame(dst, g, now)
		} else {
			w.drawMenu(dst, g)
		}
	}
	x, y := ebiten.CursorPosition()
	for _, button := range w.buttons(g) {
		fill, textColor := white, ink
		if (button.action == "board_attack" && w.boardMode == "time_attack") ||
			(button.action == "board_timed" && w.boardMode != "time_attack") {
			fill, textColor = accent, white
		} else if button.disabled {
			fill = paper
		} else if image.Pt(x, y).In(button.rect) {
			fill, textColor = color.RGBA{222, 239, 232, 255}, accent
		}
		r := button.rect
		shape.DrawFilledRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), fill, false)
		shape.StrokeRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), 1, color.RGBA{187, 202, 201, 255}, false)
		w.label(dst, button.label, 16, float64(r.Min.X+14), float64(r.Min.Y+10), textColor, false)
	}
}

func (w *window) label(dst *ebiten.Image, text string, size, x, y float64, tint color.Color, heading bool) {
	font := w.font
	if heading {
		font = w.heading
	}
	op := &etext.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(tint)
	etext.Draw(dst, text, &etext.GoTextFace{Source: font, Size: size}, op)
}

func (w *window) drawMenu(dst *ebiten.Image, g game) {
	mid := float64(w.height) / 2
	switch g.screen {
	case "title":
		size := min(68.0, float64(w.width)*.075)
		w.label(dst, "Cube-Unmix", size, 40, mid-size-36, ink, true)
	case "settings":
		w.label(dst, "設定", 56, 42, mid-91, ink, false)
	case "result":
		if g.mode == "time_attack" {
			w.label(dst, "クリアタイム", 32, 42, mid-71, ink, false)
			w.label(dst, formatElapsed(g.attackElapsed.Milliseconds()), 65, 42, mid-5, accent, true)
		} else {
			w.label(dst, "解けたキューブの数", 32, 42, mid-71, ink, false)
			w.label(dst, fmt.Sprintf("%d 個", g.count), 76, 42, mid-5, accent, false)
		}
		division := "人間部門"
		if g.assisted {
			division = "AI部門"
		}
		w.label(dst, division, 15, 42, mid+77, ink, false)
	}
}

func formatElapsed(ms int64) string {
	return fmt.Sprintf("%d:%02d.%03d", ms/60000, ms/1000%60, ms%1000)
}

func (w *window) drawLeaderboard(dst *ebiten.Image, board *leaderboard) {
	w.label(dst, "Leaderboard", 48, 42, 39, ink, true)
	human, ai, err := board.rankedMode(w.boardMode)
	metric := "解けた数"
	if w.boardMode == "time_attack" {
		metric = "クリアタイム"
	}
	limit := max(1, min(10, (w.height-293)/29))
	w.boardPages = max(1, (max(len(human), len(ai))+limit-1)/limit)
	w.boardPage = min(w.boardPage, w.boardPages-1)
	start := w.boardPage * limit
	for _, column := range []struct {
		x       float64
		name    string
		records []record
	}{
		{44, "人間部門", human},
		{float64(w.width)/2 + 8, "AI部門", ai},
	} {
		x := column.x
		w.label(dst, column.name, 25, x, 148, accent, false)
		w.label(dst, "順位", 14, x, 197, ink, false)
		w.label(dst, metric, 14, x+63, 197, ink, false)
		if len(column.records) == 0 {
			w.label(dst, "記録はまだありません", 16, x, 229, ink, false)
		}
		for rank := start; rank < min(len(column.records), start+limit); rank++ {
			entry := column.records[rank]
			i := rank - start
			y := 229 + float64(i*29)
			w.label(dst, fmt.Sprintf("%d", entry.Rank), 17, x, y, ink, true)
			value := fmt.Sprintf("%d 個", entry.Solved)
			if w.boardMode == "time_attack" {
				value = formatElapsed(entry.ElapsedMS)
			}
			w.label(dst, value, 17, x+63, y, ink, false)
		}
	}
	w.label(dst, fmt.Sprintf("%d / %d", w.boardPage+1, w.boardPages), 15, float64(w.width-273), float64(w.height-52), ink, true)
	if err != nil {
		w.label(dst, "ランキングを保存・読み込みできませんでした", 14, 44, float64(w.height-34), ink, false)
	}
}

func (w *window) drawGame(dst *ebiten.Image, g game, now time.Time) {
	mode := "フリーモード"
	successY := 76.0
	if g.mode == "timed" {
		mode = "5分はや解きモード"
		remaining := g.remaining(now)
		seconds := int(math.Ceil(remaining.Seconds()))
		w.label(dst, fmt.Sprintf("%d:%02d", seconds/60, seconds%60), 55, 42, 61, ink, true)
		w.label(dst, fmt.Sprintf("%d 個成功", g.count), 19, 49, 131, ink, false)
		successY = 157
	} else if g.mode == "time_attack" {
		mode = "タイムアタック"
		clock := formatElapsed(g.elapsed(now).Milliseconds())
		if g.attackStart.After(now) {
			clock = fmt.Sprintf("%.0f", math.Ceil(g.attackStart.Sub(now).Seconds()))
		}
		w.label(dst, clock, 49, 42, 61, ink, true)
	}
	w.label(dst, mode, 14, 42, 42, accent, false)
	if g.success {
		w.label(dst, "成功", 58, 42, successY, accent, false)
	}
	hint := "キューブを左ドラッグ：層を回す     ／     右ドラッグ：視点を回す"
	if g.active != nil {
		hint = "キューブを回転中"
	} else if g.mode == "time_attack" && !g.ready() {
		hint = "スタートまでお待ちください"
	}
	face := &etext.GoTextFace{Source: w.font, Size: 15}
	width, _ := etext.Measure(hint, face, 0)
	w.label(dst, hint, 15, (float64(w.width)-width)/2, float64(w.height-48), ink, false)
}

func around(p point, axis int, angle float64) point {
	a, b := (axis+1)%3, (axis+2)%3
	sin, cos := math.Sincos(angle)
	p[a], p[b] = p[a]*cos-p[b]*sin, p[a]*sin+p[b]*cos
	return p
}

func (w *window) drawCube(dst *ebiten.Image, g game, now time.Time) {
	target := 0.0
	if g.screen == "game" {
		target = 1
	}
	if g.motion {
		w.framing += (target - w.framing) * .12
	} else {
		w.framing = target
	}
	seconds := float64(now.UnixMilli()%120_000) / 1000
	bob, yaw := 0.0, w.yaw
	if g.motion && target == 0 {
		yaw += math.Sin(seconds*.65) * .20
		bob = math.Sin(seconds*1.65) * .13
	}
	sinY, cosY := math.Sincos(yaw)
	sinE, cosE := math.Sincos(w.elevation)
	forward := point{sinY * cosE, sinE, cosY * cosE}
	right := point{cosY, 0, -sinY}
	up := forward.cross(right)
	focal := float64(w.height) * 1.40
	distance := 12.9 + (9.9*w.zoom-12.9)*w.framing
	if w.width < 900 && target == 0 {
		distance += float64(900-w.width) / 105
	}
	centerX := float64(w.width) * (.72 - .22*w.framing)
	centerY := float64(w.height) * .46
	w.camera = forward.mul(distance)
	w.cubeHeight = bob
	w.ray = func(x, y float64) point {
		return forward.mul(-1).add(right.mul((x - centerX) / focal)).add(up.mul((centerY - y) / focal))
	}
	w.project = func(p point) projected {
		depth := distance - p.dot(forward)
		scale := focal / depth
		return projected{centerX + p.dot(right)*scale, centerY - p.dot(up)*scale, depth}
	}
	floor := w.project(point{0, -2.3, 0})
	shadowWidth := focal / distance * 5.3
	shadowHeight := shadowWidth * .38
	shadowOp := &ebiten.DrawImageOptions{}
	shadowOp.GeoM.Scale(shadowWidth/128, shadowHeight/128)
	shadowOp.GeoM.Translate(floor.x-shadowWidth/2, floor.y-shadowHeight/2)
	dst.DrawImage(w.shadow, shadowOp)

	w.triangles = w.triangles[:0]
	for index, item := range g.pieces {
		center := fromVector(item.Position)
		var orientation [3]point
		for i, axis := range item.Basis {
			orientation[i] = fromVector(axis)
		}
		if active := g.active; active != nil && item.Position[active.Axis] == active.Layer {
			progress := min(1.0, max(0.0, float64(now.UnixMilli()-active.Start)/float64(active.Duration)))
			eased := 1 - math.Pow(1-progress, 3)
			if active.mixing {
				eased = progress * progress * (3 - 2*progress)
			}
			angle := eased * float64(active.Direction) * math.Pi / 2
			center = around(center, active.Axis, angle)
			for i, axis := range orientation {
				orientation[i] = around(axis, active.Axis, angle)
			}
		}
		center[1] += bob
		transform := func(p point) point {
			return orientation[0].mul(p[0]).add(orientation[1].mul(p[1])).add(orientation[2].mul(p[2]))
		}
		w.addMesh(w.body, center, transform, point{.022, .030, .038}, w.camera)
		for _, face := range faces {
			if home[index].Position[face.Axis] != face.Layer {
				continue
			}
			normal := orientation[face.Axis].mul(float64(face.Layer))
			tileCenter := center.add(normal.mul(.479))
			tileTransform := func(p point) point {
				switch face.Axis {
				case 0:
					p = around(p, 2, -float64(face.Layer)*math.Pi/2)
				case 1:
					if face.Layer < 0 {
						p = around(p, 0, math.Pi)
					}
				case 2:
					p = around(p, 0, float64(face.Layer)*math.Pi/2)
				}
				return transform(p)
			}
			rgb := palette[face.Color].add(point{.008, .008, .008})
			w.addMesh(w.sticker, tileCenter, tileTransform, rgb, w.camera)
		}
	}
	w.rasterize(dst)
}

func (w *window) rasterize(dst *ebiten.Image) {
	width, height := dst.Bounds().Dx(), dst.Bounds().Dy()
	if w.surface == nil || w.surface.Bounds() != dst.Bounds() {
		if w.surface != nil {
			w.surface.Deallocate()
		}
		w.surface = ebiten.NewImage(width, height)
		w.depth = make([]float32, width*height)
		w.pixels = make([]byte, 4*width*height)
	} else {
		clear(w.depth)
		clear(w.pixels)
	}
	for _, t := range w.triangles {
		a, b, c := t.screen[0], t.screen[1], t.screen[2]
		x0 := max(0, int(math.Floor(min(a.x, b.x, c.x))))
		x1 := min(width, int(math.Ceil(max(a.x, b.x, c.x))))
		y0 := max(0, int(math.Floor(min(a.y, b.y, c.y))))
		y1 := min(height, int(math.Ceil(max(a.y, b.y, c.y))))
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				index := y*width + x
				if depth := t.at(float64(x)+.5, float64(y)+.5); depth > w.depth[index] {
					w.depth[index] = depth
					pixel := w.pixels[index*4:]
					pixel[0], pixel[1], pixel[2], pixel[3] = t.shade[0], t.shade[1], t.shade[2], 255
				}
			}
		}
	}
	w.surface.WritePixels(w.pixels)
	dst.DrawImage(w.surface, nil)
}

func (w *window) addMesh(m mesh, center point, transform func(point) point, rgb, camera point) {
	light := point{.35, .9, .55}.unit()
	for i := 0; i < len(m.indices); i += 3 {
		a := center.add(transform(m.points[m.indices[i]]))
		b := center.add(transform(m.points[m.indices[i+1]]))
		c := center.add(transform(m.points[m.indices[i+2]]))
		cross := b.sub(a).cross(c.sub(a))
		if cross.dot(camera.sub(a)) <= 0 {
			continue
		}
		normal := cross.unit()
		level := .57 + .42*max(0, normal.dot(light)) + .07*max(0, -normal[0])
		shade := [3]byte{}
		for channel := range shade {
			shade[channel] = byte(255 * min(1, 1.055*math.Pow(rgb[channel]*level, 1/2.4)-.055))
		}
		pa, pb, pc := w.project(a), w.project(b), w.project(c)
		w.triangles = append(w.triangles, triangle{[3]projected{pa, pb, pc}, shade})
	}
}
