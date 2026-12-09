/*
Copyright 2024 The west2-online Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package captcha

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"strings"

	_ "golang.org/x/image/bmp"
)

const (
	charWidth      = 6
	charHeight     = 10
	digitsCount    = 4
	decimalBase    = 10
	minImageWidth  = 48
	rgbaPixelBytes = 4

	// 验证码背景 RGBA(255, 250, 250, 255)
	bgRGBA = 0xFFFAFAFF
	bgR16  = 0xFFFF
	bgG16  = 0xFAFA
	bgB16  = 0xFAFA
)

var sites = [digitsCount]int{2, 12, 32, 42}

// ValidateLoginCode 识别 base64 图片并返回两位加法验证码的计算结果
func ValidateLoginCode(imageString string) (int, error) {
	// 移除 data:image/png;base64 前缀
	if _, after, found := strings.Cut(imageString, ","); found {
		imageString = after
	}
	decoded, err := base64.StdEncoding.DecodeString(imageString)
	if err != nil {
		return 0, err
	}
	img, _, err := image.Decode(bytes.NewReader(decoded))
	if err != nil {
		return 0, fmt.Errorf("decode image failed: %w", err)
	}
	digits, err := recognizeImage(img)
	if err != nil {
		return 0, err
	}
	return digits[0]*decimalBase + digits[1] + digits[2]*decimalBase + digits[3], nil
}

func recognizeImage(img image.Image) ([digitsCount]int, error) {
	var out [digitsCount]int
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < minImageWidth || h < charHeight {
		return out, fmt.Errorf("image size %dx%d is smaller than required %dx%d", w, h, minImageWidth, charHeight)
	}

	for idx, s := range sites {
		vMask := extractMask(img, b.Min.X+s, b.Min.Y)
		digit, ok := matchTemplate(vMask)
		if !ok {
			return out, fmt.Errorf("no template matched at position %d (x=%d)", idx, s)
		}
		out[idx] = digit
	}
	return out, nil
}

// extractMask 将图片转为掩码
func extractMask(img image.Image, startX, startY int) [charHeight]uint8 {
	var mask [charHeight]uint8
	if rgba, ok := img.(*image.RGBA); ok {
		for y := range charHeight {
			off := rgba.PixOffset(startX, startY+y)
			rowPix := rgba.Pix[off : off+charWidth*rgbaPixelBytes]
			var row uint8
			for x := range charWidth {
				row <<= 1
				if binary.LittleEndian.Uint32(rowPix[x*rgbaPixelBytes:]) != bgRGBA {
					row |= 1
				}
			}
			mask[y] = row
		}
		return mask
	}

	for y := range charHeight {
		var row uint8
		for x := range charWidth {
			row <<= 1
			if isForeground(img.At(startX+x, startY+y)) {
				row |= 1
			}
		}
		mask[y] = row
	}
	return mask
}

func matchTemplate(vMask [charHeight]uint8) (int, bool) {
	// digitTemplates 按像素数降序排列
	// 尽量优先匹配像素多的模板，选少的会分不出3和8
	for i := range digitTemplates {
		tpl := &digitTemplates[i]
		matched := true
		for y := range charHeight {
			if (vMask[y] & tpl.mask[y]) != tpl.mask[y] {
				matched = false
				break
			}
		}
		if matched {
			return int(tpl.digit), true
		}
	}
	return 0, false
}

func isForeground(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r != bgR16 || g != bgG16 || b != bgB16
}
