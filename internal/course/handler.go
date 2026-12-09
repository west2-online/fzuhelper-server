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

package course

import (
	"context"
	"fmt"

	"github.com/west2-online/fzuhelper-server/internal/course/pack"
	"github.com/west2-online/fzuhelper-server/internal/course/service"
	"github.com/west2-online/fzuhelper-server/kitex_gen/course"
	"github.com/west2-online/fzuhelper-server/pkg/base"
	metainfoContext "github.com/west2-online/fzuhelper-server/pkg/base/context"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/logger"
	"github.com/west2-online/fzuhelper-server/pkg/singleflight"
	"github.com/west2-online/fzuhelper-server/pkg/taskqueue"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
)

// CourseServiceImpl implements the last service interface defined in the IDL.
type CourseServiceImpl struct {
	ClientSet *base.ClientSet
	taskQueue taskqueue.TaskQueue
}

func NewCourseService(clientSet *base.ClientSet, taskQueue taskqueue.TaskQueue) *CourseServiceImpl {
	return &CourseServiceImpl{
		ClientSet: clientSet,
		taskQueue: taskQueue,
	}
}

// GetCourseList implements the CourseServiceImpl interface.
func (s *CourseServiceImpl) GetCourseList(ctx context.Context, req *course.CourseListRequest) (resp *course.CourseListResponse, err error) {
	resp = course.NewCourseListResponse()
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		return nil, fmt.Errorf("Course.GetCourseList: Get login data fail %w", err)
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	isGraduate := utils.IsGraduate(loginData.Id)
	// 客户端对研究生仍传教务处格式学期，统一转换为研究生学期
	if isGraduate && utils.IsJwchTerm(req.Term) {
		yjsTerm, transErr := utils.TransformSemester(req.Term)
		if transErr != nil {
			logger.WithCtx(ctx).Errorf("Course.GetCourseList: TransformSemester failed: %v", transErr)
			resp.Base = base.BuildBaseResp(errno.Errorf(errno.ParamInvalidCode, "Course.GetCourseList: Invalid term: %v", transErr))
			return resp, nil
		}
		req.Term = yjsTerm
	}
	isRefresh := req.IsRefresh != nil && *req.IsRefresh
	key := singleflight.Key(constants.SingleflightCourseListPrefix, stuId, req.Term, isGraduate, isRefresh)

	res, err := singleflight.Do(key, func() (*service.CourseListResult, error) {
		svc := service.NewCourseService(ctx, s.ClientSet, s.taskQueue)
		if isGraduate {
			return svc.GetCourseListYjsy(req, loginData)
		} else {
			// 检查学期是否合法的逻辑在 service 里面实现了，这里不需要再检查
			// 原因：GetSemesterCourses() 要用到 jwch 里面的 GetTerms() 函数返回的 ViewState 和 EventValidation 参数，顺便检查可以减少请求次数
			return svc.GetCourseList(req, loginData)
		}
	})
	if err != nil {
		logger.WithCtx(ctx).Errorf("Course.GetCourseList: GetCourseList failed: %v", err)
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.Data = res.Courses
	resp.Exams = res.Exams

	customCourses, err := service.NewCourseService(ctx, s.ClientSet, s.taskQueue).GetCustomCourses(ctx, stuId, req.Term)
	if err != nil {
		logger.WithCtx(ctx).Errorf("Course.GetCourseList: GetCustomCourses failed: %v", err)
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.CustomCourses = customCourses

	return resp, nil
}

func (s *CourseServiceImpl) UpsertCustomCourse(ctx context.Context, req *course.UpsertCustomCourseRequest) (
	resp *course.UpsertCustomCourseResponse, err error,
) {
	resp = course.NewUpsertCustomCourseResponse()
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		return nil, fmt.Errorf("Course.UpsertCustomCourse: Get login data fail %w", err)
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	courseID, err := service.NewCourseService(ctx, s.ClientSet, s.taskQueue).UpsertCustomCourse(ctx, stuId, loginData, req)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}

	resp.Base = base.BuildSuccessResp()
	resp.CourseId = &courseID
	return resp, nil
}

func (s *CourseServiceImpl) DeleteCustomCourse(ctx context.Context, req *course.DeleteCustomCourseRequest) (
	resp *course.DeleteCustomCourseResponse, err error,
) {
	resp = course.NewDeleteCustomCourseResponse()
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		return nil, fmt.Errorf("Course.DeleteCustomCourse: Get login data fail %w", err)
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	err = service.NewCourseService(ctx, s.ClientSet, s.taskQueue).DeleteCustomCourse(ctx, stuId, req)
	resp.Base = base.BuildBaseResp(err)
	return resp, nil
}

func (s *CourseServiceImpl) GetTermList(ctx context.Context, req *course.TermListRequest) (resp *course.TermListResponse, err error) {
	resp = course.NewTermListResponse()
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		return nil, fmt.Errorf("Course.GetTermList: Get login data fail %w", err)
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	isGraduate := utils.IsGraduate(loginData.Id)
	key := singleflight.Key(constants.SingleflightCourseTermsPrefix, stuId, isGraduate)

	res, err := singleflight.Do(key, func() ([]string, error) {
		svc := service.NewCourseService(ctx, s.ClientSet, s.taskQueue)
		if isGraduate {
			return svc.GetTermsListYjsy(loginData)
		} else {
			return svc.GetTermsList(loginData)
		}
	})
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.Data = res
	return resp, nil
}

func (s *CourseServiceImpl) GetCalendar(ctx context.Context, req *course.GetCalendarRequest) (resp *course.GetCalendarResponse, err error) {
	resp = course.NewGetCalendarResponse()

	resp.Ics, err = service.NewCourseService(ctx, s.ClientSet, s.taskQueue).GetCalendar(req.StuId)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()

	return resp, nil
}

func (s *CourseServiceImpl) GetLocateDate(ctx context.Context, _ *course.GetLocateDateRequest) (resp *course.GetLocateDateResponse, err error) {
	resp = course.NewGetLocateDateResponse()

	res, err := service.NewCourseService(ctx, s.ClientSet, s.taskQueue).GetLocateDate()
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.LocateDate = res
	return resp, nil
}

func (s *CourseServiceImpl) GetFriendCourse(ctx context.Context, req *course.GetFriendCourseRequest) (
	resp *course.GetFriendCourseResponse, err error,
) {
	resp = new(course.GetFriendCourseResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		return nil, fmt.Errorf("Course.GetFriendCourse: Get login data fail %w", err)
	}
	res, err := service.NewCourseService(ctx, s.ClientSet, s.taskQueue).GetFriendCourse(req, loginData)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.Data = res
	return resp, nil
}

func (s *CourseServiceImpl) GetAutoAdjustCourseList(ctx context.Context, req *course.GetAutoAdjustCourseListRequest) (
	resp *course.GetAutoAdjustCourseListResponse, err error,
) {
	resp = new(course.GetAutoAdjustCourseListResponse)

	list, err := service.NewCourseService(ctx, s.ClientSet, s.taskQueue).GetAutoAdjustCourseList(req.Term)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.Data = pack.BuildAdjustCourseList(list)
	return resp, nil
}

func (s *CourseServiceImpl) UpdateAdjustCourse(ctx context.Context, req *course.UpdateAdjustCourseRequest) (
	resp *course.UpdateAdjustCourseResponse, err error,
) {
	resp = new(course.UpdateAdjustCourseResponse)
	err = service.NewCourseService(ctx, s.ClientSet, s.taskQueue).UpdateAutoAdjustCourse(req)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	return resp, nil
}

func (s *CourseServiceImpl) CreateAdjustCourse(ctx context.Context, req *course.CreateAdjustCourseRequest) (
	resp *course.CreateAdjustCourseResponse, err error,
) {
	resp = new(course.CreateAdjustCourseResponse)

	created, err := service.NewCourseService(ctx, s.ClientSet, s.taskQueue).CreateAutoAdjustCourse(req)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.Created = &created
	return resp, nil
}
