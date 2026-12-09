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

type digitTemplate struct {
	mask  [charHeight]uint8
	digit uint8
}

// digitTemplates 为 0-8 的 6×10 行位掩码，按像素数降序排列
//
//nolint:mnd
var digitTemplates = [...]digitTemplate{
	{digit: 0, mask: [charHeight]uint8{
		0b011110,
		0b100001,
		0b100001,
		0b101101,
		0b101101,
		0b101101,
		0b101101,
		0b100001,
		0b100001,
		0b011110,
	}},
	{digit: 8, mask: [charHeight]uint8{
		0b011110,
		0b100001,
		0b100001,
		0b100001,
		0b011110,
		0b010010,
		0b100001,
		0b100001,
		0b100001,
		0b011110,
	}},
	{digit: 5, mask: [charHeight]uint8{
		0b111111,
		0b100000,
		0b100000,
		0b101110,
		0b110001,
		0b000001,
		0b000001,
		0b100001,
		0b100001,
		0b011110,
	}},
	{digit: 6, mask: [charHeight]uint8{
		0b001110,
		0b010001,
		0b100000,
		0b100000,
		0b101110,
		0b110001,
		0b100001,
		0b100001,
		0b100001,
		0b011110,
	}},
	{digit: 4, mask: [charHeight]uint8{
		0b000100,
		0b000100,
		0b001100,
		0b010100,
		0b100100,
		0b100100,
		0b111111,
		0b000100,
		0b000100,
		0b001111,
	}},
	{digit: 2, mask: [charHeight]uint8{
		0b011110,
		0b100001,
		0b100001,
		0b000001,
		0b000010,
		0b000100,
		0b001000,
		0b010000,
		0b100001,
		0b111111,
	}},
	{digit: 3, mask: [charHeight]uint8{
		0b011110,
		0b100001,
		0b100001,
		0b000010,
		0b001100,
		0b000010,
		0b000001,
		0b100001,
		0b100001,
		0b011110,
	}},
	{digit: 7, mask: [charHeight]uint8{
		0b111111,
		0b100010,
		0b100010,
		0b000100,
		0b000100,
		0b001000,
		0b001000,
		0b001000,
		0b001000,
		0b001000,
	}},
	{digit: 1, mask: [charHeight]uint8{
		0b001000,
		0b111000,
		0b001000,
		0b001000,
		0b001000,
		0b001000,
		0b001000,
		0b001000,
		0b001000,
		0b111110,
	}},
}
