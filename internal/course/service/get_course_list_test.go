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
	"context"
	"testing"
	"time"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"

	"github.com/west2-online/fzuhelper-server/internal/course/pack"
	"github.com/west2-online/fzuhelper-server/kitex_gen/course"
	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/pkg/base"
	customContext "github.com/west2-online/fzuhelper-server/pkg/base/context"
	"github.com/west2-online/fzuhelper-server/pkg/cache"
	coursecache "github.com/west2-online/fzuhelper-server/pkg/cache/course"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/db"
	dbcourse "github.com/west2-online/fzuhelper-server/pkg/db/course"
	dbmodel "github.com/west2-online/fzuhelper-server/pkg/db/model"
	"github.com/west2-online/fzuhelper-server/pkg/taskqueue"
	"github.com/west2-online/fzuhelper-server/pkg/umeng"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
	"github.com/west2-online/jwch"
	"github.com/west2-online/yjsy"
)

func TestGetCourseList(t *testing.T) {
	type testCase struct {
		name                 string
		mockTerms            *jwch.Term
		mockCourses          []*jwch.Course
		expectResult         []*model.Course
		expectError          string
		mockTermsReturn      *jwch.Term
		mockTermsError       error
		mockCoursesReturn    []*jwch.Course
		mockCoursesError     error
		cacheExist           bool
		cacheTermsGetError   error
		cacheCoursesGetError error
		cacheTermsList       []string
		term                 string
		isRefresh            *bool
		expectExams          []*model.ExamRoomInfo
		cacheCourses         []*jwch.Course
	}

	mockTerm := &jwch.Term{
		Terms:           []string{"202401"},
		ViewState:       "viewstate123",
		EventValidation: "eventvalidation123",
	}

	mockCourses := []*jwch.Course{
		{
			Name:    "Mathematics",
			Credits: "3.0",
			Teacher: "Prof. John",
			ScheduleRules: []jwch.CourseScheduleRule{
				{
					Location:     "A-202",
					StartClass:   2,
					EndClass:     4,
					StartWeek:    1,
					EndWeek:      16,
					Weekday:      1,
					Single:       false,
					Double:       true,
					Adjust:       false,
					FromFullWeek: false,
				},
			},
		},
		{
			Name:    "Physics",
			Credits: "3.0",
			Teacher: "Prof. Smith",
			ScheduleRules: []jwch.CourseScheduleRule{
				{
					Location:     "A-203",
					StartClass:   3,
					EndClass:     4,
					StartWeek:    2,
					EndWeek:      17,
					Weekday:      2,
					Single:       false,
					Double:       true,
					Adjust:       false,
					FromFullWeek: false,
				},
			},
		},
	}

	mockResult := pack.BuildCourse(mockCourses)
	mockExamResult := []*model.ExamRoomInfo{
		{Name: "Mathematics", Credit: "3.0", Teacher: "Prof. John", Location: "暂无考场数据"},
		{Name: "Physics", Credit: "3.0", Teacher: "Prof. Smith", Location: "暂无考场数据"},
	}

	examCourses := []*jwch.Course{
		{
			Name:    "College English",
			Credits: "2.0",
			Teacher: "Prof. Wang",
			ExamTime: &jwch.ExamTime{
				Date:     "2026年06月26日",
				Time:     "14:00-18:00",
				Location: "旗山东3-106",
			},
		},
	}
	examResult := []*model.ExamRoomInfo{
		{
			Name:     "College English",
			Credit:   "2.0",
			Teacher:  "Prof. Wang",
			Date:     "2026年06月26日",
			Time:     "14:00-18:00",
			Location: "旗山东3-106",
		},
	}

	// Test cases
	testCases := []testCase{
		{
			name:              "GetCourseListSuccess",
			mockTerms:         mockTerm,
			mockCourses:       mockCourses,
			expectResult:      mockResult,
			mockTermsReturn:   mockTerm,
			mockCoursesReturn: mockCourses,
		},
		{
			name:           "GetCourseListGetTermsFailed",
			expectError:    "assert.AnError",
			mockTermsError: assert.AnError,
		},
		{
			name:              "GetCourseListInvalidTerm",
			expectError:       "Invalid term",
			mockTermsReturn:   &jwch.Term{Terms: []string{"202402", "202403"}}, // terms中不包含202401
			term:              "202401",                                        // 请求的term不在返回的terms中
			mockCoursesReturn: mockCourses,                                     // 这个不会被调用
		},
		{
			name:             "GetCourseListGetCoursesFailed",
			mockTerms:        mockTerm,
			expectError:      "assert.AnError",
			mockTermsReturn:  mockTerm,
			mockCoursesError: assert.AnError,
		},
		{
			name:           "cache exist success",
			cacheExist:     true, // 缓存里已存在
			cacheTermsList: mockTerm.Terms,
			expectResult:   mockResult,
		},
		{
			name:               "cache exist but GetTermsCache error",
			cacheExist:         true,
			cacheTermsGetError: assert.AnError,
			expectError:        "service.GetCourseList: Get term fail",
		},
		{
			name:                 "cache exist courses cache error",
			cacheExist:           true,
			cacheTermsList:       []string{"202401"},
			cacheCoursesGetError: assert.AnError,
			expectError:          "service.GetCourseList: Get courses fail",
		},
		{
			name:              "cache terms ok but term not in top2 => fallback to jwch",
			cacheExist:        true,
			cacheTermsList:    []string{"202402", "202401"},
			term:              "202399", // 不在 top2
			mockTermsReturn:   &jwch.Term{Terms: []string{"202399"}, ViewState: "v", EventValidation: "e"},
			mockCoursesReturn: mockCourses,
			expectResult:      mockResult,
		},
		{
			name:              "isRefresh=true bypass cache",
			cacheExist:        true,
			mockTermsReturn:   mockTerm,
			mockCoursesReturn: mockCourses,
			expectResult:      mockResult,
			isRefresh:         func() *bool { b := true; return &b }(),
		},
		{
			name:              "duplicate courses are removed",
			mockTermsReturn:   mockTerm,
			mockCoursesReturn: append([]*jwch.Course{mockCourses[0]}, mockCourses...),
			expectResult:      mockResult, // 仍为去重后的两门
			expectExams:       append([]*model.ExamRoomInfo{mockExamResult[0]}, mockExamResult...),
		},
		{
			name:            "retake exam is preserved when duplicate course is removed",
			mockTermsReturn: mockTerm,
			mockCoursesReturn: []*jwch.Course{
				{
					Name:          "高等数学B（下）",
					Credits:       "5",
					Teacher:       "江良平",
					ExamType:      "正常考考试",
					ScheduleRules: mockCourses[0].ScheduleRules,
					ExamTime: &jwch.ExamTime{
						Date:     "2026年07月04日",
						Time:     "08:30-10:30",
						Location: "铜盘A311",
					},
				},
				{
					Name:          "高等数学B（下）",
					Credits:       "5",
					Teacher:       "江良平",
					ExamType:      "正常考考试补考",
					ScheduleRules: mockCourses[0].ScheduleRules,
					ExamTime: &jwch.ExamTime{
						Date:     "2026年08月30日",
						Time:     "08:00-10:00",
						Location: "旗山东2-109",
					},
				},
			},
			expectResult: pack.BuildCourse([]*jwch.Course{
				{
					Name:          "高等数学B（下）",
					Credits:       "5",
					Teacher:       "江良平",
					ExamType:      "正常考考试",
					ScheduleRules: mockCourses[0].ScheduleRules,
				},
			}),
			expectExams: []*model.ExamRoomInfo{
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
			},
		},
		{
			name:              "exams are parsed from the semester course page",
			mockTermsReturn:   mockTerm,
			mockCoursesReturn: examCourses,
			expectResult:      pack.BuildCourse(examCourses),
			expectExams:       examResult,
		},
		{
			name:           "exams are parsed from cached courses",
			cacheExist:     true,
			cacheTermsList: mockTerm.Terms,
			cacheCourses:   examCourses,
			expectResult:   pack.BuildCourse(examCourses),
			expectExams:    examResult,
		},
	}

	mockLoginData := &model.LoginData{
		Id:      "102301517",
		Cookies: "cookie1=value1; cookie2=value2",
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockClientSet := &base.ClientSet{
				SFClient:    new(utils.Snowflake),
				DBClient:    new(db.Database),
				CacheClient: new(cache.Cache),
			}

			mockey.Mock((*jwch.Student).GetTerms).Return(tc.mockTermsReturn, tc.mockTermsError).Build()

			mockey.Mock((*jwch.Student).GetSemesterCourses).Return(tc.mockCoursesReturn, tc.mockCoursesError).Build()

			mockey.Mock((*cache.Cache).IsKeyExist).Return(tc.cacheExist).Build()
			mockey.Mock((*cache.Cache).GetKeyTTL).Return(constants.CourseTermsKeyExpire, nil).Build()
			if tc.cacheExist {
				mockey.Mock((*coursecache.CacheCourse).GetTermsCache).To(
					func(ctx context.Context, key string) ([]string, error) {
						if tc.cacheTermsList != nil {
							return tc.cacheTermsList, tc.cacheTermsGetError
						}
						return mockTerm.Terms, tc.cacheTermsGetError
					},
				).Build()

				mockey.Mock((*coursecache.CacheCourse).GetCoursesCache).To(
					func(ctx context.Context, key string) ([]*jwch.Course, error) {
						if tc.cacheCourses != nil {
							return tc.cacheCourses, tc.cacheCoursesGetError
						}
						return mockCourses, tc.cacheCoursesGetError
					},
				).Build()
			} else {
				mockey.Mock((*coursecache.CacheCourse).GetTermsCache).Return(nil, assert.AnError).Build()
			}

			mockey.Mock((*CourseService).GetAutoAdjustCourseList).Return([]*dbmodel.AutoAdjustCourse{}, nil).Build()

			mockey.Mock((*taskqueue.BaseTaskQueue).Add).Return().Build()

			// 每个用例可自定义 term 和 isRefresh
			term := "202401"
			if tc.term != "" {
				term = tc.term
			}
			req := &course.CourseListRequest{Term: term}
			if tc.isRefresh != nil {
				req.IsRefresh = tc.isRefresh
			}

			ctx := customContext.WithLoginData(context.Background(), mockLoginData)
			courseService := NewCourseService(ctx, mockClientSet, new(taskqueue.BaseTaskQueue))
			result, err := courseService.GetCourseList(req, mockLoginData)

			if tc.expectError != "" {
				assert.ErrorContains(t, err, tc.expectError)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.expectResult, result.Courses)
				expectExams := tc.expectExams
				if expectExams == nil {
					expectExams = mockExamResult
				}
				assert.Equal(t, expectExams, result.Exams)
			}
		})
	}
}

func TestGetCourseListYjsy(t *testing.T) {
	type testCase struct {
		name                 string
		mockTermsReturn      *yjsy.Term
		mockTermsError       error
		mockCoursesReturn    []*yjsy.Course
		mockCoursesError     error
		expectResult         []*model.Course
		expectError          string
		cacheExist           bool
		cacheTermsGetError   error
		cacheCoursesGetError error
		cacheTermsList       []string
		term                 string
		isRefresh            *bool
		expectExams          []*model.ExamRoomInfo
		cacheCourses         []*yjsy.Course
	}

	mockTerm := &yjsy.Term{
		Terms: []string{"202401"},
	}

	mockCourses := []*yjsy.Course{
		{
			Name:    "Mathematics",
			Teacher: "Prof. John",
			ScheduleRules: []yjsy.CourseScheduleRule{
				{
					Location:   "A-202",
					StartClass: 2,
					EndClass:   4,
					StartWeek:  1,
					EndWeek:    16,
					Weekday:    1,
					Single:     false,
					Double:     true,
					Adjust:     false,
				},
			},
		},
		{
			Name:    "Physics",
			Teacher: "Prof. Smith",
			ScheduleRules: []yjsy.CourseScheduleRule{
				{
					Location:   "A-203",
					StartClass: 3,
					EndClass:   4,
					StartWeek:  2,
					EndWeek:    17,
					Weekday:    2,
					Single:     false,
					Double:     true,
					Adjust:     false,
				},
			},
		},
	}

	mockResult := pack.BuildCourseYjsy(mockCourses)
	mockExamResult := []*model.ExamRoomInfo{
		{Name: "Mathematics", Teacher: "Prof. John"},
		{Name: "Physics", Teacher: "Prof. Smith"},
	}

	examCourses := []*yjsy.Course{
		{
			Name:    "Numerical Analysis",
			Credits: "2.0",
			Teacher: "Prof. Wang",
			ExamTime: &yjsy.ExamTime{
				Date:     "2023/11/18",
				Time:     "09:00-11:00",
				Location: "旗山校区_西3-501",
			},
		},
	}
	examResult := []*model.ExamRoomInfo{
		{
			Name:     "Numerical Analysis",
			Credit:   "2.0",
			Teacher:  "Prof. Wang",
			Date:     "2023/11/18",
			Time:     "09:00-11:00",
			Location: "旗山校区_西3-501",
		},
	}

	// Test cases
	testCases := []testCase{
		{
			name:           "YjsyCacheHitSuccess",
			cacheExist:     true,
			cacheTermsList: mockTerm.Terms,
			expectResult:   mockResult,
		},
		{
			name:               "YjsyCacheTermsError",
			cacheExist:         true,
			cacheTermsGetError: assert.AnError,
			expectError:        "service.GetCourseListYjsy: Get terms fail",
		},
		{
			name:                 "YjsyCacheCoursesError",
			cacheExist:           true,
			cacheTermsList:       []string{"202401"},
			cacheCoursesGetError: assert.AnError,
			expectError:          "service.GetCourseListYjsy: Get courses fail",
		},
		{
			name:           "YjsyGetTermsFailed",
			mockTermsError: assert.AnError,
			expectError:    "assert.AnError",
		},
		{
			name:              "YjsyInvalidTerm",
			mockTermsReturn:   &yjsy.Term{Terms: []string{"202402", "202403"}}, // terms中不包含202401
			term:              "202401",                                        // 请求的term不在返回的terms中
			expectError:       "Invalid term",
			mockCoursesReturn: mockCourses, // 这个不会被调用
		},
		{
			name:             "YjsyGetCoursesFailed",
			mockTermsReturn:  mockTerm,
			mockCoursesError: assert.AnError,
			expectError:      "assert.AnError",
		},
		{
			name:              "YjsyCacheNotTop2Fallback",
			cacheExist:        true,
			cacheTermsList:    []string{"202402", "202401"},
			term:              "202399", // 不在 top2，需要回源
			mockTermsReturn:   &yjsy.Term{Terms: []string{"202399"}},
			mockCoursesReturn: mockCourses,
			expectResult:      mockResult,
		},
		{
			name:              "YjsyIsRefreshBypassCache",
			cacheExist:        true,
			mockTermsReturn:   mockTerm,
			mockCoursesReturn: mockCourses,
			expectResult:      mockResult,
			isRefresh:         func() *bool { b := true; return &b }(),
		},
		{
			name:              "Yjsy exams are parsed from the semester course page",
			mockTermsReturn:   mockTerm,
			mockCoursesReturn: examCourses,
			expectResult:      pack.BuildCourseYjsy(examCourses),
			expectExams:       examResult,
		},
		{
			name:           "Yjsy exams are parsed from cached courses",
			cacheExist:     true,
			cacheTermsList: mockTerm.Terms,
			cacheCourses:   examCourses,
			expectResult:   pack.BuildCourseYjsy(examCourses),
			expectExams:    examResult,
		},
	}

	mockLoginData := &model.LoginData{
		Id:      "102301517",
		Cookies: "cookie1=value1; cookie2=value2",
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockClientSet := &base.ClientSet{
				SFClient:    new(utils.Snowflake),
				DBClient:    new(db.Database),
				CacheClient: new(cache.Cache),
			}

			mockey.Mock((*yjsy.Student).GetTerms).Return(tc.mockTermsReturn, tc.mockTermsError).Build()

			mockey.Mock((*yjsy.Student).GetSemesterCourses).Return(tc.mockCoursesReturn, tc.mockCoursesError).Build()

			mockey.Mock((*cache.Cache).IsKeyExist).Return(tc.cacheExist).Build()
			mockey.Mock((*cache.Cache).GetKeyTTL).Return(constants.CourseTermsKeyExpire, nil).Build()
			if tc.cacheExist {
				mockey.Mock((*coursecache.CacheCourse).GetTermsCache).To(
					func(ctx context.Context, key string) ([]string, error) {
						if tc.cacheTermsList != nil {
							return tc.cacheTermsList, tc.cacheTermsGetError
						}
						return mockTerm.Terms, tc.cacheTermsGetError
					},
				).Build()

				mockey.Mock((*coursecache.CacheCourse).GetCoursesCacheYjsy).To(
					func(ctx context.Context, key string) ([]*yjsy.Course, error) {
						if tc.cacheCourses != nil {
							return tc.cacheCourses, tc.cacheCoursesGetError
						}
						return mockCourses, tc.cacheCoursesGetError
					},
				).Build()
			} else {
				mockey.Mock((*coursecache.CacheCourse).GetTermsCache).Return(nil, assert.AnError).Build()
			}

			mockey.Mock((*taskqueue.BaseTaskQueue).Add).Return().Build()

			term := "202401"
			if tc.term != "" {
				term = tc.term
			}
			req := &course.CourseListRequest{Term: term}
			if tc.isRefresh != nil {
				req.IsRefresh = tc.isRefresh
			}

			ctx := customContext.WithLoginData(context.Background(), mockLoginData)
			courseService := NewCourseService(ctx, mockClientSet, new(taskqueue.BaseTaskQueue))
			result, err := courseService.GetCourseListYjsy(req, mockLoginData)

			if tc.expectError != "" {
				assert.ErrorContains(t, err, tc.expectError)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.expectResult, result.Courses)
				expectExams := tc.expectExams
				if expectExams == nil {
					expectExams = mockExamResult
				}
				assert.Equal(t, expectExams, result.Exams)
			}
		})
	}
}

func TestGetSemesterCourses(t *testing.T) {
	type testCase struct {
		name               string
		cacheExist         bool
		cacheGetError      error
		dbReturnNil        bool
		dbGetError         error
		dbTermCoursesValue string
		expectError        string
		expectResult       []*model.Course
	}

	stuID := "102301001"
	term := "202401"

	jwchCourses := []*jwch.Course{
		{Name: "A", Teacher: "T1", ScheduleRules: []jwch.CourseScheduleRule{{StartClass: 1, EndClass: 2, StartWeek: 1, EndWeek: 16}}},
	}

	courseB := []*model.Course{{Name: "B", Teacher: "T2"}}

	// Test cases
	testCases := []testCase{
		{
			name:       "GetSemesterCoursesCacheHitSuccess",
			cacheExist: true,
		},
		{
			name:          "GetSemesterCoursesCacheGetError",
			cacheExist:    true,
			cacheGetError: assert.AnError,
			expectError:   "service.GetSemesterCourses: Get courses fail",
		},
		{
			name:        "GetSemesterCoursesDbError",
			dbGetError:  assert.AnError,
			expectError: "service.GetSemesterCourses: Get courses fail",
		},
		{
			name:        "GetSemesterCoursesDbReturnNil",
			dbReturnNil: true,
			expectError: "there is no course in database",
		},
		{
			name:               "GetSemesterCoursesDbUnmarshalFail",
			dbTermCoursesValue: "{",
			expectError:        "Unmarshal fail",
		},
		{
			name:               "GetSemesterCoursesDbSuccess",
			dbTermCoursesValue: "",
			expectResult:       courseB,
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockClientSet := &base.ClientSet{
				SFClient:    new(utils.Snowflake),
				DBClient:    new(db.Database),
				CacheClient: new(cache.Cache),
			}

			mockey.Mock((*cache.Cache).IsKeyExist).Return(tc.cacheExist).Build()
			if tc.cacheExist {
				mockey.Mock((*coursecache.CacheCourse).GetCoursesCache).Return(jwchCourses, tc.cacheGetError).Build()
			} else {
				mockey.Mock((*dbcourse.DBCourse).GetUserTermCourseByStuIdAndTerm).To(
					func(ctx context.Context, stuIdArg string, termArg string) (*dbmodel.UserCourse, error) {
						if tc.dbReturnNil {
							return nil, tc.dbGetError
						}
						termCoursesValue := tc.dbTermCoursesValue
						if termCoursesValue == "" {
							jsonStr, _ := utils.JSONEncode(courseB)
							termCoursesValue = jsonStr
						}
						return &dbmodel.UserCourse{TermCourses: termCoursesValue}, tc.dbGetError
					},
				).Build()
			}

			mockey.Mock((*CourseService).GetAutoAdjustCourseList).Return([]*dbmodel.AutoAdjustCourse{}, nil).Build()
			mockey.Mock((*taskqueue.BaseTaskQueue).Add).Return().Build()

			courseService := NewCourseService(context.Background(), mockClientSet, new(taskqueue.BaseTaskQueue))
			res, err := courseService.getSemesterCourses(stuID, term, true)

			if tc.expectError != "" {
				assert.ErrorContains(t, err, tc.expectError)
			} else {
				assert.NoError(t, err)
				if tc.cacheExist {
					assert.Equal(t, len(jwchCourses), len(res))
					assert.Equal(t, "A", res[0].Name)
				} else {
					assert.Equal(t, tc.expectResult, res)
				}
			}
		})
	}
}

func TestCourseToDatabase(t *testing.T) {
	type testCase struct {
		name            string
		getSha256Return *dbmodel.UserCourse
		getSha256Error  error
		encodeError     error
		nextValReturn   int64
		nextValError    error
		createError     error
		updateError     error
		expectError     string
	}

	stuId := "102301517"
	term := "202401"
	courses := []*model.Course{{Name: "C", Teacher: "T3"}}

	// 计算课程的实际 SHA256
	coursesJSON, _ := utils.JSONEncode(courses)
	newSha := utils.SHA256(coursesJSON)

	// Test cases
	testCases := []testCase{
		{
			name:           "GetSha256Error",
			getSha256Error: assert.AnError,
			expectError:    "assert.AnError",
		},
		{
			name:        "EncodeError",
			encodeError: assert.AnError,
			expectError: "assert.AnError",
		},
		{
			name:          "CreateNewCourseSuccess",
			nextValReturn: int64(123),
		},
		{
			name:         "CreateNewCourseNextValError",
			nextValError: assert.AnError,
			expectError:  "assert.AnError",
		},
		{
			name:          "CreateNewCourseCreateError",
			nextValReturn: int64(123),
			createError:   assert.AnError,
			expectError:   "assert.AnError",
		},
		{
			name:            "UpdateCourseSameShaNoUpdate",
			getSha256Return: &dbmodel.UserCourse{Id: 1, TermCoursesSha256: newSha},
		},
		{
			name:            "UpdateCourseDifferentShaSuccess",
			getSha256Return: &dbmodel.UserCourse{Id: 2, TermCoursesSha256: "oldsha"},
		},
		{
			name:            "UpdateCourseUpdateError",
			getSha256Return: &dbmodel.UserCourse{Id: 2, TermCoursesSha256: "oldsha"},
			updateError:     assert.AnError,
			expectError:     "assert.AnError",
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockClientSet := &base.ClientSet{
				SFClient:    new(utils.Snowflake),
				DBClient:    new(db.Database),
				CacheClient: new(cache.Cache),
			}

			mockey.Mock((*dbcourse.DBCourse).GetUserTermCourseSha256ByStuIdAndTerm).Return(tc.getSha256Return, tc.getSha256Error).Build()

			mockey.Mock(utils.JSONEncode).Return("", tc.encodeError).Build()

			mockey.Mock((*utils.Snowflake).NextVal).Return(tc.nextValReturn, tc.nextValError).Build()

			mockey.Mock((*dbcourse.DBCourse).CreateUserTermCourse).Return(nil, tc.createError).Build()

			mockey.Mock((*dbcourse.DBCourse).UpdateUserTermCourse).Return(nil, tc.updateError).Build()

			mockey.Mock((*taskqueue.BaseTaskQueue).Add).Return().Build()

			courseService := NewCourseService(context.Background(), mockClientSet, new(taskqueue.BaseTaskQueue))
			err := courseService.putCourseToDatabase(stuId, term, courses)

			if tc.expectError != "" {
				assert.ErrorContains(t, err, tc.expectError)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestPutExamToDatabase(t *testing.T) {
	rawCourses := []*jwch.Course{
		{
			Name:        "数据结构",
			Teacher:     "张老师",
			Credits:     "4.0",
			RawExamTime: "2026年6月20日 09:00-11:00 旗山校区",
		},
	}
	exams := buildCourseExamInfo(rawCourses)
	examInfo, err := utils.JSONEncode(exams)
	assert.NoError(t, err)
	examInfoSHA256, err := courseExamInfoHash(exams)
	assert.NoError(t, err)

	oldExamInfo := `[{"name":"数据结构","teacher":"张老师","credit":"4.0","exam_time":"旧时间"},{"name":"高等数学","teacher":"李老师","credit":"5.0","exam_time":"旧时间2"}]`
	oldExamInfoSHA256 := "old-sha256"

	type testCase struct {
		name           string
		rawCourses     []*jwch.Course
		oldCourse      *dbmodel.UserCourse
		queryError     error
		enqueueFull    bool
		expectError    bool
		expectUpdate   bool
		expectEnqueue  int
		expectExamInfo string
		expectExamHash string
	}

	testCases := []testCase{
		{
			name:           "exam snapshot is created after course snapshot",
			oldCourse:      &dbmodel.UserCourse{Id: 1},
			expectUpdate:   true,
			expectExamInfo: examInfo,
			expectExamHash: examInfoSHA256,
		},
		{
			name:          "unchanged exam snapshot is not updated",
			oldCourse:     &dbmodel.UserCourse{Id: 1, ExamInfoSHA256: &examInfoSHA256},
			expectUpdate:  false,
			expectEnqueue: 0,
		},
		{
			name:        "exam snapshot query error stops update",
			queryError:  assert.AnError,
			expectError: true,
		},
		{
			name: "changed exams are enqueued one by one",
			rawCourses: []*jwch.Course{
				{Name: "数据结构", Teacher: "张老师", Credits: "4.0", RawExamTime: "新时间"},
				{Name: "高等数学", Teacher: "李老师", Credits: "5.0", RawExamTime: "新时间2"},
			},
			oldCourse: &dbmodel.UserCourse{
				Id:             1,
				ExamInfo:       &oldExamInfo,
				ExamInfoSHA256: &oldExamInfoSHA256,
			},
			expectUpdate:  true,
			expectEnqueue: 2,
		},
		{
			name: "queue full drops exam notification without failing snapshot update",
			rawCourses: []*jwch.Course{
				{Name: "数据结构", Teacher: "张老师", Credits: "4.0", RawExamTime: "新时间"},
			},
			oldCourse: &dbmodel.UserCourse{
				Id:             1,
				ExamInfo:       &oldExamInfo,
				ExamInfoSHA256: &oldExamInfoSHA256,
			},
			enqueueFull:   true,
			expectUpdate:  true,
			expectEnqueue: 2,
		},
	}

	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			defer mockey.UnPatchAll()

			mockClientSet := &base.ClientSet{
				SFClient:    new(utils.Snowflake),
				DBClient:    new(db.Database),
				CacheClient: new(cache.Cache),
			}

			mockey.Mock((*dbcourse.DBCourse).GetUserTermCourseByStuIdAndTerm).
				Return(tc.oldCourse, tc.queryError).Build()
			mockey.Mock((*dbcourse.DBCourse).CreateExamOffering).
				To(func(_ context.Context, offering *dbmodel.ExamOffering) (*dbmodel.ExamOffering, error) {
					return offering, nil
				}).Build()
			var updatedCourse *dbmodel.UserCourse
			mockey.Mock((*dbcourse.DBCourse).UpdateUserTermCourse).
				To(func(_ context.Context, course *dbmodel.UserCourse) (*dbmodel.UserCourse, error) {
					updatedCourse = course
					return course, nil
				}).Build()
			mockey.Mock(umeng.PushByType).Return().Build()
			enqueueCount := 0
			mockey.Mock(umeng.EnqueueAsync).To(func(fn func() error) bool {
				enqueueCount++
				if tc.enqueueFull {
					return false
				}
				assert.NoError(t, fn())
				return true
			}).Build()

			courses := rawCourses
			if tc.rawCourses != nil {
				courses = tc.rawCourses
			}
			err := NewCourseService(context.Background(), mockClientSet, new(taskqueue.BaseTaskQueue)).
				putExamToDatabase("102301517", "202401", courses)

			if tc.expectError {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.expectEnqueue, enqueueCount)
			if !tc.expectUpdate {
				assert.Nil(t, updatedCourse)
				return
			}
			assert.NotNil(t, updatedCourse)
			assert.Equal(t, int64(1), updatedCourse.Id)
			if tc.expectExamInfo != "" {
				assert.NotNil(t, updatedCourse.ExamInfo)
				assert.Equal(t, tc.expectExamInfo, *updatedCourse.ExamInfo)
				assert.NotNil(t, updatedCourse.ExamInfoSHA256)
				assert.Equal(t, tc.expectExamHash, *updatedCourse.ExamInfoSHA256)
			} else {
				assert.NotNil(t, updatedCourse.ExamInfo)
				assert.NotEmpty(t, *updatedCourse.ExamInfo)
				assert.NotNil(t, updatedCourse.ExamInfoSHA256)
				assert.NotEmpty(t, *updatedCourse.ExamInfoSHA256)
			}
		})
	}
}

func TestGetAdjustRules(t *testing.T) {
	type testCase struct {
		name          string
		scheduleRules []jwch.CourseScheduleRule
		adjustCourses []*dbmodel.AutoAdjustCourse
		expectResult  []jwch.CourseAdjustRule
	}

	testCases := []testCase{
		{
			name: "UsualAdjustRules",
			scheduleRules: []jwch.CourseScheduleRule{
				{
					Location:     "A-202",
					StartClass:   2,
					EndClass:     4,
					StartWeek:    1,
					EndWeek:      16,
					Weekday:      1,
					Single:       false,
					Double:       true,
					Adjust:       false,
					FromFullWeek: false,
				},
			},
			adjustCourses: []*dbmodel.AutoAdjustCourse{
				{
					FromDate:    "2025-01-01",
					ToDate:      new("2025-01-03"),
					FromWeek:    2,
					ToWeek:      new(int64(3)),
					FromWeekday: 1,
					ToWeekday:   new(int64(2)),
					Enabled:     true,
				},
			},
			expectResult: []jwch.CourseAdjustRule{
				{
					OldWeek:       2,
					OldWeekday:    1,
					OldStartClass: 2,
					OldEndClass:   4,
					Canceled:      false,
					NewWeek:       3,
					NewWeekday:    2,
					NewStartClass: 2,
					NewEndClass:   4,
					NewLocation:   "A-202",
				},
			},
		},
		{
			name: "CancelCourseAdjust",
			scheduleRules: []jwch.CourseScheduleRule{
				{
					Location:     "A-202",
					StartClass:   2,
					EndClass:     4,
					StartWeek:    1,
					EndWeek:      16,
					Weekday:      1,
					Single:       false,
					Double:       true,
					Adjust:       false,
					FromFullWeek: false,
				},
			},
			adjustCourses: []*dbmodel.AutoAdjustCourse{
				{
					FromDate:    "2025-01-01",
					ToDate:      nil,
					FromWeek:    2,
					ToWeek:      new(int64(3)),
					FromWeekday: 1,
					ToWeekday:   new(int64(2)),
					Enabled:     true,
				},
			},
			expectResult: []jwch.CourseAdjustRule{
				{
					OldWeek:       2,
					OldWeekday:    1,
					OldStartClass: 2,
					OldEndClass:   4,
					Canceled:      true,
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := getAdjustRules(tc.scheduleRules, tc.adjustCourses)
			assert.Equal(t, tc.expectResult, result)
		})
	}
}

func TestSilentRefreshCourse(t *testing.T) {
	mockLoginData := &model.LoginData{
		Id:      "102301517",
		Cookies: "cookie1=value1",
	}

	testCases := []struct {
		name       string
		ttl        time.Duration
		ttlErr     error
		isGraduate bool
		refreshErr error
		expectTask bool
	}{
		{
			name:       "fresh cache does not trigger",
			ttl:        constants.CourseTermsKeyExpire - 12*time.Hour,
			expectTask: false,
		},
		{
			name:       "ttl <= 0 does not trigger",
			ttl:        0,
			expectTask: false,
		},
		{
			name:       "ttl error does not trigger",
			ttlErr:     assert.AnError,
			expectTask: false,
		},
		{
			name:       "stale cache triggers undergrad silent refresh",
			ttl:        constants.CourseTermsKeyExpire - constants.CourseSilentRefreshInterval,
			isGraduate: false,
			expectTask: true,
		},
		{
			name:       "stale cache triggers graduate silent refresh",
			ttl:        constants.CourseTermsKeyExpire - constants.CourseSilentRefreshInterval - time.Hour,
			isGraduate: true,
			expectTask: true,
		},
		{
			name:       "background refresh error still returns nil",
			ttl:        constants.CourseTermsKeyExpire - constants.CourseSilentRefreshInterval,
			refreshErr: assert.AnError,
			expectTask: true,
		},
	}

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			var addedKey string
			var addedTask taskqueue.QueueTask
			var taskAdded bool
			var refreshCalled bool
			var gotIsRefresh bool
			var gotTerm string

			mockClientSet := &base.ClientSet{
				CacheClient: new(cache.Cache),
			}

			mockey.Mock((*cache.Cache).GetKeyTTL).Return(tc.ttl, tc.ttlErr).Build()
			mockey.Mock((*taskqueue.BaseTaskQueue).Add).To(func(_ *taskqueue.BaseTaskQueue, key string, task taskqueue.QueueTask) {
				taskAdded = true
				addedKey = key
				addedTask = task
			}).Build()

			if tc.isGraduate {
				mockey.Mock((*CourseService).GetCourseListYjsy).To(func(_ *CourseService, req *course.CourseListRequest, _ *model.LoginData) (*CourseListResult, error) {
					refreshCalled = true
					gotTerm = req.Term
					gotIsRefresh = req.IsRefresh != nil && *req.IsRefresh
					return &CourseListResult{}, tc.refreshErr
				}).Build()
			} else {
				mockey.Mock((*CourseService).GetCourseList).To(func(_ *CourseService, req *course.CourseListRequest, _ *model.LoginData) (*CourseListResult, error) {
					refreshCalled = true
					gotTerm = req.Term
					gotIsRefresh = req.IsRefresh != nil && *req.IsRefresh
					return &CourseListResult{}, tc.refreshErr
				}).Build()
			}

			svc := NewCourseService(context.Background(), mockClientSet, new(taskqueue.BaseTaskQueue))
			svc.silentRefreshCourse("course:102301517:202401", "102301517", "202401", mockLoginData, tc.isGraduate)

			assert.Equal(t, tc.expectTask, taskAdded)

			if tc.expectTask {
				assert.Equal(t, "silentRefreshCourse:102301517:202401", addedKey)
				err := addedTask.Execute()
				assert.NoError(t, err)
				assert.True(t, refreshCalled)
				assert.Equal(t, "202401", gotTerm)
				assert.True(t, gotIsRefresh)
			}
		})
	}
}
