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
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/bmp"
)

func renderTestImage(t testing.TB, digits [4]int, bg, fg color.RGBA, noise [][2]int) *image.RGBA {
	t.Helper()

	maskByDigit := make(map[int][charHeight]uint8, len(digitTemplates))
	for _, tpl := range digitTemplates {
		maskByDigit[int(tpl.digit)] = tpl.mask
	}

	const (
		imgW = 72
		imgH = 10
	)
	img := image.NewRGBA(image.Rect(0, 0, imgW, imgH))
	for y := range imgH {
		for x := range imgW {
			img.SetRGBA(x, y, bg)
		}
	}

	for idx, d := range digits {
		s := sites[idx]
		mask := maskByDigit[d]
		for y, row := range mask {
			for x := range charWidth {
				if (row & (1 << (charWidth - 1 - x))) != 0 {
					img.SetRGBA(s+x, y, fg)
				}
			}
		}
	}

	for _, pt := range noise {
		img.SetRGBA(pt[0], pt[1], fg)
	}
	return img
}

func TestRecognizeImage_AllDigitsAndFormats(t *testing.T) {
	bg := color.RGBA{R: 255, G: 250, B: 250, A: 255}

	cases := []struct {
		name   string
		digits [4]int
		fg     color.RGBA
		noise  [][2]int
	}{
		{
			name:   "0123",
			digits: [4]int{0, 1, 2, 3},
			fg:     color.RGBA{R: 250, G: 0, B: 150, A: 255},
		},
		{
			name:   "4567_bright_yellow",
			digits: [4]int{4, 5, 6, 7},
			fg:     color.RGBA{R: 255, G: 255, B: 0, A: 255},
		},
		{
			name:   "8080_with_ambiguous_noise",
			digits: [4]int{8, 0, 8, 0},
			fg:     color.RGBA{R: 0, G: 150, B: 0, A: 255},
			noise: [][2]int{
				{sites[0] + 4, 3},
				{sites[1] + 4, 3},
				{sites[1] + 2, 4},
				{sites[2] + 4, 3},
				{sites[3] + 1, 5},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			img := renderTestImage(t, tc.digits, bg, tc.fg, tc.noise)
			got, err := recognizeImage(img)
			require.NoError(t, err)
			assert.Equal(t, tc.digits, got)

			expected := tc.digits[0]*decimalBase + tc.digits[1] + tc.digits[2]*decimalBase + tc.digits[3]

			var bmpBuf bytes.Buffer
			require.NoError(t, bmp.Encode(&bmpBuf, img))
			bmpURL := "data:image/bmp;base64," + base64.StdEncoding.EncodeToString(bmpBuf.Bytes())
			sum, err := ValidateLoginCode(bmpURL)
			require.NoError(t, err)
			assert.Equal(t, expected, sum)

			var pngBuf bytes.Buffer
			require.NoError(t, png.Encode(&pngBuf, img))
			pngURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBuf.Bytes())
			sum, err = ValidateLoginCode(pngURL)
			require.NoError(t, err)
			assert.Equal(t, expected, sum)
		})
	}
}

func TestRecognizeImage_ErrorsOnUnmatchedOrInvalidImage(t *testing.T) {
	t.Run("missing_pixel_returns_error", func(t *testing.T) {
		for _, tpl := range digitTemplates {
			corrupted := tpl.mask
			for y, row := range corrupted {
				if row != 0 {
					corrupted[y] = row & (row - 1)
					break
				}
			}
			_, ok := matchTemplate(corrupted)
			assert.False(t, ok, "digit %d with missing pixel should not match", tpl.digit)
		}
	})

	t.Run("blank_white_image_returns_error", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 72, 10))
		for y := range 10 {
			for x := range 72 {
				img.SetRGBA(x, y, color.RGBA{R: 255, G: 250, B: 250, A: 255})
			}
		}
		_, err := recognizeImage(img)
		assert.Error(t, err)
	})

	t.Run("too_small_image_returns_error", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 20, 5))
		_, err := recognizeImage(img)
		assert.Error(t, err)
	})
}

func BenchmarkRecognizeImage(b *testing.B) {
	img := renderTestImage(
		b,
		[4]int{3, 3, 7, 1},
		color.RGBA{R: 255, G: 250, B: 250, A: 255},
		color.RGBA{R: 250, G: 0, B: 150, A: 255},
		[][2]int{{sites[0] + 5, 0}, {sites[1] + 1, 3}, {sites[2] + 1, 5}, {sites[3] + 3, 5}},
	)
	b.ResetTimer()
	for b.Loop() {
		if _, err := recognizeImage(img); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkValidateLoginCode(b *testing.B) {
	img := renderTestImage(
		b,
		[4]int{3, 3, 7, 1},
		color.RGBA{R: 255, G: 250, B: 250, A: 255},
		color.RGBA{R: 250, G: 0, B: 150, A: 255},
		[][2]int{{sites[0] + 5, 0}, {sites[1] + 1, 3}, {sites[2] + 1, 5}, {sites[3] + 3, 5}},
	)
	var bmpBuf bytes.Buffer
	require.NoError(b, bmp.Encode(&bmpBuf, img))
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(bmpBuf.Bytes())

	b.ResetTimer()
	for b.Loop() {
		if _, err := ValidateLoginCode(dataURL); err != nil {
			b.Fatal(err)
		}
	}
}
