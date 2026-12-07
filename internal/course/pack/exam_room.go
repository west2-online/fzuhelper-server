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
	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/jwch"
	"github.com/west2-online/yjsy"
)

// noExamRoomData 与 jwch.GetExamRoom 保持一致，用于未安排考场的课程
const noExamRoomData = "暂无考场数据"

// BuildExamRoomInfo 从「学期选课」构建考场列表。必须传入未去重的课程
func BuildExamRoomInfo(courses []*jwch.Course) []*model.ExamRoomInfo {
	rooms := make([]*model.ExamRoomInfo, 0, len(courses))
	for _, course := range courses {
		if course == nil {
			continue
		}
		room := &model.ExamRoomInfo{
			Name:     course.Name,
			Credit:   course.Credits,
			Teacher:  course.Teacher,
			Location: noExamRoomData,
		}
		if course.ExamTime != nil {
			room.Date = course.ExamTime.Date
			room.Time = course.ExamTime.Time
			room.Location = course.ExamTime.Location
		}
		rooms = append(rooms, room)
	}
	return rooms
}

// BuildExamRoomInfoYjsy 从研究生「学期选课」构建考场列表
func BuildExamRoomInfoYjsy(courses []*yjsy.Course) []*model.ExamRoomInfo {
	rooms := make([]*model.ExamRoomInfo, 0, len(courses))
	for _, course := range courses {
		if course == nil {
			continue
		}
		room := &model.ExamRoomInfo{
			Name:    course.Name,
			Credit:  course.Credits,
			Teacher: course.Teacher,
		}
		if course.ExamTime != nil {
			room.Date = course.ExamTime.Date
			room.Time = course.ExamTime.Time
			room.Location = course.ExamTime.Location
		}
		rooms = append(rooms, room)
	}
	return rooms
}
