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

package pack

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/jwch"
	"github.com/west2-online/yjsy"
)

func TestBuildExamRoomInfo(t *testing.T) {
	t.Run("empty courses", func(t *testing.T) {
		assert.Equal(t, []*model.ExamRoomInfo{}, BuildExamRoomInfo(nil))
	})

	t.Run("build exam room info and skip nil entries", func(t *testing.T) {
		courses := []*jwch.Course{
			nil,
			{
				Name:    "大学英语",
				Credits: "2.0",
				Teacher: "王老师",
				ExamTime: &jwch.ExamTime{
					Date:     "2026年06月26日",
					Time:     "14:00-18:00",
					Location: "旗山东3-106",
				},
			},
			{
				Name:    "形势与政策",
				Credits: "0.25",
				Teacher: "李老师",
			},
		}

		expected := []*model.ExamRoomInfo{
			{
				Name:     "大学英语",
				Credit:   "2.0",
				Teacher:  "王老师",
				Date:     "2026年06月26日",
				Time:     "14:00-18:00",
				Location: "旗山东3-106",
			},
			{
				Name:     "形势与政策",
				Credit:   "0.25",
				Teacher:  "李老师",
				Location: noExamRoomData,
			},
		}

		assert.Equal(t, expected, BuildExamRoomInfo(courses))
	})

	t.Run("preserve both normal and retake exams for the same course", func(t *testing.T) {
		courses := []*jwch.Course{
			{
				Name:     "高等数学B（下）",
				Credits:  "5",
				Teacher:  "江良平",
				ExamType: "正常考考试",
				ExamTime: &jwch.ExamTime{
					Date:     "2026年07月04日",
					Time:     "08:30-10:30",
					Location: "铜盘A311",
				},
			},
			{
				Name:     "高等数学B（下）",
				Credits:  "5",
				Teacher:  "江良平",
				ExamType: "正常考考试补考",
				ExamTime: &jwch.ExamTime{
					Date:     "2026年08月30日",
					Time:     "08:00-10:00",
					Location: "旗山东2-109",
				},
			},
		}

		expected := []*model.ExamRoomInfo{
			{
				Name:     "高等数学B（下）",
				Credit:   "5",
				Teacher:  "江良平",
				Date:     "2026年07月04日",
				Time:     "08:30-10:30",
				Location: "铜盘A311",
			},
			{
				Name:     "高等数学B（下）",
				Credit:   "5",
				Teacher:  "江良平",
				Date:     "2026年08月30日",
				Time:     "08:00-10:00",
				Location: "旗山东2-109",
			},
		}

		assert.Equal(t, expected, BuildExamRoomInfo(courses))
	})
}

func TestBuildExamRoomInfoYjsy(t *testing.T) {
	t.Run("empty courses", func(t *testing.T) {
		assert.Equal(t, []*model.ExamRoomInfo{}, BuildExamRoomInfoYjsy(nil))
	})

	t.Run("build exam room info and skip nil entries", func(t *testing.T) {
		courses := []*yjsy.Course{
			nil,
			{
				Name:    "数值分析",
				Credits: "2.0",
				Teacher: "王老师",
				ExamTime: &yjsy.ExamTime{
					Date:     "2023/11/18",
					Time:     "09:00-11:00",
					Location: "旗山校区_西3-501",
				},
			},
			{
				Name:    "无考试课程",
				Credits: "1.0",
				Teacher: "赵老师",
			},
		}

		expected := []*model.ExamRoomInfo{
			{
				Name:     "数值分析",
				Credit:   "2.0",
				Teacher:  "王老师",
				Date:     "2023/11/18",
				Time:     "09:00-11:00",
				Location: "旗山校区_西3-501",
			},
			{
				Name:    "无考试课程",
				Credit:  "1.0",
				Teacher: "赵老师",
			},
		}

		assert.Equal(t, expected, BuildExamRoomInfoYjsy(courses))
	})
}
