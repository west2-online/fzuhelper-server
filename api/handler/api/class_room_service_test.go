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

package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/cloudwego/hertz/pkg/common/config"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/cloudwego/hertz/pkg/route"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/west2-online/fzuhelper-server/api/rpc"
	"github.com/west2-online/fzuhelper-server/kitex_gen/classroom"
	"github.com/west2-online/fzuhelper-server/kitex_gen/course"
	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
)

func TestGetEmptyClassrooms(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/common/classroom/empty?date=2025-01-01&startTime=1&endTime=2&campus=qishan",
			expectContains: `{"code":"10000","message":"ok","data":[]}`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/common/classroom/empty?date=2025-01-01&startTime=1&endTime=2&campus=qishan",
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"`,
		},
		{
			name:           "bind error",
			url:            "/api/v1/common/classroom/empty?startTime=1&endTime=2&campus=qishan",
			expectContains: `{"code":"20001","message":"参数错误`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/common/classroom/empty", GetEmptyClassrooms)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.GetEmptyRoomRPC).To(func(ctx context.Context, req *classroom.EmptyRoomRequest) ([]*model.Classroom, error) {
				if tc.mockRPCError != nil {
					return nil, tc.mockRPCError
				}
				return []*model.Classroom{}, nil
			}).Build()

			res := ut.PerformRequest(router, consts.MethodGet, tc.url, nil)
			assert.Equal(t, http.StatusOK, res.Code)
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}

func TestGetEmptyClassroomsV2ReturnsAvailabilityDetails(t *testing.T) {
	mockey.PatchConvey("returns occupancy details by default", t, func() {
		mockey.Mock(rpc.GetEmptyRoomV2RPC).To(func(_ context.Context, req *classroom.EmptyRoomV2Request) ([]*model.Classroom, error) {
			assert.Equal(t, "2026-10-11", req.Date)
			assert.Equal(t, "旗山校区", req.Campus)
			return []*model.Classroom{{
				Build: "东2", Location: "旗山东2-100", Capacity: "318", Type: "智慧教室报告厅型",
				FreeRanges:  []*model.ClassroomSectionRange{{Start: 5, End: 11}},
				Occupancies: []*model.ClassroomOccupancy{{Start: 1, End: 4, StartWeek: 6, EndWeek: 6, Event: "讲座", Occupant: "先造", RawText: "讲座()(06-06)"}},
			}}, nil
		}).Build()
		router := route.NewEngine(&config.Options{})
		router.GET("/api/v2/common/classroom/empty", GetEmptyClassroomsV2)
		url := "/api/v2/common/classroom/empty?date=2026-10-11&campus=旗山校区"
		response := ut.PerformRequest(router, consts.MethodGet, url, nil)
		require.Equal(t, http.StatusOK, response.Code)
		body := string(response.Result().Body())
		assert.Contains(t, body, `"build":"东2"`)
		assert.Contains(t, body, `"free_ranges":[{"start":5,"end":11}]`)
		assert.Contains(t, body, `"event":"讲座","occupant":"先造","raw_text":"讲座()(06-06)"`)
		assert.Contains(t, body, `"start_week":6`)
		assert.Contains(t, body, `"end_week":6`)
		assert.NotContains(t, body, `"is_free"`)
	})
}

func TestGetEmptyClassroomsV2Errors(t *testing.T) {
	for _, tc := range []struct {
		name, url, expected string
		rpcErr              error
	}{
		{name: "missing date", url: "/api/v2/common/classroom/empty?campus=旗山校区", expected: `"code":"20001"`},
		{name: "missing campus", url: "/api/v2/common/classroom/empty?date=2026-10-11", expected: `"code":"20001"`},
		{name: "rpc error", url: "/api/v2/common/classroom/empty?date=2026-10-11&campus=旗山校区", rpcErr: errno.InternalServiceError, expected: `"code":"50001"`},
	} {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.GetEmptyRoomV2RPC).Return(nil, tc.rpcErr).Build()
			router := route.NewEngine(&config.Options{})
			router.GET("/api/v2/common/classroom/empty", GetEmptyClassroomsV2)
			response := ut.PerformRequest(router, consts.MethodGet, tc.url, nil)
			require.Equal(t, http.StatusOK, response.Code)
			require.Contains(t, string(response.Result().Body()), tc.expected)
		})
	}
}

func TestGetExamRoomInfo(t *testing.T) {
	type testCase struct {
		name           string
		url            string
		mockRPCError   error
		expectContains string
	}

	testCases := []testCase{
		{
			name:           "success",
			url:            "/api/v1/jwch/classroom/exam?term=2024-2025-1",
			expectContains: `{"code":"10000","message":"ok","data":[]}`,
		},
		{
			name:           "rpc error",
			url:            "/api/v1/jwch/classroom/exam?term=2024-2025-1",
			mockRPCError:   errno.InternalServiceError,
			expectContains: `{"code":"50001","message":"内部服务错误"`,
		},
		{
			name:           "bind error",
			url:            "/api/v1/jwch/classroom/exam",
			expectContains: `{"code":"20001","message":"参数错误`,
		},
	}

	router := route.NewEngine(&config.Options{})
	router.GET("/api/v1/jwch/classroom/exam", GetExamRoomInfo)

	defer mockey.UnPatchAll()
	for _, tc := range testCases {
		mockey.PatchConvey(tc.name, t, func() {
			mockey.Mock(rpc.GetCourseListRPC).To(func(ctx context.Context, req *course.CourseListRequest) (*course.CourseListResponse, error) {
				if tc.mockRPCError != nil {
					return nil, tc.mockRPCError
				}
				return &course.CourseListResponse{
					Exams: []*model.ExamRoomInfo{},
				}, nil
			}).Build()

			res := ut.PerformRequest(router, consts.MethodGet, tc.url, nil)
			assert.Equal(t, http.StatusOK, res.Code)
			assert.Contains(t, string(res.Result().Body()), tc.expectContains)
		})
	}
}
