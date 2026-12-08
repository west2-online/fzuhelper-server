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

package service

import (
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"

	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/umeng"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
	"github.com/west2-online/jwch"
)

func TestBuildCourseExamInfo(t *testing.T) {
	testCases := []struct {
		name     string
		courses  []*jwch.Course
		expected []CourseExamInfo
	}{
		{
			name: "build exam info and ignore invalid courses",
			courses: []*jwch.Course{
				{
					Name:        "数据结构",
					Teacher:     "张老师",
					Credits:     "4.0",
					ExamType:    "正常考考试",
					RawExamTime: "2026年6月20日 09:00-11:00 旗山校区",
				},
				nil,
				{
					Name:        "无考试课程",
					ExamType:    "正常考考试",
					RawExamTime: "",
				},
				{
					Name:        "高等数学",
					Teacher:     "李老师",
					Credits:     "5.0",
					ExamType:    "正常考缓考",
					RawExamTime: "2026年6月21日 09:00-11:00",
				},
			},
			expected: []CourseExamInfo{
				{
					Name:     "数据结构",
					Teacher:  "张老师",
					Credit:   "4.0",
					ExamType: "正常考考试",
					ExamTime: "2026年6月20日 09:00-11:00 旗山校区",
				},
				{
					Name:     "高等数学",
					Teacher:  "李老师",
					Credit:   "5.0",
					ExamType: "正常考缓考",
					ExamTime: "2026年6月21日 09:00-11:00",
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, buildCourseExamInfo(tc.courses))
		})
	}
}

func TestCourseExamIdentityAndTag(t *testing.T) {
	testCases := []struct {
		name           string
		exam           CourseExamInfo
		identity       string
		expectedTag    string
		expectedOldTag string
	}{
		{
			name:           "empty exam type uses identity with trailing separator",
			exam:           CourseExamInfo{Name: "数据结构", Teacher: "张老师", Credit: "4.0"},
			identity:       "数据结构|张老师|4.0|",
			expectedTag:    utils.MD5("数据结构|张老师|4.0|"),
			expectedOldTag: utils.MD5("数据结构|张老师|4.0"),
		},
		{
			name:           "normal exam type uses uniform identity and has oldTag",
			exam:           CourseExamInfo{Name: "数据结构", Teacher: "张老师", Credit: "4.0", ExamType: "正常考考试"},
			identity:       "数据结构|张老师|4.0|正常考考试",
			expectedTag:    utils.MD5("数据结构|张老师|4.0|正常考考试"),
			expectedOldTag: utils.MD5("数据结构|张老师|4.0"),
		},
		{
			name:           "deferred exam type appends exam type to identity and tag",
			exam:           CourseExamInfo{Name: "习近平新时代中国特色社会主义思想概论", Teacher: "罗老师", Credit: "2.5", ExamType: "正常考缓考"},
			identity:       "习近平新时代中国特色社会主义思想概论|罗老师|2.5|正常考缓考",
			expectedTag:    utils.MD5("习近平新时代中国特色社会主义思想概论|罗老师|2.5|正常考缓考"),
			expectedOldTag: utils.MD5("习近平新时代中国特色社会主义思想概论|罗老师|2.5"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.identity, courseExamIdentity(tc.exam))
			assert.Equal(t, tc.expectedTag, courseExamTag(tc.exam))
			assert.Equal(t, tc.expectedOldTag, courseExamOldTag(tc.exam))
		})
	}
}

func TestCourseExamInfoHashIsOrderIndependent(t *testing.T) {
	testCases := []struct {
		name   string
		first  []CourseExamInfo
		second []CourseExamInfo
	}{
		{
			name: "exam order does not affect hash",
			first: []CourseExamInfo{
				{Name: "A", Teacher: "T", Credit: "1", ExamTime: "time-a"},
				{Name: "B", Teacher: "T", Credit: "2", ExamTime: "time-b"},
			},
			second: []CourseExamInfo{
				{Name: "B", Teacher: "T", Credit: "2", ExamTime: "time-b"},
				{Name: "A", Teacher: "T", Credit: "1", ExamTime: "time-a"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			firstHash, err := courseExamInfoHash(tc.first)
			assert.NoError(t, err)
			secondHash, err := courseExamInfoHash(tc.second)
			assert.NoError(t, err)
			assert.Equal(t, firstHash, secondHash)
		})
	}
}

func TestBuildCourseExamChanges(t *testing.T) {
	testCases := []struct {
		name     string
		term     string
		oldExams []CourseExamInfo
		newExams []CourseExamInfo
		expected []courseExamChange
	}{
		{
			name: "exam time changed",
			term: "202401",
			oldExams: []CourseExamInfo{
				{Name: "数据结构", Teacher: "张老师", Credit: "4.0", ExamType: "正常考考试", ExamTime: "旧时间"},
			},
			newExams: []CourseExamInfo{
				{Name: "数据结构", Teacher: "张老师", Credit: "4.0", ExamType: "正常考考试", ExamTime: "新时间"},
			},
			expected: []courseExamChange{
				{
					Tag:         utils.MD5("数据结构|张老师|4.0|正常考考试"),
					OldTag:      utils.MD5("数据结构|张老师|4.0"),
					ExamHash:    utils.SHA256("数据结构|202401|张老师|4.0|正常考考试|旧时间|新时间"),
					Exam:        CourseExamInfo{Name: "数据结构", Teacher: "张老师", Credit: "4.0", ExamType: "正常考考试", ExamTime: "新时间"},
					OldExamTime: "旧时间",
				},
			},
		},
		{
			name: "non-normal exam type uses separate tag and hash and does not collide with normal exam",
			term: "202601",
			oldExams: []CourseExamInfo{
				{Name: "高等数学", Teacher: "江老师", Credit: "5.0", ExamType: "正常考考试", ExamTime: "2026年7月04日"},
			},
			newExams: []CourseExamInfo{
				{Name: "高等数学", Teacher: "江老师", Credit: "5.0", ExamType: "正常考考试", ExamTime: "2026年7月04日"},
				{Name: "高等数学", Teacher: "江老师", Credit: "5.0", ExamType: "正常考考试补考", ExamTime: "2026年8月30日"},
			},
			expected: []courseExamChange{
				{
					Tag:         utils.MD5("高等数学|江老师|5.0|正常考考试补考"),
					OldTag:      "",
					ExamHash:    utils.SHA256("高等数学|202601|江老师|5.0|正常考考试补考||2026年8月30日"),
					Exam:        CourseExamInfo{Name: "高等数学", Teacher: "江老师", Credit: "5.0", ExamType: "正常考考试补考", ExamTime: "2026年8月30日"},
					OldExamTime: "",
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			changes := buildCourseExamChanges(tc.term, tc.oldExams, tc.newExams)
			assert.Equal(t, tc.expected, changes)
		})
	}
}

func TestCourseServiceSendExamNotification(t *testing.T) {
	tests := []struct {
		name       string
		androidErr error
		iosErr     error
	}{
		{
			name:       "AndroidErrorIgnored",
			androidErr: assert.AnError,
		},
		{
			name:   "IOSErrorIgnored",
			iosErr: assert.AnError,
		},
	}

	for _, tt := range tests {
		mockey.PatchConvey(tt.name, t, func() {
			mockey.Mock(umeng.SendAndroidGroupcastWithGoApp).To(
				func(pushType, title, text, ticker, tag, description, deeplink string, keywords []string) error {
					assert.Equal(t, constants.UmengPushTypeExam, pushType)
					assert.Equal(t, "fzuhelper://exam-room", deeplink)
					return tt.androidErr
				},
			).Build()
			mockey.Mock(umeng.SendIOSGroupcast).To(
				func(pushType, title, subtitle, body, tag, description, deeplink string) error {
					assert.Equal(t, constants.UmengPushTypeExam, pushType)
					assert.Equal(t, "fzuhelper://exam-room", deeplink)
					return tt.iosErr
				},
			).Build()
			mockey.Mock(umeng.SendHarmonyGroupcast).To(
				func(pushType, title, text, tag, description, deeplink string) error {
					assert.Equal(t, constants.UmengPushTypeExam, pushType)
					assert.Equal(t, "fzuhelper://exam-room", deeplink)
					return nil
				},
			).Build()

			new(CourseService).sendExamNotification(courseExamChange{
				Tag:    utils.MD5("数据结构|张老师|4.0|正常考考试"),
				OldTag: utils.MD5("数据结构|张老师|4.0"),
				Exam:   CourseExamInfo{Name: "数据结构"},
			})
		})
	}
}
