package demo

// Генератор демонстрационных «фотографий»: простые иллюстрации интерьеров и фасадов.
// Рисуются стандартной библиотекой Go, поэтому не нужны ни скачивание, ни права на чужие снимки.
// Настоящие фотографии арендодатель загружает через форму объявления.

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
)

const imgW, imgH = 800, 533

type canvas struct {
	img *image.RGBA
	r   *rand.Rand
}

func newCanvas(r *rand.Rand) *canvas {
	return &canvas{img: image.NewRGBA(image.Rect(0, 0, imgW, imgH)), r: r}
}

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }

func mix(a, b color.RGBA, t float64) color.RGBA {
	f := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.RGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

func darker(c color.RGBA, k float64) color.RGBA  { return mix(c, rgb(0, 0, 0), k) }
func lighter(c color.RGBA, k float64) color.RGBA { return mix(c, rgb(255, 255, 255), k) }

func (c *canvas) pick(cs []color.RGBA) color.RGBA { return cs[c.r.IntN(len(cs))] }

func (c *canvas) rect(x0, y0, x1, y1 int, col color.RGBA) {
	b := c.img.Bounds()
	x0, y0, x1, y1 = max(x0, b.Min.X), max(y0, b.Min.Y), min(x1, b.Max.X), min(y1, b.Max.Y)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c.img.SetRGBA(x, y, col)
		}
	}
}

// vgrad — вертикальный градиент.
func (c *canvas) vgrad(x0, y0, x1, y1 int, top, bottom color.RGBA) {
	for y := y0; y < y1; y++ {
		c.rect(x0, y, x1, y+1, mix(top, bottom, float64(y-y0)/float64(max(1, y1-y0))))
	}
}

// shade затемняет область (тени под мебелью).
func (c *canvas) shade(x0, y0, x1, y1 int, k float64) {
	b := c.img.Bounds()
	for y := max(y0, 0); y < min(y1, b.Max.Y); y++ {
		for x := max(x0, 0); x < min(x1, b.Max.X); x++ {
			c.img.SetRGBA(x, y, darker(c.img.RGBAAt(x, y), k))
		}
	}
}

func (c *canvas) ellipse(cx, cy, rx, ry int, col color.RGBA) {
	for y := cy - ry; y <= cy+ry; y++ {
		for x := cx - rx; x <= cx+rx; x++ {
			dx, dy := float64(x-cx)/float64(rx), float64(y-cy)/float64(ry)
			if dx*dx+dy*dy <= 1 && image.Pt(x, y).In(c.img.Bounds()) {
				c.img.SetRGBA(x, y, col)
			}
		}
	}
}

func (c *canvas) circle(cx, cy, r int, col color.RGBA) { c.ellipse(cx, cy, r, r, col) }

func (c *canvas) triangle(ax, ay, bx, by, cx, cy int, col color.RGBA) {
	sign := func(px, py, x1, y1, x2, y2 int) int { return (px-x2)*(y1-y2) - (x1-x2)*(py-y2) }
	for y := min(ay, by, cy); y <= max(ay, by, cy); y++ {
		for x := min(ax, bx, cx); x <= max(ax, bx, cx); x++ {
			d1, d2, d3 := sign(x, y, ax, ay, bx, by), sign(x, y, bx, by, cx, cy), sign(x, y, cx, cy, ax, ay)
			neg, pos := d1 < 0 || d2 < 0 || d3 < 0, d1 > 0 || d2 > 0 || d3 > 0
			if !(neg && pos) && image.Pt(x, y).In(c.img.Bounds()) {
				c.img.SetRGBA(x, y, col)
			}
		}
	}
}

func (c *canvas) jpeg() []byte {
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, c.img, &jpeg.Options{Quality: 78})
	return buf.Bytes()
}

var (
	walls   = []color.RGBA{rgb(236, 228, 214), rgb(222, 230, 228), rgb(232, 222, 222), rgb(214, 222, 234), rgb(240, 236, 226), rgb(226, 232, 216)}
	woods   = []color.RGBA{rgb(178, 132, 92), rgb(150, 108, 74), rgb(196, 160, 118), rgb(122, 88, 64), rgb(206, 180, 146)}
	fabrics = []color.RGBA{rgb(84, 112, 156), rgb(150, 160, 172), rgb(98, 132, 112), rgb(176, 110, 92), rgb(196, 168, 120), rgb(110, 98, 140)}
	accents = []color.RGBA{rgb(232, 168, 56), rgb(214, 96, 86), rgb(70, 150, 170), rgb(120, 170, 110), rgb(236, 200, 120)}
	skies   = [][2]color.RGBA{{rgb(126, 178, 232), rgb(214, 234, 250)}, {rgb(150, 190, 230), rgb(236, 230, 214)}, {rgb(110, 160, 220), rgb(200, 226, 246)}}
	facades = []color.RGBA{rgb(226, 214, 196), rgb(196, 200, 206), rgb(178, 110, 92), rgb(232, 226, 216), rgb(170, 180, 190), rgb(214, 196, 168)}
	roofs   = []color.RGBA{rgb(140, 60, 50), rgb(80, 86, 96), rgb(110, 76, 60), rgb(60, 90, 80)}
)

const horizon = 360 // линия пола в интерьерах

func (c *canvas) room() (wall color.RGBA) {
	wall = c.pick(walls)
	c.vgrad(0, 0, imgW, horizon, lighter(wall, 0.35), wall)
	wood := c.pick(woods)
	c.rect(0, horizon, imgW, imgH, wood)
	for y := horizon + 14; y < imgH; y += 22 { // доски пола
		c.rect(0, y, imgW, y+2, darker(wood, 0.12))
	}
	c.vgrad(0, horizon, imgW, imgH, lighter(wood, 0.1), darker(wood, 0.15))
	for y := horizon + 14; y < imgH; y += 22 {
		c.rect(0, y, imgW, y+2, darker(wood, 0.2))
	}
	c.rect(0, horizon-10, imgW, horizon, lighter(wall, 0.6)) // плинтус
	return wall
}

func (c *canvas) window(x0, y0, x1, y1 int, curtains bool) {
	frame := rgb(246, 246, 244)
	c.rect(x0-10, y0-10, x1+10, y1+10, frame)
	sky := skies[c.r.IntN(len(skies))]
	c.vgrad(x0, y0, x1, y1, sky[0], sky[1])
	// силуэты домов за окном
	for x := x0; x < x1; x += 30 + c.r.IntN(20) {
		h := 30 + c.r.IntN(70)
		c.rect(x, y1-h, min(x+26+c.r.IntN(16), x1), y1, mix(sky[1], rgb(150, 160, 175), 0.5))
	}
	c.rect((x0+x1)/2-4, y0, (x0+x1)/2+4, y1, frame)
	c.rect(x0, (y0+y1)/2-4, x1, (y0+y1)/2+4, frame)
	c.rect(x0-18, y1+10, x1+18, y1+22, lighter(frame, 0.2)) // подоконник
	c.shade(x0-18, y1+22, x1+18, y1+30, 0.12)
	if curtains {
		cur := c.pick(fabrics)
		c.vgrad(x0-60, y0-30, x0-8, y1+60, lighter(cur, 0.2), cur)
		c.vgrad(x1+8, y0-30, x1+60, y1+60, lighter(cur, 0.2), cur)
		c.rect(x0-70, y0-36, x1+70, y0-30, rgb(90, 90, 90))
	}
}

func (c *canvas) plant(x, y int) {
	c.rect(x, y-50, x+46, y, rgb(196, 110, 70))
	green := []color.RGBA{rgb(76, 140, 86), rgb(96, 160, 96), rgb(60, 120, 76)}
	for i := 0; i < 7; i++ {
		c.circle(x+23+c.r.IntN(50)-25, y-60-c.r.IntN(70), 18+c.r.IntN(10), green[i%3])
	}
}

func (c *canvas) painting(x0, y0, x1, y1 int) {
	c.rect(x0-6, y0-6, x1+6, y1+6, rgb(60, 52, 48))
	c.rect(x0, y0, x1, y1, rgb(244, 240, 232))
	c.rect(x0+10, y0+(y1-y0)/2, x1-10, y1-10, c.pick(accents))
	c.circle(x0+(x1-x0)/3, y0+(y1-y0)/3, (y1-y0)/5, c.pick(accents))
}

func (c *canvas) living() {
	c.room()
	c.window(70, 70, 290, 290, c.r.IntN(2) == 0)
	c.painting(520, 80, 690, 190)
	c.ellipse(470, imgH-55, 270, 46, darker(c.pick(fabrics), 0.1)) // ковёр
	sofa := c.pick(fabrics)
	c.shade(370, horizon+40, 780, horizon+56, 0.25)
	c.rect(390, horizon-130, 760, horizon-40, sofa)              // спинка
	c.rect(380, horizon-60, 770, horizon+40, darker(sofa, 0.12)) // сиденье
	c.rect(370, horizon-90, 410, horizon+40, darker(sofa, 0.2))  // подлокотники
	c.rect(740, horizon-90, 780, horizon+40, darker(sofa, 0.2))
	c.rect(430, horizon-110, 560, horizon-50, lighter(sofa, 0.25)) // подушки
	c.rect(590, horizon-110, 720, horizon-50, lighter(sofa, 0.25))
	c.rect(450, horizon+82, 600, horizon+94, darker(c.pick(woods), 0.2)) // журнальный столик
	c.rect(460, horizon+94, 468, horizon+130, rgb(70, 60, 54))
	c.rect(582, horizon+94, 590, horizon+130, rgb(70, 60, 54))
	c.rect(330, horizon-170, 335, horizon+40, rgb(60, 60, 60)) // торшер
	c.triangle(305, horizon-150, 332, horizon-200, 360, horizon-150, lighter(c.pick(accents), 0.3))
	c.plant(40, horizon+20)
}

func (c *canvas) bedroom() {
	c.room()
	c.window(60, 60, 230, 270, true)
	bed := c.pick(fabrics)
	c.shade(270, horizon+70, 680, horizon+84, 0.25)
	c.rect(290, horizon-180, 660, horizon-30, darker(bed, 0.25)) // изголовье
	c.rect(280, horizon-60, 670, horizon+70, rgb(246, 244, 240)) // матрас
	c.rect(280, horizon-10, 670, horizon+75, bed)                // покрывало
	c.rect(310, horizon-90, 460, horizon-40, rgb(252, 252, 250)) // подушки
	c.rect(490, horizon-90, 640, horizon-40, rgb(252, 252, 250))
	c.rect(690, horizon-60, 770, horizon+40, darker(c.pick(woods), 0.1)) // тумбочка
	c.rect(726, horizon-110, 732, horizon-60, rgb(80, 80, 80))
	c.ellipse(729, horizon-120, 30, 22, lighter(c.pick(accents), 0.3))
	c.painting(380, 70, 560, 160)
}

func (c *canvas) kitchen() {
	wall := c.room()
	tile := lighter(wall, 0.5)
	c.rect(0, horizon-170, imgW, horizon-70, tile) // фартук
	for x := 0; x < imgW; x += 40 {
		c.rect(x, horizon-170, x+2, horizon-70, darker(tile, 0.12))
	}
	for y := horizon - 170; y < horizon-70; y += 25 {
		c.rect(0, y, imgW, y+2, darker(tile, 0.12))
	}
	cab := c.pick([]color.RGBA{rgb(244, 244, 240), rgb(96, 120, 110), rgb(66, 82, 104), rgb(214, 196, 168)})
	c.rect(30, 40, 360, 160, cab) // верхние шкафы
	for x := 30; x < 360; x += 110 {
		c.rect(x, 40, x+3, 160, darker(cab, 0.2))
	}
	c.window(430, 50, 600, 200, false)
	c.rect(20, horizon-80, 780, horizon-64, rgb(200, 196, 190)) // столешница
	c.rect(30, horizon-64, 770, horizon+60, cab)                // нижние шкафы
	for x := 30; x < 770; x += 124 {
		c.rect(x, horizon-64, x+3, horizon+60, darker(cab, 0.2))
		c.rect(x+50, horizon-40, x+74, horizon-34, rgb(120, 120, 120)) // ручки
	}
	c.shade(30, horizon+60, 770, horizon+72, 0.25)
	c.rect(470, horizon-78, 590, horizon-70, rgb(150, 156, 162)) // мойка
	c.rect(526, horizon-120, 532, horizon-78, rgb(170, 170, 176))
	c.circle(150, horizon-100, 22, c.pick(accents)) // чайник
	c.rect(250, horizon-130, 320, horizon-80, rgb(240, 240, 236))
	c.vgrad(660, horizon-300, 780, horizon+60, rgb(214, 218, 222), rgb(180, 186, 192)) // холодильник
	c.rect(660, horizon-180, 780, horizon-176, rgb(150, 156, 162))
}

func (c *canvas) bathroom() {
	tile := c.pick([]color.RGBA{rgb(226, 236, 240), rgb(240, 236, 228), rgb(214, 226, 222), rgb(232, 232, 236)})
	c.rect(0, 0, imgW, imgH, tile)
	for x := 0; x < imgW; x += 50 {
		c.rect(x, 0, x+2, imgH, darker(tile, 0.08))
	}
	for y := 0; y < imgH; y += 50 {
		c.rect(0, y, imgW, y+2, darker(tile, 0.08))
	}
	c.rect(0, horizon+60, imgW, imgH, darker(tile, 0.15))
	c.shade(50, horizon+70, 480, horizon+84, 0.2)
	c.rect(50, horizon-40, 480, horizon+70, rgb(250, 250, 250)) // ванна
	c.rect(40, horizon-52, 490, horizon-36, rgb(236, 236, 236))
	c.rect(90, horizon-120, 98, horizon-52, rgb(170, 170, 176))
	c.vgrad(570, 70, 730, 240, rgb(206, 226, 240), rgb(236, 244, 250)) // зеркало
	c.rect(560, 60, 740, 70, rgb(150, 150, 150))
	c.rect(580, horizon-90, 720, horizon-60, rgb(250, 250, 250)) // раковина
	c.rect(630, horizon-60, 670, horizon+60, rgb(240, 240, 240))
	c.rect(560, 260, 760, 268, rgb(160, 160, 160)) // полотенцесушитель
	c.rect(600, 268, 660, 330, c.pick(accents))
}

func (c *canvas) facade() {
	sky := skies[c.r.IntN(len(skies))]
	c.vgrad(0, 0, imgW, imgH, sky[0], sky[1])
	c.rect(40, 150, 200, imgH-60, mix(sky[1], rgb(170, 176, 186), 0.6)) // дом на заднем плане
	c.rect(620, 120, 780, imgH-60, mix(sky[1], rgb(170, 176, 186), 0.5))
	wall := c.pick(facades)
	floors := 6 + c.r.IntN(5)
	top := imgH - 70 - floors*42
	c.rect(170, top, 630, imgH-60, wall)
	c.rect(160, top-12, 640, top, darker(wall, 0.3))
	for f := 0; f < floors; f++ {
		for w := 0; w < 6; w++ {
			x, y := 196+w*72, top+14+f*42
			glass := mix(sky[0], rgb(40, 60, 90), 0.35)
			if c.r.IntN(5) == 0 {
				glass = rgb(250, 214, 140) // свет в окне
			}
			c.rect(x-3, y-3, x+39, y+29, lighter(wall, 0.5))
			c.rect(x, y, x+36, y+26, glass)
		}
	}
	c.rect(370, imgH-110, 430, imgH-60, darker(wall, 0.45)) // подъезд
	c.rect(355, imgH-120, 445, imgH-110, rgb(80, 80, 84))
	c.rect(0, imgH-60, imgW, imgH, rgb(150, 150, 150)) // дорога
	c.rect(0, imgH-36, imgW, imgH-32, rgb(230, 230, 230))
	for _, x := range []int{110, 690} {
		c.rect(x-4, imgH-130, x+4, imgH-60, rgb(100, 76, 56))
		c.circle(x, imgH-160, 46, rgb(80, 140, 84))
	}
}

func (c *canvas) house() {
	sky := skies[c.r.IntN(len(skies))]
	c.vgrad(0, 0, imgW, 360, sky[0], sky[1])
	c.vgrad(0, 360, imgW, imgH, rgb(120, 170, 96), rgb(86, 134, 72)) // газон
	wall := c.pick(facades)
	c.rect(230, 230, 590, 420, wall)
	c.triangle(190, 240, 410, 110, 630, 240, c.pick(roofs))
	c.rect(500, 120, 540, 190, darker(wall, 0.3)) // труба
	c.rect(380, 320, 440, 420, darker(c.pick(woods), 0.2))
	for _, x := range []int{270, 490} {
		c.rect(x-6, 280, x+66, 352, rgb(246, 246, 244))
		c.vgrad(x, 286, x+60, 346, sky[0], sky[1])
	}
	c.triangle(380, 420, 440, 420, 470, imgH, rgb(190, 184, 174)) // дорожка
	c.triangle(380, 420, 470, imgH, 350, imgH, rgb(190, 184, 174))
	for x := 0; x < imgW; x += 26 { // забор
		c.rect(x, 440, x+12, 500, rgb(236, 230, 220))
	}
	c.rect(0, 456, imgW, 464, rgb(220, 214, 204))
	c.rect(96, 250, 108, 450, rgb(100, 76, 56))
	c.circle(102, 220, 70, rgb(70, 130, 76))
}
